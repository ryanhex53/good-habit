<script setup lang="ts">
// 孩子端宠物页：无宠物 → 四张物种卡领养；有宠物 → 舞台 + 名字/性格 + 三条进度条 + 投喂 / 洗澡 / 治疗 + 图鉴 / 送去乐园。
// - 阈值不在前端推导：hunger / dirt / mood / sick 由服务端给出，进度条只按 hunger / dirt 分级换色；
//   动作前置条件（饱食 ≤ 60 才能投喂等）与服务端 actDefs 一致，只用来提前禁用按钮。
// - 台词函数 moodLine / tapLine 每次调用都重新随机：只在状态变化 / 点击时调一次并记进 ref，不直接绑模板。
// - 领养：POST 成功 → 开箱揭晓弹窗（PetRevealDialog）→ 弹窗关闭时才 applyAdopted 落地（宠物、余额、−N 浮标一起出现）。
// - 舞台是 Rive 实时动画（PetStage）：点击反应由素材自带的监听器触发，主机不再 fire；投喂 / 洗澡 / 治疗成功
//   要先 fireAct() 再落地新状态（素材按触发瞬间的心境选动画）；夜间传 sleep=true（窗口见 sleepWindow）。
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, errMsg } from '../../api'
import TickNumber from '../../components/TickNumber.vue'
import PetCollectionDialog from '../../components/pet/PetCollectionDialog.vue'
import PetRevealDialog from '../../components/pet/PetRevealDialog.vue'
import PetStage from '../../components/pet/PetStage.vue'
import PetThumb from '../../components/pet/PetThumb.vue'
import { RARITY_NAME, SPECIES_LABEL, moodLine, tapLine } from '../../components/pet/catalog'
import { useDialogs } from '../../composables/useDialogs'
import { useToast } from '../../composables/useToast'
import type {
  PetActionResp,
  PetCollection,
  PetInfo,
  PetReleaseResp,
  PetRenameResp,
  PetSpeciesKey,
} from '../../types'

type PetAction = 'feed' | 'bath' | 'treat'

const dialogs = useDialogs()
const toast = useToast()

// info 为 null = 还没拿到 /api/pet：整页不渲染，避免先闪一下 0 分
const info = ref<PetInfo | null>(null)
const pet = computed(() => info.value?.pet ?? null)
const busy = ref(false) // 有写请求在途：禁掉会扣分 / 改状态的按钮，防连点

// 领养卡的代表形象（幼崽、普通毛色）：鸡 / 鸭 yellow、猫 orange、狗 shiba
const SPECIES: { key: PetSpeciesKey; breed: string }[] = [
  { key: 'chicken', breed: 'yellow' },
  { key: 'duck', breed: 'yellow' },
  { key: 'cat', breed: 'orange' },
  { key: 'dog', breed: 'shiba' },
]

// ---- 睡眠窗口：默认 21:00–07:00（本地时间，可跨午夜）；验收时可用 localStorage['gh-sleep-demo'] = "HH:MM-HH:MM"
//      覆盖（如 "00:00-23:59" 全天睡、"07:00-07:00" 全天醒），格式非法则忽略用默认。每 60 秒 + 页面回前台重算 ----
const SLEEP_WINDOW = '21:00-07:00'
const SLEEP_DEMO_KEY = 'gh-sleep-demo'
const SLEEP_TICK_MS = 60_000

// "HH:MM-HH:MM" → 当日分钟数 [起, 止]；格式 / 范围非法返回 null
function parseWindow(s: string): [number, number] | null {
  const m = /^(\d{1,2}):(\d{2})-(\d{1,2}):(\d{2})$/.exec(s.trim())
  if (!m) return null
  const [h1, m1, h2, m2] = m.slice(1, 5).map(Number)
  if (h1 > 23 || h2 > 23 || m1 > 59 || m2 > 59) return null
  return [h1 * 60 + m1, h2 * 60 + m2]
}

// localStorage 在禁用存储的隐私模式下会抛错：当作没设
function demoWindow(): string | null {
  try {
    return localStorage.getItem(SLEEP_DEMO_KEY)
  } catch {
    return null
  }
}

function sleepWindow(): [number, number] {
  const demo = demoWindow()
  const parsed = demo === null ? null : parseWindow(demo)
  // SLEEP_WINDOW 是合法字面量，parseWindow 不会对它返回 null
  return parsed ?? parseWindow(SLEEP_WINDOW)!
}

