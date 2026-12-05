<script setup lang="ts">
// 宠物舞台：Rive 实时动画（Scene 画板 = 环境 + 嵌套角色），替代原来手绘 SVG 的 PetSprite。
// - 主机只写素材的 ViewModel：stage / mood / sleep / variant / breed + 三色 + prefersReducedMotion；
//   hunger / dirt / sick 仍是服务端给的分级，这里只做「病 > 饿 > 脏 > 开心」的查表。
// - 点击反应：四个素材的画板里都自带 click 监听器直接写 react，运行时默认把指针事件转发给画布，
//   所以主机绝不在 @click 里再 fire（会双触发）。键盘 / 读屏合成的 click 到不了画布，
//   由父组件调 fireReact() 补一次。
// - act（投喂 / 洗澡 / 治疗成功后父组件调 fireAct()）：素材按触发瞬间的心境选动画
//   （hungry→吃 / dirty→洗 / sick→治疗 / happy→开心），而状态机的触发器要到下一帧推进才被消费，
//   所以必须先 fire、再改心境，并把心境保持到动画播完，否则会播成通用「开心」。
// - 开屏封面：免费计划的 .riv 每次实例加载先播 ~2.5s 黑底 Rive logo（运行时无跳过选项）——
//   挂载后在画布上叠一张同款静帧（thumbs 预渲染 PNG，pointer-events:none 不挡素材内的 HitArea
//   listener），实例 Load 后固定 2800ms 开始 400ms 淡出（prefers-reduced-motion 直接隐藏），
//   淡出完 display:none 不再挡点击。静帧加载失败则不叠。
// - 加载失败（.riv 缺失 / wasm 起不来）→ 显示表情占位（fallback 插槽可替换）并 emit('failed')。
// - 离屏暂停不用自己写：运行时在 document.visibilitychange 时自己停 / 续 rAF。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { Rive, ViewModelInstance } from '@rive-app/canvas'
import {
  applyPetLook,
  loadRive,
  petRiveBuffer,
  SCENE_ARTBOARD,
  SCENE_STATE_MACHINE,
  SPECIES_EMOJI,
  type PetMoodKey,
  type PetStageLevel,
} from './riveHost'
import { petThumbUrl } from './thumbnail'
import type { PetSpeciesKey, PetVariant } from '../../types'

const props = withDefaults(
  defineProps<{
    species: PetSpeciesKey
    breed: string
    variant: PetVariant
    stage: PetStageLevel
    hunger?: 0 | 1 | 2
    dirt?: 0 | 1 | 2
    sick?: boolean
    sleep?: boolean
    size?: number // 画布 CSS 边长（px）；后备像素按 devicePixelRatio 撑开
    alt?: string // 无障碍名称；留空则整体对读屏隐藏（卡片文字已有物种名时用）
  }>(),
  { hunger: 0, dirt: 0, sick: false, sleep: false, size: 220, alt: '' },
)
const emit = defineEmits<{ (e: 'failed'): void }>()

const ACT_HOLD_MS = 1200 // 素材里 act 一次性动画最长 72 帧；播完前再触发本来也会被素材丢弃
const LOAD_TIMEOUT = 8000 // wasm / 文件加载既不回调 Load 也不回调 LoadError 时的保险
const COVER_DELAY_MS = 2800 // 开屏实测 ≤2.5s：Load 后固定等这么久再淡出（留余量）
const COVER_FADE_MS = 400 // 封面淡出时长

const canvas = ref<HTMLCanvasElement | null>(null)
const failed = ref(false)
const emoji = computed(() => SPECIES_EMOJI[props.species])

// ---- 开屏封面：静帧加载成功才叠；Load 后固定延时淡出，淡出完整个移除 ----
const coverUrl = computed(() => petThumbUrl(props.species, props.breed, props.variant, props.stage))
const coverLoaded = ref(false) // <img> 加载完成（否则保持透明，别闪破图）
const coverFade = ref(false) // 开始淡出
const coverGone = ref(false) // 淡出完成 / 加载失败：整个移除
let coverTimer: ReturnType<typeof setTimeout> | undefined
let coverFadeTimer: ReturnType<typeof setTimeout> | undefined

function resetCover(): void {
  clearTimeout(coverTimer)
  clearTimeout(coverFadeTimer)
  coverLoaded.value = false
  coverFade.value = false
  coverGone.value = false
  coverReactQueued = false
}

function scheduleCoverFade(): void {
  clearTimeout(coverTimer)
  clearTimeout(coverFadeTimer)
  coverTimer = setTimeout(() => {
    if (reducedMotion.value) {
      coverGone.value = true // 减少动态：直接隐藏不动画
      flushQueuedCoverReact()
      return
    }
    coverFade.value = true
    coverFadeTimer = setTimeout(() => {
      coverGone.value = true
      flushQueuedCoverReact()
    }, COVER_FADE_MS)
  }, COVER_DELAY_MS)
}

