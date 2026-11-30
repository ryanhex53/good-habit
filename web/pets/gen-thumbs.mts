// 缩略图生成脚本（构建期，产物已入库，日常不需要跑）。
// 背景：免费计划发布的 .riv 每次实例加载先播 ~2.5s 黑底 Rive logo 开屏，运行时离屏渲染缩略图
// 同样会带上水印/开屏——所以改用 Rive CLI 从【工程】（web/pets/<file>/，非发布产物）预渲染静帧 PNG：
// 工程截帧无水印。产物提交入库后，运行时（thumbnail.ts）只按约定 URL 读图，构建不再依赖 rive CLI。
//
// 重跑方式（需要本机 Rive CLI，工程有改动、要刷新缩略图时）：
//   cd web && node pets/gen-thumbs.mts
//
// 做什么：
// - 枚举 12 品种（chicken:yellow、duck:yellow、cat×5、dog×5）×3 毛色 ×5 阶段 = 180 张；
// - 每个工程一个 `rive . --commands` 会话连拍（chick 15 / duck 15 / cat 75 / dog 75）：
//   `data` 一次一行设 stage/variant/breed/三色/mood/sleep/prefersReducedMotion，`advance 90`
//   让交叉淡变落定（阶段 400ms + 品种 200ms）再 `screenshot`；
// - --scale=0.384：画板 500×500 → 输出 192×192（缩略图最大显示 96px × 2 倍 DPR）；
// - CLI 渲染背景是不透明 #1D1D1D（无透明渲染选项）：拍完逐张把【精确等于】#1D1D1D 的像素
//   alpha 置 0，其余不动。两个已知瑕疵按裁决接受：抗锯齿边缘留一圈暗色描边（96px 显示不可见）、
//   地面阴影椭圆与底色同值会一起消失（缩略图无妨）。
// - 产物 web/public/pets/thumbs/<species>-<breed>-<variant>-<stage>.png（species 用后端 key
//   chicken/duck/cat/dog，stage 用数字 0–4，与 thumbnail.ts 的 URL 拼法一致）。
// 零依赖：PNG 解码/重编码用 node:zlib 手写（192×192 RGBA 很小），不引 native 依赖。
import { spawn } from 'node:child_process'
import { mkdir, mkdtemp, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { crc32, deflateSync, inflateSync } from 'node:zlib'
import { palette } from '../src/components/pet/catalog.ts'

const RIVE_EXE = 'C:/Users/Ryan/.rive/bin/rive.exe'
const SCALE = 0.384 // 500×500 画板 → 192×192
const SETTLE_FRAMES = 90 // 每次改完 data 推进的帧数（60fps 下 1.5s，交叉淡变早已落定）

const scriptDir = path.dirname(fileURLToPath(import.meta.url))
const publicPets = path.resolve(scriptDir, '../public/pets')
const thumbsDir = path.join(publicPets, 'thumbs')

// 后端 species key → 工程目录名（同 riveHost.ts 的 SPECIES_RIVE）。鸡/鸭没有 breed 属性，跳过。
const SPECIES = [
  { key: 'chicken', riveFile: 'chick', breeds: ['yellow'] },
  { key: 'duck', riveFile: 'duck', breeds: ['yellow'] },
  { key: 'cat', riveFile: 'cat', breeds: ['orange', 'tabby', 'ragdoll', 'british', 'calico'] },
  { key: 'dog', riveFile: 'dog', breeds: ['shiba', 'corgi', 'golden', 'husky', 'poodle'] },
] as const

const VARIANTS = ['common', 'rare', 'ultra'] as const
const STAGE_ENUM = ['baby', 'infant', 'juvenile', 'teen', 'adult'] as const

// ---- Rive CLI 会话：一行命令 → 一行 ok/err 应答（stdout 只有应答，日志在 stderr，直接透传）----
class Session {
  private child: ReturnType<typeof spawn>
  private buf = ''
  private replies: string[] = []
  private wake: (() => void) | null = null
  private exit: Promise<number>

  constructor(cwd: string) {
    this.child = spawn(RIVE_EXE, ['.', '--commands', `--scale=${SCALE}`], {
      cwd,
      stdio: ['pipe', 'pipe', 'inherit'],
    })
    this.child.stdout!.setEncoding('utf8')
    this.child.stdout!.on('data', (chunk: string) => {
      this.buf += chunk
      for (;;) {
        const i = this.buf.indexOf('\n')
        if (i < 0) break
        const line = this.buf.slice(0, i).trim()
        this.buf = this.buf.slice(i + 1)
        if (line === '') continue
        this.replies.push(line)
        this.wake?.()
        this.wake = null
      }
    })
    this.exit = new Promise((resolve, reject) => {
      this.child.on('error', reject)
      this.child.on('close', (code) => resolve(code ?? -1))
    })
  }

  /** 发一条命令并等它的应答；应答不是 ok 就抛错（带命令与原因） */
  async cmd(line: string): Promise<void> {
    this.child.stdin!.write(line + '\n')
    const reply = await new Promise<string>((resolve, reject) => {
      const queued = this.replies.shift()
      if (queued !== undefined) return resolve(queued)
      this.wake = () => resolve(this.replies.shift()!)
      this.child.on('close', () => reject(new Error(`会话提前退出（等待 ${line} 的应答）`)))
    })
    if (!reply.startsWith('ok')) throw new Error(`命令 ${JSON.stringify(line)} 失败：${reply}`)
  }

  async close(): Promise<void> {
    await this.cmd('quit')
    const code = await this.exit
    if (code !== 0) throw new Error(`会话退出码 ${code}`)
  }
}

// ---- PNG：零依赖解码（unfilter）→ 抠底色 → 重编码（每行 filter 0）----
interface Bitmap {
  width: number
  height: number
  rgba: Buffer
}

function paeth(a: number, b: number, c: number): number {
  const p = a + b - c
  const pa = Math.abs(p - a)
  const pb = Math.abs(p - b)
  const pc = Math.abs(p - c)
  return pa <= pb && pa <= pc ? a : pb <= pc ? b : c
}

function decodeRgba(file: Buffer): Bitmap {
  if (file.slice(0, 8).toString('hex') !== '89504e470d0a1a0a') throw new Error('不是 PNG')
  let off = 8
  let width = 0
  let height = 0
  const idat: Buffer[] = []
  while (off < file.length) {
    const len = file.readUInt32BE(off)
    const type = file.slice(off + 4, off + 8).toString('ascii')
    if (type === 'IHDR') {
      width = file.readUInt32BE(off + 8)
      height = file.readUInt32BE(off + 12)
      if (file[off + 16] !== 8 || file[off + 17] !== 6) throw new Error('不是 8 位 RGBA PNG')
    } else if (type === 'IDAT') {
      idat.push(file.slice(off + 8, off + 8 + len))
    }
    off += 12 + len
  }
  const raw = inflateSync(Buffer.concat(idat))
  const bpp = 4
  const stride = width * bpp
  const rgba = Buffer.alloc(height * stride)
  let pos = 0
  for (let y = 0; y < height; y++) {
    const filter = raw[pos++]
    const line = rgba.slice(y * stride, (y + 1) * stride)
    const prev = y > 0 ? rgba.slice((y - 1) * stride, y * stride) : Buffer.alloc(stride)
    for (let x = 0; x < stride; x++) {
      const left = x >= bpp ? line[x - bpp] : 0
      const up = prev[x]
      const upLeft = x >= bpp ? prev[x - bpp] : 0
      let v = raw[pos + x]
      switch (filter) {
        case 1: v += left; break
        case 2: v += up; break
        case 3: v += Math.floor((left + up) / 2); break
        case 4: v += paeth(left, up, upLeft); break
      }
      line[x] = v & 255
    }
    pos += stride
  }
  return { width, height, rgba }
}

function chunk(type: string, data: Buffer): Buffer {
  const head = Buffer.alloc(4)
  head.writeUInt32BE(data.length)
  const body = Buffer.concat([Buffer.from(type, 'ascii'), data])
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(body) >>> 0)
  return Buffer.concat([head, body, crc])
}

