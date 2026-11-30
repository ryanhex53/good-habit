// 宠物缩略图：用 Rive 运行时离屏渲染一帧静帧 → data URL，按 `物种:品种:毛色:阶段` 缓存。
// 图鉴 36 格 + 首页卡 / 总览卡 / 领养卡都用它；舞台（要动的）用 PetStage.vue。
// - 同一 key 的并发请求合并成一个 Promise；失败（.riv 缺失 / 解析失败）解析为 ''，调用方显示表情占位。
// - 同时最多渲染 CONCURRENCY 个（每个是一份画板 + 状态机实例 + 一条 rAF），36 格排队而不是一起冲。
// - 每个实例用完立即 cleanup()，画布从 DOM 摘掉；任何路径都不会留下活实例。
import type { Rive } from '@rive-app/canvas'
import {
  applyPetLook,
  loadRive,
  petArtboard,
  petRiveBuffer,
  PET_STATE_MACHINE,
  type PetStageLevel,
} from './riveHost'
import type { PetSpeciesKey, PetVariant } from '../../types'

const PX = 192 // 位图边长：最大显示 96 px × 2 倍 DPR，缩到 32 px 也够清楚
// 首帧渲染前写完全部属性，再等这么多次推进才抓帧：阶段交叉淡变 400 ms + 品种 200 ms 都已落定，
// 且 60 帧（1 s）正好是猫 / 鸭 happy 循环的接缝（静止姿态），不会抓到半空中的弹跳。
const SETTLE_FRAMES = 60
const LOAD_TIMEOUT = 8000 // wasm / 文件加载既不回调 Load 也不回调 LoadError 时的保险
const CONCURRENCY = 4

const cache = new Map<string, Promise<string>>()
let active = 0
const waiting: (() => void)[] = []

// 超时：多半是标签页在后台（rAF 停了），与「文件缺失」区分开，前者不缓存
class TimeoutError extends Error {
  constructor() {
    super('pet thumbnail: timeout')
  }
}

// 简单信号量：没名额就排队；release 时把名额直接转交给队首（不先减再加，避免被新来的插队）
async function acquire(): Promise<void> {
  if (active >= CONCURRENCY) await new Promise<void>((resolve) => waiting.push(resolve))
  else active++
}

function release(): void {
  const next = waiting.shift()
  if (next) next()
  else active--
}

export function petThumbnail(
  species: PetSpeciesKey,
  breed: string,
  variant: PetVariant,
  stage: PetStageLevel,
): Promise<string> {
  const key = `${species}:${breed}:${variant}:${stage}`
  let p = cache.get(key)
  if (!p) {
    p = render(species, breed, variant, stage).catch((e: unknown) => {
      if (e instanceof TimeoutError) cache.delete(key)
      return ''
    })
    cache.set(key, p)
  }
  return p
}

async function render(
  species: PetSpeciesKey,
  breed: string,
  variant: PetVariant,
  stage: PetStageLevel,
): Promise<string> {
  const [m, buffer] = await Promise.all([loadRive(), petRiveBuffer(species)])
  await acquire()
  // 运行时用 ResizeObserver 看画布的排版尺寸，clientWidth 为 0 就不绘制——离屏画布必须真实挂在 DOM 上：
  // visibility:hidden 保留排版尺寸又看不见，fixed 定位不占文档流、不影响滚动。
  const canvas = document.createElement('canvas')
  canvas.width = PX
  canvas.height = PX
  Object.assign(canvas.style, {
    position: 'fixed',
    left: '0',
    top: '0',
    width: `${PX}px`,
    height: `${PX}px`,
    visibility: 'hidden',
    pointerEvents: 'none',
  })
  canvas.setAttribute('aria-hidden', 'true')
  document.body.appendChild(canvas)

  // 实例放在对象里：cleanup() 写在闭包里，直接用 let 会被 TS 按控制流收窄成 null
  const inst: { rive: Rive | null } = { rive: null }
  let timer: ReturnType<typeof setTimeout> | undefined
  try {
    return await new Promise<string>((resolve, reject) => {
      let applied = false
      let frames = 0
      let done = false
      const finish = (err?: Error): void => {
        if (done) return
        done = true
        if (err) reject(err)
        else resolve(canvas.toDataURL('image/png'))
      }
      inst.rive = new m.Rive({
        canvas,
        buffer,
        artboard: petArtboard(species),
        stateMachine: PET_STATE_MACHINE,
        autoplay: true,
        autoBind: true,
        layout: new m.Layout({ fit: m.Fit.Contain, alignment: m.Alignment.Center }),
        onLoad: () => {
          const vmi = inst.rive?.viewModelInstance
          if (!vmi) {
            finish(new Error('pet thumbnail: no view model'))
            return
          }
          // Load 在第一次推进 / 绘制之前触发：此刻写值，首帧就是目标阶段与毛色，不闪默认色。
          // 缩略图一律开心、醒着、减少动态（呼吸 / 眨眼 / 环境停住，抓到的才是稳定的静帧）。
          applyPetLook(vmi, species, { stage, mood: 'happy', sleep: false, breed, variant, reducedMotion: true })
          applied = true
        },
        onLoadError: (e) => finish(new Error(`pet thumbnail: ${String(e.data)}`)),
        // Advance 在状态机推进之后、本帧绘制之前触发：多数一帧再抓，拿到的才是第 SETTLE_FRAMES 帧的画面
        onAdvance: () => {
          if (!applied) return
          frames++
          if (frames === SETTLE_FRAMES + 1) finish()
        },
      })
      timer = setTimeout(() => finish(new TimeoutError()), LOAD_TIMEOUT)
    })
  } finally {
    clearTimeout(timer)
    inst.rive?.cleanup()
    canvas.remove()
    release()
  }
}