// 封面完全撤掉后补播封面窗口里排队的点击反应（见 handleTapWhileCovered）
function flushQueuedCoverReact(): void {
  if (!coverReactQueued) return
  coverReactQueued = false
  fireReact()
}

let rive: Rive | null = null
let vmi: ViewModelInstance | null = null
let mountedSpecies: PetSpeciesKey | null = null
let disposed = false
let generation = 0 // 换物种重建实例时，让旧实例迟到的回调失效
let loadTimer: ReturnType<typeof setTimeout> | undefined
let actTimer: ReturnType<typeof setTimeout> | undefined

// 心境映射（契约）：病 > 饿 > 脏 > 开心
const mood = computed<PetMoodKey>(() =>
  props.sick ? 'sick' : props.hunger >= 1 ? 'hungry' : props.dirt >= 1 ? 'dirty' : 'happy',
)

// act 触发瞬间的心境：动画播完前一直保持（见 fireAct）
let actMood: PetMoodKey = 'happy'
let actHeld = false

// 减少动态：跟随系统设置，变化时实时推送
const motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
const reducedMotion = ref(motionQuery.matches)
function onMotionChange(e: MediaQueryListEvent): void {
  reducedMotion.value = e.matches
}

// push：把当前全部外观写进 ViewModel（幂等，只写有变化的）
// 跨物种切换时，watch([breed,...]) 先于 flush:'post' 的 species watch 触发：
// 若当前已挂载实例仍属于旧物种则跳过，等新物种实例 onLoad 再写入，避免枚举不匹配警告。
function push(): void {
  if (!vmi || mountedSpecies !== props.species) return
  applyPetLook(vmi, props.species, {
    stage: props.stage,
    mood: actHeld ? actMood : mood.value,
    sleep: props.sleep,
    breed: props.breed,
    variant: props.variant,
    reducedMotion: reducedMotion.value,
  })
}

watch(() => [props.stage, props.breed, props.variant, props.sleep, mood.value, reducedMotion.value], push)

// 按 devicePixelRatio 撑开后备像素。不用 resizeDrawingSurfaceToCanvas()：它量的是 getBoundingClientRect()，
// 揭晓弹窗的 animate-pop 缩放中途会量小；clientWidth 是排版尺寸，不受 transform 影响。
function fitSurface(): void {
  const el = canvas.value
  if (!el || !rive) return
  const dpr = window.devicePixelRatio || 1
  el.width = Math.round(el.clientWidth * dpr)
  el.height = Math.round(el.clientHeight * dpr)
  rive.devicePixelRatioUsed = dpr
  rive.resizeToCanvas()
}
// size 变了等 DOM 改完再撑后备像素（pre-flush 时量到的还是旧尺寸）
watch(() => props.size, fitSurface, { flush: 'post' })

function teardown(): void {
  clearTimeout(loadTimer)
  clearTimeout(actTimer)
  clearTimeout(coverTimer)
  clearTimeout(coverFadeTimer)
  actHeld = false
  rive?.cleanup()
  rive = null
  vmi = null
  mountedSpecies = null
}

function fail(): void {
  if (failed.value) return
  teardown()
  coverGone.value = true // 画布换成了表情占位：封面别再浮在它上面
  failed.value = true
  emit('failed')
}

async function mount(): Promise<void> {
  const gen = ++generation
  const targetSpecies = props.species
  resetCover()
  const loaded = await Promise.all([loadRive(), petRiveBuffer(targetSpecies)]).catch((e: unknown) => {
    console.warn('[pet-rive]', e)
    return null
  })
  if (!loaded) {
    if (!disposed && gen === generation) fail()
    return
  }
  const [m, buffer] = loaded
  const el = canvas.value
  if (disposed || failed.value || gen !== generation || !el) return

  let r: Rive
  try {
    r = new m.Rive({
      canvas: el,
      buffer,
      artboard: SCENE_ARTBOARD,
      stateMachine: SCENE_STATE_MACHINE,
      autoplay: true,
      autoBind: true,
      // 默认运行时会在画布上 preventDefault touchstart：既挡住手机上从舞台开始的页面滚动，
      // 也会吞掉外层按钮的 click（气泡台词出不来）。打开后滚动与 click 都照常。
      isTouchScrollEnabled: true,
      layout: new m.Layout({ fit: m.Fit.Contain, alignment: m.Alignment.Center }),
      // Load 在第一次推进 / 绘制之前触发：此刻写值，首帧就是目标阶段与毛色（契约：三色必须在首帧前设好）
      onLoad: () => {
        if (disposed || gen !== generation) return
        clearTimeout(loadTimer)
        vmi = r.viewModelInstance
        if (!vmi) {
          fail()
          return
        }
        mountedSpecies = targetSpecies
        fitSurface()
        push()
        scheduleCoverFade() // 实例加载成功：开屏倒计时开始，2800ms 后淡出封面
      },
      onLoadError: (e) => {
        console.warn('[pet-rive] load error:', e.data)
        if (disposed || gen !== generation) return
        fail()
      },
    })
  } catch (e) {
    // new Rive 同步抛错（如 buffer 解析失败）：不兜底会变成未捕获异常，舞台永远黑着
    console.warn('[pet-rive]', e)
    if (!disposed && gen === generation) fail()
    return
  }
  // 立刻记下实例：加载途中卸载 / 超时也能被 teardown 回收
  rive = r
  loadTimer = setTimeout(() => {
    if (gen === generation) fail()
  }, LOAD_TIMEOUT)
}