function encodeRgba(bmp: Bitmap): Buffer {
  const stride = bmp.width * 4
  const filtered = Buffer.alloc((stride + 1) * bmp.height)
  for (let y = 0; y < bmp.height; y++) {
    filtered[y * (stride + 1)] = 0 // filter: None
    bmp.rgba.copy(filtered, y * (stride + 1) + 1, y * stride, (y + 1) * stride)
  }
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(bmp.width, 0)
  ihdr.writeUInt32BE(bmp.height, 4)
  ihdr[8] = 8 // bit depth
  ihdr[9] = 6 // color type: RGBA
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(filtered, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

/** 把精确等于 #1D1D1D 的像素 alpha 置 0（CLI 渲染背景不透明；其余像素一律不动） */
function stripBackground(bmp: Bitmap): number {
  let cleared = 0
  for (let o = 0; o < bmp.rgba.length; o += 4) {
    if (bmp.rgba[o] === 29 && bmp.rgba[o + 1] === 29 && bmp.rgba[o + 2] === 29 && bmp.rgba[o + 3] === 255) {
      bmp.rgba[o + 3] = 0
      cleared++
    }
  }
  return cleared
}

// ---- 主流程：每工程一个会话连拍 → 统一抠色 → 写入 thumbs/ ----
function frameName(species: string, breed: string, variant: string, stage: number): string {
  return `${species}-${breed}-${variant}-${stage}.png`
}

async function shootSession(spec: (typeof SPECIES)[number], staging: string): Promise<string[]> {
  const written: string[] = []
  const session = new Session(path.resolve(scriptDir, spec.riveFile))
  try {
    for (const breed of spec.breeds) {
      for (const variant of VARIANTS) {
        const p = palette(spec.key, breed, variant)
        for (let stage = 0; stage < STAGE_ENUM.length; stage++) {
          await session.cmd(`data stage=${STAGE_ENUM[stage]}`)
          await session.cmd(`data variant=${variant}`)
          if (spec.breeds.length > 1) await session.cmd(`data breed=${breed}`) // 鸡/鸭没有 breed 属性
          await session.cmd(`data primary=${p.body.slice(1)}`)
          await session.cmd(`data secondary=${p.belly.slice(1)}`)
          await session.cmd(`data accent=${p.accent.slice(1)}`)
          await session.cmd('data mood=happy')
          await session.cmd('data sleep=false')
          await session.cmd('data prefersReducedMotion=true')
          await session.cmd(`advance ${SETTLE_FRAMES}`)
          const out = path.join(staging, frameName(spec.key, breed, variant, stage))
          await session.cmd(`screenshot ${out.replaceAll('\\', '/')}`)
          written.push(out)
        }
      }
    }
    await session.close()
  } catch (e) {
    session.child.kill()
    throw e
  }
  return written
}

async function main(): Promise<void> {
  const staging = await mkdtemp(path.join(tmpdir(), 'pet-thumbs-'))
  try {
    const expectTotal = SPECIES.reduce((n, s) => n + s.breeds.length * VARIANTS.length * STAGE_ENUM.length, 0)
    const frames: string[] = []
    for (const spec of SPECIES) {
      const shot = await shootSession(spec, staging)
      console.log(`${spec.riveFile}: ${shot.length} 帧`)
      frames.push(...shot)
    }
    if (frames.length !== expectTotal) {
      throw new Error(`帧数不对：${frames.length} ≠ ${expectTotal}`)
    }

    await mkdir(thumbsDir, { recursive: true })
    let minClear = Number.POSITIVE_INFINITY
    let maxClear = 0
    for (const f of frames) {
      const bmp = decodeRgba(await readFile(f))
      if (bmp.width !== 192 || bmp.height !== 192) throw new Error(`${f} 尺寸 ${bmp.width}×${bmp.height} ≠ 192×192`)
      const cleared = stripBackground(bmp)
      minClear = Math.min(minClear, cleared)
      maxClear = Math.max(maxClear, cleared)
      const out = path.join(thumbsDir, path.basename(f))
      await writeFile(out, encodeRgba(bmp))
      console.log(`${path.basename(f)}  透明 ${cleared}px`)
    }
    console.log(`完成：${frames.length} 张 → ${thumbsDir}（单张透明像素 ${minClear}–${maxClear}）`)
  } finally {
    await rm(staging, { recursive: true, force: true })
  }
}

// 多余的产物检查：thumbs 目录里不该有脚本枚举之外的文件
async function lint(): Promise<void> {
  const expect = new Set<string>()
  for (const spec of SPECIES) {
    for (const breed of spec.breeds) {
      for (const variant of VARIANTS) {
        for (let stage = 0; stage < STAGE_ENUM.length; stage++) {
          expect.add(frameName(spec.key, breed, variant, stage))
        }
      }
    }
  }
  const actual = await readdir(thumbsDir)
  const extra = actual.filter((f) => !expect.has(f))
  if (extra.length > 0) console.warn(`thumbs/ 有枚举之外的文件：${extra.join(', ')}`)
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  await main().then(lint)
}
