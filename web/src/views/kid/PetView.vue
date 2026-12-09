<script setup lang="ts">
// 孩子端宠物页（支持同时领养多只宠物）：
// - 无宠物或点击「+ 领养」进入领养模式 → 四张物种卡领养。
// - 有宠物 → 顶部多宠切换栏（每只带缩略图与状态点 + 「+ 领养」）+ 当前宠物舞台 + 名字/性格 + 三条进度条 + 投喂 / 洗澡 / 治疗 + 图鉴。
// - 阈值不在前端推导：hunger / dirt / mood / sick 由服务端给出，进度条只按 hunger / dirt 分级换色；
//   动作前置条件（饱食 ≤ 60 才能投喂等）与服务端 actDefs 一致，只用来提前禁用按钮。
// - 台词函数 moodLine / tapLine 每次调用都重新随机：只在状态变化 / 点击时调一次并记进 ref，不直接绑模板。
// - 领养：POST 成功 → 开箱揭晓弹窗（PetRevealDialog）→ 弹窗关闭时才 applyAdopted 落地并自动切到新宠物。
// - 舞台是 Rive 实时动画（PetStage）：同物种切换仅更新外观不重播开屏封面，切宠前调 resetAct() 解除心境锁定。
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { api, errMsg } from '../../api'
import TickNumber from '../../components/TickNumber.vue'
import PetCollectionDialog from '../../components/pet/PetCollectionDialog.vue'
import PetRevealDialog from '../../components/pet/PetRevealDialog.vue'
import PetStage from '../../components/pet/PetStage.vue'
import PetThumb from '../../components/pet/PetThumb.vue'
import { RARITY_NAME, SPECIES_LABEL, moodLine, tapLine } from '../../components/pet/catalog'
import { useDialogs } from '../../composables/useDialogs'
import { settleAchievements } from '../../composables/useSettleAchievements'
import { useToast } from '../../composables/useToast'
import type {
  PetActionResp,
  PetCollection,
  PetInfo,
  PetRenameResp,
  PetSpeciesKey,
  PetView,
} from '../../types'

type PetAction = 'feed' | 'bath' | 'treat'

const dialogs = useDialogs()
const toast = useToast()

// info 为 null = 还没拿到 /api/pet：整页不渲染，避免先闪一下 0 分
const info = ref<PetInfo | null>(null)
const pets = computed(() => info.value?.pets ?? [])
const activeUuid = ref('')
const adopting = ref(false) // 有宠物时点「+ 领养」切入内联领养面板（避免弹窗套取名弹窗）
const pet = computed<PetView | null>(() => {
  const list = pets.value
  if (list.length === 0) return null
  return list.find((p) => p.uuid === activeUuid.value) ?? list[0]
})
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
  return parsed ?? parseWindow(SLEEP_WINDOW)!
}