// 换物种（送走后领养另一只）：释放旧实例、清掉失败态，在同一个画布上重建
watch(
  () => props.species,
  () => {
    teardown()
    failed.value = false
    mount()
  },
  { flush: 'post' },
)

// 投喂 / 洗澡 / 治疗成功后调用——必须先把 act 发出去，父组件再落地新的宠物状态。
// 睡着时素材对 act 无反应（鸡 / 鸭）或会把睡姿打断（狗）：夜间不触发。
function fireAct(): void {
  if (!vmi || props.sleep || actHeld) return
  actMood = mood.value
  actHeld = true
  vmi.trigger('act')?.trigger()
  clearTimeout(actTimer)
  actTimer = setTimeout(() => {
    actHeld = false
    push() // 动画播完，再切到服务端算出来的新心境
  }, ACT_HOLD_MS)
}

// 切换宠物时立即解除上一只宠物的 act 心境锁定，避免同物种切换时短暂沿用旧心境
function resetAct(): void {
  clearTimeout(actTimer)
  actHeld = false
  push()
}

// 轻拍反应。指针点击已由素材内的监听器触发，这里只给键盘 / 读屏的激活用（见文件头）
function fireReact(): void {
  vmi?.trigger('react')?.trigger()
}

// 点击落在开屏封面窗口里：素材内 listener 确实会播跳跳，但在封面后面、看不见——像「点了没反应」。
// 不能提前撤封面（下面的开屏还在播，撤了只会露出黑屏）——把这次点击记下，封面淡出完成后立刻补播。
let coverReactQueued = false

function handleTapWhileCovered(): void {
  if (coverGone.value) return // 封面已撤：素材内 listener 已经直接响应过，不用补
  coverReactQueued = true
}

defineExpose({ fireAct, resetAct, fireReact, handleTapWhileCovered })

onMounted(() => {
  motionQuery.addEventListener('change', onMotionChange)
  // 跨不同 DPR 的屏幕时撑一次后备像素
  window.addEventListener('resize', fitSurface)
  mount()
})

onBeforeUnmount(() => {
  disposed = true
  motionQuery.removeEventListener('change', onMotionChange)
  window.removeEventListener('resize', fitSurface)
  teardown()
})
</script>

<template>
  <span class="relative flex items-center justify-center" :style="{ width: size + 'px', height: size + 'px' }">
    <canvas
      v-if="!failed"
      ref="canvas"
      class="block"
      :style="{ width: size + 'px', height: size + 'px' }"
      aria-hidden="true"
    />
    <!-- 开屏封面：同款静帧盖住黑底 logo；加载失败不叠（error → 移除），淡出完整个移除不挡点击 -->
    <img
      v-if="!failed && !coverGone"
      :src="coverUrl"
      class="pointer-events-none absolute top-0 left-0"
      :width="size"
      :height="size"
      :class="coverLoaded && !coverFade ? 'opacity-100' : 'opacity-0'"
      :style="{ transition: `opacity ${COVER_FADE_MS}ms ease-out` }"
      alt=""
      aria-hidden="true"
      draggable="false"
      decoding="async"
      @load="coverLoaded = true"
      @error="coverGone = true"
    />
    <!-- 加载失败：同样大小的框里放表情占位 -->
    <slot v-else-if="failed" name="fallback" :emoji="emoji" :size="size">
      <span class="leading-none" :style="{ fontSize: Math.round(size * 0.5) + 'px' }" aria-hidden="true">
        {{ emoji }}
      </span>
    </slot>
    <span v-if="alt" class="sr-only">{{ alt }}</span>
  </span>
</template>