function isSleeping(now: Date = new Date()): boolean {
  const [start, end] = sleepWindow()
  const t = now.getHours() * 60 + now.getMinutes()
  // 起 ≤ 止：普通区间（含起不含止）；起 > 止：跨午夜
  return start <= end ? t >= start && t < end : t >= start || t < end
}

const sleeping = ref(isSleeping())
let sleepTick: ReturnType<typeof setInterval> | undefined

// ---- 扣分浮动标签（与转盘页同款）----
const floatText = ref('')
let floatTimer: ReturnType<typeof setTimeout> | undefined
const prefersReduced = () =>
  window.matchMedia('(prefers-reduced-motion: reduce)').matches

function showFloat(cost: number) {
  if (prefersReduced()) return
  floatText.value = '−' + cost // − 是 U+2212 减号，不是连字符
  if (floatTimer !== undefined) clearTimeout(floatTimer)
  floatTimer = setTimeout(() => {
    floatText.value = ''
    floatTimer = undefined
  }, 750)
}

// ---- 舞台实例：投喂 / 洗澡 / 治疗成功后先 fireAct()，键盘激活时补 fireReact() ----
const stage = ref<InstanceType<typeof PetStage> | null>(null)

// ---- 气泡台词：点击回应优先，否则显示状态台词 ----
const tapText = ref('')
let tapTimer: ReturnType<typeof setTimeout> | undefined
const moodText = ref('')

// 状态台词只在 mood / hunger / dirt / sick / personality / species 变化时重抽一次
const moodKey = computed(() => {
  const p = pet.value
  return p ? `${p.species}|${p.personality}|${p.mood}|${p.hunger}|${p.dirt}|${p.sick}` : ''
})
watch(
  moodKey,
  () => {
    moodText.value = pet.value ? moodLine(pet.value) : ''
    tapText.value = '' // 状态变了，点击回应让位给状态台词
  },
  { immediate: true },
)

// ---- 数据 ----
async function load() {
  info.value = await api<PetInfo>('GET', '/api/pet')
}

// 四张卡同一个价：余额够不够领养（不够的卡片置灰、文案「积分不够」）
const canAdopt = computed(
  () => info.value !== null && info.value.balance >= info.value.prices.adopt,
)

// 开箱揭晓：POST 成功先把整份响应存起来（挂载弹窗），弹窗关闭时再落地
const reveal = ref<PetActionResp | null>(null)

async function adopt(species: PetSpeciesKey) {
  if (busy.value || !info.value || !canAdopt.value) return
  const name = await dialogs.prompt({
    title: '给它取个名字',
    label: '名字（1–8 个字）',
    confirmText: '领养',
  })
  if (name === null) return
  busy.value = true
  try {
    reveal.value = await api<PetActionResp>('POST', '/api/pet/adopt', { species, name })
  } catch (e) {
    toast.show(errMsg(e))
    load().catch(() => undefined)
  } finally {
    busy.value = false
  }
}

// 弹窗关闭（按钮 / Esc / 遮罩都走这里）：落地领养结果——宠物不会因为弹窗怎么关而丢
function finishAdopt() {
  if (!reveal.value) return
  applyAdopted(reveal.value)
  reveal.value = null
}

function applyAdopted(resp: PetActionResp) {
  if (!info.value) return
  info.value.pet = resp.pet
  info.value.balance = resp.balance
  showFloat(Math.abs(resp.entry.delta))
}

async function act(action: PetAction) {
  const cur = pet.value
  if (busy.value || !cur) return
  busy.value = true
  const prevStage = cur.stage
  try {
    const resp = await api<PetActionResp>('POST', '/api/pet/' + action)
    if (!info.value) return
    // 素材按触发瞬间的心境选动画（饿→吃 / 脏→洗 / 病→治疗）：先把 act 发出去，再落地新状态；
    // PetStage 会把心境保持到动画播完。错误路径不触发。
    stage.value?.fireAct()
    info.value.pet = resp.pet
    info.value.balance = resp.balance
    showFloat(Math.abs(resp.entry.delta))
    // 成长里程碑：这次照料让阶段提升
    if (resp.pet.stage > prevStage) {
      toast.show(`🎉 ${resp.pet.name} 长成${resp.pet.stageName}啦！`)
    }
  } catch (e) {
    toast.show(errMsg(e))
    load().catch(() => undefined)
  } finally {
    busy.value = false
  }
}