function isSleeping(now: Date = new Date()): boolean {
  const [start, end] = sleepWindow()
  const t = now.getHours() * 60 + now.getMinutes()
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

// ---- 舞台实例：投喂 / 洗澡 / 治疗成功后先 fireAct()，切换宠物时 resetAct()，键盘激活补 fireReact() ----
const stage = ref<InstanceType<typeof PetStage> | null>(null)

// ---- 气泡台词：点击回应优先，否则显示状态台词 ----
const tapText = ref('')
let tapTimer: ReturnType<typeof setTimeout> | undefined
const moodText = ref('')

// 状态台词只在切换宠物或 mood / hunger / dirt / sick / personality / species 变化时重抽一次
const moodKey = computed(() => {
  const p = pet.value
  return p ? `${p.uuid}|${p.species}|${p.personality}|${p.mood}|${p.hunger}|${p.dirt}|${p.sick}` : ''
})
watch(
  moodKey,
  () => {
    moodText.value = pet.value ? moodLine(pet.value) : ''
    tapText.value = '' // 切宠物或状态变了，点击回应让位给状态台词
  },
  { immediate: true },
)

// 首次进页若未指定 activeUuid：优先选中最需要照顾的那只（病 > 饿 > 脏 > 第一只）
function pickDefaultUuid(list: PetView[]): string {
  if (list.length === 0) return ''
  const urgent =
    list.find((p) => p.sick) ??
    list.find((p) => p.hunger >= 1) ??
    list.find((p) => p.dirt >= 1) ??
    list[0]
  return urgent.uuid
}

// ---- 数据 ----
async function load() {
  const res = await api<PetInfo>('GET', '/api/pet')
  info.value = res
  if (res.pets.length === 0) {
    activeUuid.value = ''
    adopting.value = false
  } else if (!res.pets.some((p) => p.uuid === activeUuid.value)) {
    activeUuid.value = pickDefaultUuid(res.pets)
  }
}

// 照料 / 领养后结算一次成就；有新达成（余额变了）就刷新
function settleAfterAction() {
  settleAchievements().then((r) => {
    if (r && r.newlyAchieved.length > 0) load().catch(() => undefined)
  })
}

function selectPet(uuid: string) {
  if (uuid === activeUuid.value && !adopting.value) return
  activeUuid.value = uuid
  adopting.value = false
  tapText.value = ''
  stage.value?.resetAct()
}

function petDotClass(p: PetView): string {
  if (p.sick) return 'bg-error'
  if (p.hunger >= 1 || p.dirt >= 1) return 'bg-warning'
  return ''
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

// 弹窗关闭（按钮 / Esc / 遮罩都走这里）：落地领养结果并切到新宠物
function finishAdopt() {
  if (!reveal.value) return
  applyAdopted(reveal.value)
  reveal.value = null
  settleAfterAction()
}

function applyAdopted(resp: PetActionResp) {
  if (!info.value) return
  info.value.pets = [...info.value.pets, resp.pet]
  info.value.balance = resp.balance
  activeUuid.value = resp.pet.uuid
  adopting.value = false
  collection.value = null // 图鉴多了一只新宠物：下次打开重拉
  showFloat(Math.abs(resp.entry.delta))
}

function replacePet(updated: PetView) {
  if (!info.value) return
  info.value.pets = info.value.pets.map((p) => (p.uuid === updated.uuid ? updated : p))
}

async function act(action: PetAction) {
  const cur = pet.value
  if (busy.value || !cur) return
  busy.value = true
  const prevStage = cur.stage
  try {
    const resp = await api<PetActionResp>('POST', `/api/pet/${cur.uuid}/${action}`)
    if (!info.value) return
    // 素材按触发瞬间的心境选动画（饿→吃 / 脏→洗 / 病→治疗）：先把 act 发出去，再落地新状态；
    // PetStage 会把心境保持到动画播完。错误路径不触发。
    stage.value?.fireAct()
    replacePet(resp.pet)
    info.value.balance = resp.balance
    showFloat(Math.abs(resp.entry.delta))
    // 成长里程碑：这次照料让阶段提升
    if (resp.pet.stage > prevStage) {
      collection.value = null // 图鉴的最高阶段可能更新
      toast.show(`🎉 ${resp.pet.name} 长成${resp.pet.stageName}啦！`)
    }
    settleAfterAction()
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
    const resp = await api<PetRenameResp>('PATCH', `/api/pet/${cur.uuid}`, { name })
    replacePet(resp.pet)
  } catch (e) {
    toast.show(errMsg(e))
    load().catch(() => undefined)
  } finally {
    busy.value = false
  }
}

// ---- 图鉴：首次打开才拉 /api/pet/collection，领养或升阶段后置空重拉 ----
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
function onTap(e: MouseEvent) {
  const cur = pet.value
  if (!cur) return
  stage.value?.handleTapWhileCovered()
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
const STAT_MAX = 100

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

    <!-- ===== 领养视图（无宠物，或点击「+ 领养」进入） ===== -->
    <template v-if="info && (pets.length === 0 || adopting)">
      <div class="relative text-center">
        <button
          v-if="pets.length > 0"
          type="button"
          class="btn btn-ghost btn-sm absolute top-1/2 left-0 -mt-4 max-lg:min-h-11 max-lg:-mt-[22px]"
          :disabled="busy"
          @click="adopting = false"
        >
          ← 返回
        </button>
        <h2 class="text-title">{{ pets.length > 0 ? '领养新宠物' : '领养一只宠物' }}</h2>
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
          <PetThumb :species="sp.key" :breed="sp.breed" variant="common" :stage="0" :size="96" backdrop />
          <span class="text-base font-semibold">{{ SPECIES_LABEL[sp.key] }}</span>
          <span class="text-sm" :class="canAdopt ? 'text-brand-ink' : 'text-error'">
            {{ canAdopt ? `${info.prices.adopt} 分` : '积分不够' }}
          </span>
          <span class="text-xs text-base-content/55">随机毛色 · 随机性格</span>
        </button>
      </div>
      <p class="text-center text-xs text-base-content/55">图鉴没集齐时，每次都会开出还没有的品种和毛色</p>
    </template>

    <!-- ===== 有宠物 ===== -->
    <template v-else-if="info && pet">
      <!-- 多宠切换栏：每只宠物一枚胶囊 + 「+ 领养」按钮（px-0.5 py-1 避免 ring-1 在横滚容器边缘被裁切） -->
      <nav
        class="flex items-center gap-2 overflow-x-auto px-0.5 py-1"
        aria-label="我的宠物"
      >
        <button
          v-for="p in pets"
          :key="p.uuid"
          type="button"
          class="relative flex min-h-11 shrink-0 cursor-pointer items-center gap-1.5 rounded-full border py-1 pr-3 pl-1.5 transition-colors"
          :class="
            p.uuid === pet.uuid
              ? 'border-primary bg-primary/10 text-base-content ring-1 ring-primary'
              : 'border-base-300 bg-base-100 text-base-content/80 hover:bg-base-200/70'
          "
          :aria-pressed="p.uuid === pet.uuid"
          @click="selectPet(p.uuid)"
        >
          <PetThumb
            :species="p.species"
            :breed="p.breed"
            :variant="p.variant"
            :stage="p.stage"
            :size="32"
            shape="circle"
            backdrop
          />
          <span class="max-w-20 truncate text-sm font-medium">{{ p.name }}</span>
          <span
            v-if="petDotClass(p)"
            class="size-2 shrink-0 rounded-full"
            :class="petDotClass(p)"
            :aria-label="p.sick ? '生病了' : '需要照顾'"
          ></span>
        </button>
        <button
          type="button"
          class="btn btn-outline btn-primary btn-sm min-h-11 shrink-0 rounded-full px-3.5"
          :disabled="busy"
          @click="adopting = true"
        >
          + 领养
        </button>
        <button type="button" class="btn btn-outline btn-sm min-h-11 shrink-0 rounded-full px-3.5"
          :disabled="busy"
          @click="openCollection">
          图鉴
        </button>
      </nav>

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
          <button
            type="button"
            class="cursor-pointer appearance-none overflow-hidden rounded-2xl border-0 bg-transparent p-0 shadow-sm ring-1 ring-base-content/10 focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-primary"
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

      <!-- 三条进度条（daisyUI progress 已被 exclude，手绘）；成长条只留两端刻度 -->
      <div class="flex flex-col gap-2.5">
        <div v-for="bar in bars" :key="bar.key">
          <div class="mb-1 flex items-baseline justify-between text-sm">
            <span class="text-base-content/70">{{ bar.label }}</span>
            <!-- <span v-if="bar.value" class="text-xs text-base-content/55 tabular-nums">{{ bar.value }}</span> -->
          </div>
          <div class="relative">
            <div class="h-2 rounded-full bg-base-200">
              <div class="h-2 rounded-full" :class="bar.tint" :style="{ width: bar.width }"></div>
            </div>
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
    </template>

    <!-- 开箱揭晓：领养 POST 成功后挂载，怎么关都在 finishAdopt 落地；sleep 传进去，夜间揭晓直接进睡姿 -->
    <PetRevealDialog v-if="reveal" :pet="reveal.pet" :sleep="sleeping" @close="finishAdopt" />

    <!-- 图鉴 -->
    <PetCollectionDialog
      v-if="showCollection && collection"
      :collection="collection"
      @close="showCollection = false"
    />
  </div>
</template>
