// 缩略图生成脚本（构建期，产物已入库，日常不需要跑）。
// 背景：免费计划发布的 .riv 每次实例加载先播 ~2.5s 黑底 Rive logo 开屏，运行时离屏渲染缩略图
// 同样会带上水印/开屏——所以改用 Rive CLI 从【工程】（web/pets/<file>/，非发布产物）预渲染静帧 PNG：
// 工程截帧无水印。产物提交入库后，运行时（thumbnail.ts）只按约定 URL 读图，构建不再依赖 rive CLI。
//
// 重跑方式（需要本机 Rive CLI，工程有改动、要刷新缩略图时）：
//   cd web && node pets/gen-thumbs.mts
//
// 做什么：
// 1. 180 张带环境背景的正式预览图（12 品种 × 3 毛色 × 5 阶段）：
//    - 每个工程一个 `rive . --artboard=Scene --commands --scale=0.48`（240×240）会话连拍；
//    - 直接保留完整的 Scene 环境背景（无抠色黑边、无实心黑影椭圆；同时在 PetStage 开屏封面时
//      100% 遮住底层黑底 Rive logo 并无缝淡出衔接到实时舞台）。
//    - 产物：web/public/pets/thumbs/<species>-<breed>-<variant>-<stage>.png
// 2. 12 张透明底剪影图（每品种 1 张，供图鉴未发现格 `brightness-0` 使用）：
//    - 从默认角色画板（无背景）以 stage=baby、common 截帧，抠掉 #1D1D1D 背景与地面阴影椭圆，
//      得到干净的纯角色轮廓。
//    - 产物：web/public/pets/thumbs/sil-<species>-<breed>.png
// 零依赖：剪影 PNG 抠图用 node:zlib 手写，不引 native 依赖。
import { spawn } from 'node:child_process'
import { copyFile, mkdir, mkdtemp, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { crc32, deflateSync, inflateSync } from 'node:zlib'
import { palette } from '../src/components/pet/catalog.ts'

const RIVE_EXE = 'C:/Users/Ryan/.rive/bin/rive.exe'
const SCENE_SCALE = 0.48 // 500×500 Scene 画板 → 240×240（兼顾 96px@2x 缩略图与 220px 舞台开屏封面）
const SIL_SCALE = 0.384 // 500×500 角色画板 → 192×192（图鉴剪影 56px 显示）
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
  child: ReturnType<typeof spawn>
  private buf = ''
  private replies: string[] = []
  private wake: (() => void) | null = null
  private exit: Promise<number>

  constructor(cwd: string, args: string[]) {
    this.child = spawn(RIVE_EXE, ['.', '--commands', ...args], {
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

// ---- PNG：零依赖解码（unfilter）→ 剪影抠底 → 重编码（每行 filter 0）----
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

/**
 * 剪影专用抠底：把 CLI 背景（#1D1D1D）与地面阴影椭圆（12% 黑叠 #1D1D1D ≈ #191919）全部置透明，
 * 保留的宠物本体统一转为纯黑（rgb=0,0,0），确保图鉴未发现格剪影干干净净、不带底影黑饼。
 */
function makeSilhouette(bmp: Bitmap): number {
  let kept = 0
  for (let o = 0; o < bmp.rgba.length; o += 4) {
    const r = bmp.rgba[o]
    const g = bmp.rgba[o + 1]
    const b = bmp.rgba[o + 2]
    const max = Math.max(r, g, b)
    const min = Math.min(r, g, b)
    // #1D1D1D(29) 及地面阴影叠色(~25) 都是低亮度无色差深灰；所有宠物本体像素（含黑柴/哈士奇/黑眼）均高于此阈值或带色相
    if (max <= 31 && max - min <= 2) {
      bmp.rgba[o] = 0
      bmp.rgba[o + 1] = 0
      bmp.rgba[o + 2] = 0
      bmp.rgba[o + 3] = 0
    } else {
      bmp.rgba[o] = 0
      bmp.rgba[o + 1] = 0
      bmp.rgba[o + 2] = 0
      bmp.rgba[o + 3] = 255
      kept++
    }
  }
  return kept
}

// ---- 主流程：每工程拍 Scene 预览图 + 裸画板剪影图 → 写入 thumbs/ ----
function frameName(species: string, breed: string, variant: string, stage: number): string {
  return `${species}-${breed}-${variant}-${stage}.png`
}

function silhouetteName(species: string, breed: string): string {
  return `sil-${species}-${breed}.png`
}

async function shootScenes(spec: (typeof SPECIES)[number], staging: string): Promise<string[]> {
  const written: string[] = []
  const session = new Session(path.resolve(scriptDir, spec.riveFile), [
    '--artboard=Scene',
    `--scale=${SCENE_SCALE}`,
  ])
  try {
    for (const breed of spec.breeds) {
      for (const variant of VARIANTS) {
        const p = palette(spec.key, breed, variant)
        for (let stage = 0; stage < STAGE_ENUM.length; stage++) {
          await session.cmd(`data stage=${STAGE_ENUM[stage]}`)
          await session.cmd(`data variant=${variant}`)
          if (spec.breeds.length > 1) await session.cmd(`data breed=${breed}`)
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

async function shootSilhouettes(spec: (typeof SPECIES)[number], staging: string): Promise<string[]> {
  const written: string[] = []
  const session = new Session(path.resolve(scriptDir, spec.riveFile), [`--scale=${SIL_SCALE}`])
  try {
    for (const breed of spec.breeds) {
      const p = palette(spec.key, breed, 'common')
      await session.cmd('data stage=baby')
      await session.cmd('data variant=common')
      if (spec.breeds.length > 1) await session.cmd(`data breed=${breed}`)
      await session.cmd(`data primary=${p.body.slice(1)}`)
      await session.cmd(`data secondary=${p.belly.slice(1)}`)
      await session.cmd(`data accent=${p.accent.slice(1)}`)
      await session.cmd('data mood=happy')
      await session.cmd('data sleep=false')
      await session.cmd('data prefersReducedMotion=true')
      await session.cmd(`advance ${SETTLE_FRAMES}`)
      const out = path.join(staging, silhouetteName(spec.key, breed))
      await session.cmd(`screenshot ${out.replaceAll('\\', '/')}`)
      written.push(out)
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
    const expectScenes = SPECIES.reduce((n, s) => n + s.breeds.length * VARIANTS.length * STAGE_ENUM.length, 0)
    const expectSils = SPECIES.reduce((n, s) => n + s.breeds.length, 0)
    const sceneFrames: string[] = []
    const silFrames: string[] = []

    for (const spec of SPECIES) {
      const shot = await shootScenes(spec, staging)
      const sils = await shootSilhouettes(spec, staging)
      console.log(`${spec.riveFile}: ${shot.length} 张场景图 + ${sils.length} 张剪影`)
      sceneFrames.push(...shot)
      silFrames.push(...sils)
    }
    if (sceneFrames.length !== expectScenes) {
      throw new Error(`场景帧数不对：${sceneFrames.length} ≠ ${expectScenes}`)
    }
    if (silFrames.length !== expectSils) {
      throw new Error(`剪影帧数不对：${silFrames.length} ≠ ${expectSils}`)
    }

    await mkdir(thumbsDir, { recursive: true })
    for (const f of sceneFrames) {
      await copyFile(f, path.join(thumbsDir, path.basename(f)))
    }
    for (const f of silFrames) {
      const bmp = decodeRgba(await readFile(f))
      const kept = makeSilhouette(bmp)
      await writeFile(path.join(thumbsDir, path.basename(f)), encodeRgba(bmp))
      console.log(`${path.basename(f)}  剪影有效像素 ${kept}px`)
    }
    console.log(`完成：${sceneFrames.length} 张场景预览图 + ${silFrames.length} 张剪影 → ${thumbsDir}`)
  } finally {
    await rm(staging, { recursive: true, force: true })
  }
}

// 多余的产物检查：thumbs 目录里不该有脚本枚举之外的文件
async function lint(): Promise<void> {
  const expect = new Set<string>()
  for (const spec of SPECIES) {
    for (const breed of spec.breeds) {
      expect.add(silhouetteName(spec.key, breed))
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