async function rename() {
  const cur = pet.value
  if (busy.value || !cur) return
  const name = await dialogs.prompt({
    title: '改名字',
    label: '新名字（1–8 个字）',
    value: cur.name,
    confirmText: '保存',
  })
  if (name === null || name === cur.name) return
  busy.value = true
  try {
    const resp = await api<PetRenameResp>('PATCH', '/api/pet', { name })
    if (info.value) info.value.pet = resp.pet
  } catch (e) {
    toast.show(errMsg(e))
    load().catch(() => undefined) // 陈旧标签页（别处已送走）→ 重取，别留着旧名字
  } finally {
    busy.value = false
  }
}

async function release() {
  const cur = pet.value
  if (busy.value || !cur) return
  const ok = await dialogs.confirm({
    title: '送去宠物乐园',
    message: `把${cur.name}送去宠物乐园？它会留在图鉴里，之后就能领养新的小伙伴了。`,
    confirmText: '送它去',
    cancelText: '再想想',
  })
  if (!ok) return
  busy.value = true
  try {
    const r = await api<PetReleaseResp>('POST', '/api/pet/release')
    if (!info.value) return
    info.value.pet = null
    info.value.balance = r.balance
    collection.value = null // 图鉴会变（纪念册多一条、那一格的阶段定格）：下次打开重拉
  } catch (e) {
    toast.show(errMsg(e))
    load().catch(() => undefined)
  } finally {
    busy.value = false
  }
}

// ---- 图鉴 + 纪念册：首次打开才拉 /api/pet/collection，之后复用；送走一只后置空（见 release）----
const collection = ref<PetCollection | null>(null)
const showCollection = ref(false)

async function openCollection() {
  if (busy.value) return
  if (!collection.value) {
    busy.value = true
    try {
      collection.value = await api<PetCollection>('GET', '/api/pet/collection')
    } catch (e) {
      toast.show(errMsg(e))
      return
    } finally {
      busy.value = false
    }
  }
  showCollection.value = true
}

// 点一下宠物：随机回应；回应停留几秒后气泡回到状态台词。
// 跳动由素材内的 click 监听器触发（运行时把指针事件转发到画布）；键盘 / 读屏合成的 click（detail === 0）
// 不经过画布，补一次 fireReact()，否则 Enter 摸它只有台词没有反应。
function onTap(e: MouseEvent) {
  const cur = pet.value
  if (!cur) return
  if (e.detail === 0) stage.value?.fireReact()
  tapText.value = tapLine(cur)
  if (tapTimer !== undefined) clearTimeout(tapTimer)
  tapTimer = setTimeout(() => {
    tapText.value = ''
    tapTimer = undefined
  }, 3000)
}

// 衰减是惰性计算的：回到前台时数值已经变了，重取一次；顺便重算睡眠（后台可能跨过 21:00 / 07:00）
function onVisible() {
  sleeping.value = isSleeping()
  if (document.visibilityState === 'visible') load().catch(() => undefined)
}
function onFocus() {
  load().catch(() => undefined)
}

onMounted(() => {
  load().catch(() => undefined)
  document.addEventListener('visibilitychange', onVisible)
  window.addEventListener('focus', onFocus)
  sleepTick = setInterval(() => {
    sleeping.value = isSleeping()
  }, SLEEP_TICK_MS)
})

onUnmounted(() => {
  document.removeEventListener('visibilitychange', onVisible)
  window.removeEventListener('focus', onFocus)
  clearInterval(sleepTick)
  if (floatTimer !== undefined) clearTimeout(floatTimer)
  if (tapTimer !== undefined) clearTimeout(tapTimer)
})

// ---- 进度条 ----
const STAT_MAX = 100 // 饱食 / 清洁的刻度上限（投喂、洗澡都回到 100）
const STAGE_JUVENILE = 60 // 幼崽 → 少年 的成长值（成年 = growthMax，刻在条尾）

function pct(v: number, max: number): string {
  return Math.min(100, Math.max(0, (v / max) * 100)) + '%'
}

const bars = computed(() => {
  const p = pet.value
  if (!p) return []
  const tint = (lv: 0 | 1 | 2) => (lv === 2 ? 'bg-error' : lv === 1 ? 'bg-warning' : 'bg-primary')
  return [
    { key: 'satiety', label: '饱食', value: '', width: pct(p.satiety, STAT_MAX), tint: tint(p.hunger) },
    { key: 'cleanliness', label: '清洁', value: '', width: pct(p.cleanliness, STAT_MAX), tint: tint(p.dirt) },
    {
      key: 'growth',
      label: '成长',
      value: `${p.growth}/${p.growthMax}`,
      width: pct(p.growth, p.growthMax),
      tint: 'bg-primary',
    },
  ]
})
const juvenileTick = computed(() => pct(STAGE_JUVENILE, pet.value?.growthMax ?? STAGE_JUVENILE))

