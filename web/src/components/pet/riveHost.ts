// Rive 运行时接入的共享部分（PetStage.vue 实时舞台 与 thumbnail.ts 缩略图 共用）：
// - 每物种的画板 / 状态机 / 文件名对照表（四素材契约的要点都写在下面的注释里；
//   原始契约文档 .superpowers/sdd/2026-11-29-pet/integration-contract.md 不入库）；
// - 运行时按需加载 + wasm 自托管；
// - `.riv` 字节按物种取一次、全页共用；
// - 把「阶段 / 心境 / 睡眠 / 品种 / 毛色 / 三色 / 减少动态」一次性写进素材的 ViewModel `Pet`。
// 调色板权威仍是 catalog.ts 的 palette()：素材只绑了 primary/secondary/accent 三个颜色，眼色等由素材画死。
import type { ViewModelInstance } from '@rive-app/canvas'
// 运行时默认从 unpkg / jsdelivr 拉 rive.wasm——本站是一个自包含的静态二进制，wasm 改为随构建产物
// 哈希到 /assets/ 下同源加载（Go 的 mime 内置表把 .wasm 识别为 application/wasm）。
import riveWasmUrl from '@rive-app/canvas/rive.wasm?url'
import { palette } from './catalog'
import type { PetSpeciesKey, PetStageLevel, PetVariant } from '../../types'

export type { PetStageLevel }
export type PetMoodKey = 'happy' | 'hungry' | 'dirty' | 'sick'

/** 写给素材的全部外观状态 */
export interface PetLook {
  stage: PetStageLevel
  mood: PetMoodKey
  sleep: boolean
  breed: string
  variant: PetVariant
  reducedMotion: boolean
}

/** 后端 StageOf 的 0–4 → 素材 `stage` 枚举 key（契约序：幼崽 / 幼年 / 少年 / 青年 / 成年） */
export const STAGE_ENUM = ['baby', 'infant', 'juvenile', 'teen', 'adult'] as const

/** 加载失败时的表情占位（按物种） */
export const SPECIES_EMOJI: Record<PetSpeciesKey, string> = {
  chicken: '🐔',
  duck: '🦆',
  cat: '🐱',
  dog: '🐶',
}

interface SpeciesRive {
  /** `web/public/pets/<file>.riv` */
  file: string
  /** 角色画板（透明底、PetSM）：构建期缩略图从它截帧（gen-thumbs.mts），运行时舞台只用 Scene */
  artboard: string
}

/** 物种 key（后端 chicken）→ 素材文件名（chick）与角色画板名 */
const SPECIES_RIVE: Record<PetSpeciesKey, SpeciesRive> = {
  chicken: { file: 'chick', artboard: 'Chick' },
  duck: { file: 'duck', artboard: 'Duck' },
  cat: { file: 'cat', artboard: 'Cat' },
  dog: { file: 'dog', artboard: 'Dog' },
}

/** 舞台画板与状态机：四个素材一致（Scene 嵌套角色 + NestedStateMachine 自动启动 PetSM，勿向 Scene 传 PetSM） */
export const SCENE_ARTBOARD = 'Scene'
export const SCENE_STATE_MACHINE = 'SceneSM'
/** 角色画板的状态机 */
export const PET_STATE_MACHINE = 'PetSM'

export function petArtboard(species: PetSpeciesKey): string {
  return SPECIES_RIVE[species].artboard
}

export type RiveModule = typeof import('@rive-app/canvas')

let loading: Promise<RiveModule> | null = null

// loadRive：首次调用才动态 import 运行时（rive.js 约 700 KB，单独成 chunk，不进主包），
// 并把 wasm 指到自托管副本；关掉 CDN 回退，失败一律走表情兜底，不向第三方发请求。
export function loadRive(): Promise<RiveModule> {
  loading ??= import('@rive-app/canvas').then((m) => {
    m.RuntimeLoader.setWasmUrl(riveWasmUrl)
    m.RuntimeLoader.setWasmFallbackUrl(null)
    return m
  })
  return loading
}

// 每物种的 .riv 字节只取一次（图鉴 36 格共用 4 份；/pets/*.riv 是 no-cache，省掉逐格 revalidate）。
// 不存在的文件会被 SPA 兜底成 index.html（200 + text/html）：按缺失处理，别喂给运行时去解析。
// 失败也留在表里：同一会话内不再重复请求，刷新页面即重试。
const rivFiles = new Map<string, Promise<ArrayBuffer>>()

export function petRiveBuffer(species: PetSpeciesKey): Promise<ArrayBuffer> {
  const file = SPECIES_RIVE[species].file
  let p = rivFiles.get(species)
  if (!p) {
    p = fetch(`/pets/${file}.riv`).then((r) => {
      if (!r.ok || /text\/html/i.test(r.headers.get('content-type') ?? '')) {
        throw new Error(`pets/${file}.riv 缺失`)
      }
      return r.arrayBuffer()
    })
    rivFiles.set(species, p)
  }
  return p
}

// '#RRGGBB' → rgb 三元组（palette() 的表值都是六位十六进制）
function hexToRgb(hex: string): [number, number, number] {
  const n = Number.parseInt(hex.slice(1), 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}

// setEnum：按 key 写枚举。`values` 在运行时里给的是 key 还是显示名未经浏览器核实——
// 先精确匹配，再忽略大小写匹配（'adult' ↔ 'Adult'），都对不上就放弃并告警，不乱设。
function setEnum(vmi: ViewModelInstance, name: string, key: string): void {
  const p = vmi.enum(name)
  if (!p) return // 该物种没有这个属性（如鸡 / 鸭没有 breed）
  const hit = p.values.includes(key) ? key : p.values.find((v) => v.toLowerCase() === key.toLowerCase())
  if (hit === undefined) {
    console.warn(`[pet-rive] 枚举 ${name} 没有值 ${key}（可选：${p.values.join(',')}）`)
    return
  }
  if (p.value !== hit) p.value = hit
}

// applyPetLook：把外观状态整份写进 ViewModel。必须在首帧渲染前调过一次（否则闪默认毛色）；
// 之后每次改动重调即可：枚举 / 布尔只写有变化的，三色每次重写（同值无副作用）。
export function applyPetLook(vmi: ViewModelInstance, species: PetSpeciesKey, look: PetLook): void {
  setEnum(vmi, 'stage', STAGE_ENUM[look.stage])
  setEnum(vmi, 'mood', look.mood)
  setEnum(vmi, 'variant', look.variant)
  setEnum(vmi, 'breed', look.breed) // 猫 / 狗必设；鸡 / 鸭没有该属性，自动跳过

  const sleep = vmi.boolean('sleep')
  if (sleep && sleep.value !== look.sleep) sleep.value = look.sleep
  const prm = vmi.boolean('prefersReducedMotion')
  if (prm && prm.value !== look.reducedMotion) prm.value = look.reducedMotion

  // 三色映射（契约）：body→primary、belly→secondary、accent→accent
  const p = palette(species, look.breed, look.variant)
  const [r1, g1, b1] = hexToRgb(p.body)
  const [r2, g2, b2] = hexToRgb(p.belly)
  const [r3, g3, b3] = hexToRgb(p.accent)
  vmi.color('primary')?.rgb(r1, g1, b1)
  vmi.color('secondary')?.rgb(r2, g2, b2)
  vmi.color('accent')?.rgb(r3, g3, b3)
}