// ---- 照料按钮：前置条件不满足 → 禁用并说明；再看余额 ----
const ACTION_COLOR: Record<PetAction, string> = {
  feed: 'btn-primary',
  bath: 'btn-secondary',
  treat: 'btn-accent',
}

const actions = computed(() => {
  const p = pet.value
  const cur = info.value
  if (!p || !cur) return []
  const defs: { key: PetAction; label: string; price: number; reason: string }[] = [
    { key: 'feed', label: '投喂', price: cur.prices.feed, reason: p.satiety > 60 ? '吃饱啦' : '' },
    { key: 'bath', label: '洗澡', price: cur.prices.bath, reason: p.cleanliness > 60 ? '很干净' : '' },
    { key: 'treat', label: '治疗', price: cur.prices.treat, reason: p.sick ? '' : '很健康' },
  ]
  return defs.map((d) => {
    const reason = d.reason || (cur.balance < d.price ? '积分不够' : '')
    return { ...d, sub: reason || `${d.price} 分`, disabled: reason !== '' }
  })
})
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- 顶部积分行（照抄转盘页） -->
    <p v-if="info" class="relative flex items-baseline justify-center gap-1.5">
      <span class="text-base text-base-content/60">当前积分</span>
      <!-- 浮标挂在包住数字的定位容器里，left-1/2 才正对数字（整行中心会偏到数字左侧） -->
      <span class="relative inline-block">
        <TickNumber :value="info.balance" enter class="text-stat text-base-content" />
        <span v-if="floatText" class="float-chip">{{ floatText }}</span>
      </span>
      <span class="text-sm text-base-content/55">分</span>
    </p>

    <!-- ===== 无宠物：领养 ===== -->
    <template v-if="info && !pet">
      <!-- 头部右侧留一个图鉴入口：送走一只后不必先再领一只才能翻图鉴 / 纪念册。
           按钮绝对定位、用负外边距垂直居中（btn-sm 32px，手机放大到 44px）——不用 -translate-y-1/2：
           daisyUI 的 .btn:active 会改写 translate，按下瞬间会跳位 -->
      <div class="relative text-center">
        <h2 class="text-title">领养一只宠物</h2>
        <p class="text-sm text-base-content/60">选一种小动物，毛色和性格开箱才知道</p>
        <button
          type="button"
          class="btn btn-ghost btn-sm absolute top-1/2 right-0 -mt-4 max-lg:min-h-11 max-lg:-mt-[22px]"
          :disabled="busy"
          @click="openCollection"
        >
          图鉴
        </button>
      </div>
      <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <button
          v-for="sp in SPECIES"
          :key="sp.key"
          type="button"
          class="surface relative flex flex-col items-center gap-1 px-2 pt-7 pb-3 text-center disabled:cursor-not-allowed disabled:opacity-50"
          :disabled="busy || !canAdopt"
          @click="adopt(sp.key)"
        >
          <!-- 角标放右上角：pt-7 让它不压到猫狗的耳尖 -->
          <span
            v-if="sp.key === 'cat' || sp.key === 'dog'"
            class="status-chip absolute top-2 right-2"
          >
            随机品种
          </span>
          <!-- 卡片文字已有物种名，形象不重复报读 -->
          <PetThumb :species="sp.key" :breed="sp.breed" variant="common" :stage="0" :size="96" backdrop />
          <span class="text-base font-semibold">{{ SPECIES_LABEL[sp.key] }}</span>
          <span class="text-sm" :class="canAdopt ? 'text-brand-ink' : 'text-error'">
            {{ canAdopt ? `${info.prices.adopt} 分` : '积分不够' }}
          </span>
          <span class="text-xs text-base-content/55">随机毛色 · 随机性格</span>
        </button>
      </div>
    </template>

    <!-- ===== 有宠物 ===== -->
    <template v-else-if="info && pet">
      <!-- 舞台：暖色渐变纸面 + 草地弧线，形象站草地中央 -->
      <section
        class="surface relative overflow-hidden bg-linear-to-b from-accent/25 to-primary/15"
      >
        <div class="absolute bottom-0 left-[-20%] h-10 w-[140%] rounded-[100%] bg-success/25"></div>
        <p
          class="absolute top-3 left-1/2 -translate-x-1/2 rounded-full bg-base-100 px-3 py-1 text-sm whitespace-nowrap shadow"
        >
          {{ tapText || moodText }}
        </p>
        <div class="flex justify-center pt-10 pb-6">
          <!-- 点击目标包一层原生按钮（不用 daisyUI btn）：清掉 appearance / 边框 / 底色 / 内边距，
               视觉上只剩形象；键盘 Tab 到它按 Enter / 空格也能摸。跳动 / 照料动画都在素材里 -->
          <button
            type="button"
            class="cursor-pointer appearance-none rounded-full border-0 bg-transparent p-0 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary"
            :aria-label="`摸摸${pet.name}`"
            @click="onTap"
          >
            <PetStage
              ref="stage"
              :species="pet.species"
              :breed="pet.breed"
              :variant="pet.variant"
              :stage="pet.stage"
              :hunger="pet.hunger"
              :dirt="pet.dirt"
              :sick="pet.sick"
              :sleep="sleeping"
              :size="220"
              :alt="pet.name"
            />
          </button>
        </div>
      </section>

      <!-- 名字 + 阶段 + 改名；品种 · 毛色（稀有加胶囊）；性格胶囊 -->
      <div class="flex flex-col gap-1.5">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <h2 class="text-title">{{ pet.name }}</h2>
          <span class="status-chip">{{ pet.stageName }}</span>
          <!-- 手机上放大到 44px 触控高度，字保持小号，别抢名字的风头 -->
          <button
            type="button"
            class="btn btn-ghost btn-xs max-lg:btn-md max-lg:min-h-11 max-lg:text-sm"
            :disabled="busy"
            @click="rename"
          >
            改名
          </button>
        </div>
        <div class="flex flex-wrap items-center gap-1.5 text-sm text-base-content/70">
          <span>{{ pet.breedName }} · {{ pet.variantName }}</span>
          <span v-if="pet.rarity >= 1" class="status-chip">{{ RARITY_NAME[pet.rarity] }}</span>
        </div>
        <div>
          <span class="status-chip">{{ pet.personalityName }} · {{ pet.personalityDesc }}</span>
        </div>
      </div>

      <div v-if="pet.sick" class="alert alert-warning py-2 text-sm" role="alert">
        生病了！花 {{ info.prices.treat }} 分带它看医生吧
      </div>

      <!-- 三条进度条（daisyUI progress 已被 exclude，手绘）；成长条带阶段刻度 -->
      <div class="flex flex-col gap-2.5">
        <div v-for="bar in bars" :key="bar.key">
          <div class="mb-1 flex items-baseline justify-between text-sm">
            <span class="text-base-content/70">{{ bar.label }}</span>
            <span v-if="bar.value" class="text-xs text-base-content/55 tabular-nums">{{ bar.value }}</span>
          </div>
          <div class="relative">
            <div class="h-2 rounded-full bg-base-200">
              <div class="h-2 rounded-full" :class="bar.tint" :style="{ width: bar.width }"></div>
            </div>
            <template v-if="bar.key === 'growth'">
              <i
                class="absolute top-1/2 h-3.5 w-px -translate-y-1/2 bg-base-content/30"
                :style="{ left: juvenileTick }"
              ></i>
              <i class="absolute top-1/2 right-0 h-3.5 w-px -translate-y-1/2 bg-base-content/30"></i>
            </template>
          </div>
        </div>
      </div>

      <!-- 动作区：投喂 / 洗澡 / 治疗 -->
      <div class="grid grid-cols-3 gap-2 sm:gap-3">
        <button
          v-for="a in actions"
          :key="a.key"
          type="button"
          class="btn h-auto min-h-16 flex-col items-center justify-center gap-0.5 py-3 text-base leading-snug max-lg:btn-lg"
          :class="ACTION_COLOR[a.key]"
          :disabled="a.disabled || busy"
          @click="act(a.key)"
        >
          <span>{{ a.label }}</span>
          <small class="text-xs opacity-80">{{ a.sub }}</small>
        </button>
      </div>

      <div class="flex justify-center gap-2">
        <button type="button" class="btn btn-ghost max-lg:btn-lg" :disabled="busy" @click="openCollection">
          图鉴
        </button>
        <button type="button" class="btn btn-ghost max-lg:btn-lg" :disabled="busy" @click="release">
          送去宠物乐园
        </button>
      </div>
    </template>

    <!-- 开箱揭晓：领养 POST 成功后挂载，怎么关都在 finishAdopt 落地 -->
    <PetRevealDialog v-if="reveal" :pet="reveal.pet" @close="finishAdopt" />

    <!-- 图鉴 + 纪念册 -->
    <PetCollectionDialog
      v-if="showCollection && collection"
      :collection="collection"
      @close="showCollection = false"
    />
  </div>
</template>
