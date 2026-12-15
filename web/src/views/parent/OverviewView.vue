<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, errMsg } from '../../api'
import { useEnterKid } from '../../composables/useEnterKid'
import { useToast } from '../../composables/useToast'
import { useSession } from '../../session'
import BaseIcon from '../../components/ui/BaseIcon.vue'
import EmptyState from '../../components/ui/EmptyState.vue'
import PageHeader from '../../components/ui/PageHeader.vue'
import PetThumb from '../../components/pet/PetThumb.vue'
import type { BootstrapResp, FamilyInfo, OverviewInfo } from '../../types'

const { refresh: refreshSession } = useSession()
const { enterKid } = useEnterKid()
const toast = useToast()

const info = ref<OverviewInfo | null>(null)
const family = ref<FamilyInfo | null>(null)
const guideDismissed = ref(false)

// 新手引导内联表单
const quickChildName = ref('')
const quickPin = ref('')
const busyChild = ref(false)
const busyBootstrap = ref(false)
const busyPin = ref(false)

const unfulfilledTotal = computed(() => (info.value?.children ?? []).reduce((n, c) => n + c.unfulfilled, 0))
const pendingCount = computed(() => (info.value?.children ?? []).filter((c) => c.hasPending).length)
const hasSeededRules = computed(
  () =>
    !!family.value &&
    (family.value.hasItems || family.value.hasPrizes || family.value.hasAchievements),
)
const showOnboarding = computed(
  () =>
    !guideDismissed.value &&
    !!family.value &&
    (!family.value.hasChildren || !hasSeededRules.value),
)

async function loadAll() {
  const [ov, fam] = await Promise.all([
    api<OverviewInfo>('GET', '/api/overview'),
    api<FamilyInfo>('GET', '/api/family'),
  ])
  info.value = ov
  family.value = fam
}

async function addFirstChild() {
  const name = quickChildName.value.trim()
  if (!name || busyChild.value) return
  busyChild.value = true
  try {
    await api('POST', '/api/children', { displayName: name })
    quickChildName.value = ''
    toast.show(`已添加 ${name}`, 2000)
    await loadAll()
  } catch (e) {
    toast.show(errMsg(e), 2500)
  } finally {
    busyChild.value = false
  }
}

async function runBootstrap() {
  if (busyBootstrap.value) return
  busyBootstrap.value = true
  try {
    const res = await api<BootstrapResp>('POST', '/api/bootstrap', {})
    toast.show(
      `已导入 ${res.importedItems} 个积分项、${res.importedPrizes} 个奖品和 ${res.importedAchievements} 个成就`,
      3000,
    )
    await loadAll()
  } catch (e) {
    toast.show(errMsg(e), 2500)
  } finally {
    busyBootstrap.value = false
  }
}

async function saveQuickPin() {
  const pin = quickPin.value.trim()
  if (!/^[0-9]{4,6}$/.test(pin)) {
    toast.show('请输入 4–6 位纯数字 PIN 码', 2200)
    return
  }
  if (busyPin.value) return
  busyPin.value = true
  try {
    await api('PUT', '/api/family/pin', { pin })
    quickPin.value = ''
    await Promise.all([loadAll(), refreshSession()])
    toast.show('家长 PIN 已设置', 2000)
  } catch (e) {
    toast.show(errMsg(e), 2500)
  } finally {
    busyPin.value = false
  }
}

onMounted(loadAll)
</script>

<template>
  <div>
    <PageHeader title="总览" />

    <!-- 新家庭 3 步快速开始引导 -->
    <section v-if="showOnboarding && family" class="surface mt-5 p-5" aria-label="快速开始">
      <div class="flex items-start justify-between gap-3">
        <div>
          <h3 class="text-base font-semibold">3 步快速开始</h3>
          <p class="mt-0.5 text-sm text-base-content/60">30 秒配好家庭积分规则，马上开始使用</p>
        </div>
        <button
          type="button"
          class="btn btn-ghost btn-xs text-base-content/50"
          @click="guideDismissed = true"
        >
          暂时收起
        </button>
      </div>

      <div class="mt-4 flex flex-col gap-3">
        <!-- 第 1 步：添加第一个孩子 -->
        <div class="rounded-xl bg-base-200/60 p-3.5">
          <div class="flex items-center gap-2 text-sm font-medium">
            <span
              class="inline-flex size-5 items-center justify-center rounded-full text-xs"
              :class="family.hasChildren ? 'bg-success text-success-content' : 'bg-primary text-primary-content'"
            >
              <BaseIcon v-if="family.hasChildren" name="check" class="size-3.5" />
              <template v-else>1</template>
            </span>
            <span>添加第一个孩子</span>
            <span v-if="family.hasChildren" class="text-xs text-success">已完成</span>
          </div>
          <form v-if="!family.hasChildren" class="mt-2.5 flex gap-2" @submit.prevent="addFirstChild">
            <input
              v-model="quickChildName"
              class="input input-sm flex-1 text-base"
              placeholder="输入孩子昵称（如：小明）"
              maxlength="32"
            />
            <button
              type="submit"
              class="btn btn-primary btn-sm"
              :disabled="busyChild || !quickChildName.trim()"
            >
              添加
            </button>
          </form>
        </div>

        <!-- 第 2 步：一键导入默认积分项/奖品/成就 -->
        <div class="rounded-xl bg-base-200/60 p-3.5">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2 text-sm font-medium">
              <span
                class="inline-flex size-5 items-center justify-center rounded-full text-xs"
                :class="hasSeededRules ? 'bg-success text-success-content' : 'bg-primary text-primary-content'"
              >
                <BaseIcon v-if="hasSeededRules" name="check" class="size-3.5" />
                <template v-else>2</template>
              </span>
              <span>导入示例积分项、转盘奖品与默认成就</span>
              <span v-if="hasSeededRules" class="text-xs text-success">已完成</span>
            </div>
            <button
              v-if="!hasSeededRules"
              type="button"
              class="btn btn-primary btn-sm"
              :disabled="busyBootstrap"
              @click="runBootstrap"
            >
              一键导入示例配置
            </button>
          </div>
          <p v-if="!hasSeededRules" class="mt-1 pl-7 text-xs text-base-content/55">
            内含 11 项日常好习惯、3 个转盘奖品与 8 个成长成就，导入后可随时修改。
          </p>
        </div>

        <!-- 第 3 步：设置 4 位家长 PIN（可选） -->
        <div class="rounded-xl bg-base-200/60 p-3.5">
          <div class="flex items-center gap-2 text-sm font-medium">
            <span
              class="inline-flex size-5 items-center justify-center rounded-full text-xs"
              :class="family.hasParentPin ? 'bg-success text-success-content' : 'bg-base-300 text-base-content'"
            >
              <BaseIcon v-if="family.hasParentPin" name="check" class="size-3.5" />
              <template v-else>3</template>
            </span>
            <span>设置 4 位家长 PIN（可选，共用手机时防误切）</span>
            <span v-if="family.hasParentPin" class="text-xs text-success">已开启</span>
          </div>
          <form v-if="!family.hasParentPin" class="mt-2.5 flex gap-2" @submit.prevent="saveQuickPin">
            <input
              v-model="quickPin"
              type="password"
              inputmode="numeric"
              maxlength="6"
              class="input input-sm w-44 text-base tracking-widest tabular-nums"
              placeholder="输入 4–6 位数字"
            />
            <button type="submit" class="btn btn-soft btn-sm" :disabled="busyPin || quickPin.trim().length < 4">
              开启 PIN
            </button>
          </form>
        </div>
      </div>
    </section>

    <template v-if="info">
      <!-- 概况：三个统计共用一张纸面；有待办的两格用状态点标出 -->
      <section class="surface mt-5 grid grid-cols-3 divide-x divide-base-300/80" aria-label="概况">
        <div class="px-4 py-4 sm:px-5">
          <p class="text-xs text-base-content/60 sm:text-sm">今日得分</p>
          <p class="mt-1 flex items-baseline gap-1">
            <span class="text-stat font-semibold max-sm:text-2xl">{{ info.todayEarns }}</span>
            <span class="text-xs text-base-content/55 sm:text-sm">笔</span>
          </p>
        </div>
        <RouterLink to="/parent/draws" class="px-4 py-4 transition-colors hover:bg-base-200/60 sm:px-5">
          <p class="flex items-center gap-1.5 text-xs text-base-content/60 sm:text-sm">
            <span class="size-1.5 shrink-0 rounded-full" :class="unfulfilledTotal > 0 ? 'bg-warning' : 'bg-base-300'"></span>
            待发放奖品
          </p>
          <p class="mt-1 flex items-baseline gap-1">
            <span class="text-stat font-semibold max-sm:text-2xl">{{ unfulfilledTotal }}</span>
            <span class="text-xs text-base-content/55 sm:text-sm">个</span>
            <span class="ml-auto text-base-content/40" aria-hidden="true">›</span>
          </p>
        </RouterLink>
        <div class="px-4 py-4 sm:px-5">
          <p class="flex items-center gap-1.5 text-xs text-base-content/60 sm:text-sm">
            <span class="size-1.5 shrink-0 rounded-full" :class="pendingCount > 0 ? 'bg-accent' : 'bg-base-300'"></span>
            待选奖品
          </p>
          <p class="mt-1 flex items-baseline gap-1">
            <span class="text-stat font-semibold max-sm:text-2xl">{{ pendingCount }}</span>
            <span class="text-xs text-base-content/55 sm:text-sm">局</span>
          </p>
        </div>
      </section>

      <!-- 孩子：每人一张卡，余额是卡片的主角 -->
      <section class="mt-8">
        <h3 class="mb-3 text-base font-semibold">孩子</h3>
        <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          <article v-for="c in info.children" :key="c.id" class="surface min-w-0 p-5">
            <div class="flex items-center justify-between gap-3">
              <h4 class="truncate text-base font-semibold">{{ c.displayName }}</h4>
              <span v-if="c.unfulfilled > 0 || c.hasPending" class="flex flex-wrap gap-1.5">
                <span v-if="c.unfulfilled > 0" class="status-chip">
                  <span class="size-1.5 rounded-full bg-warning"></span>{{ c.unfulfilled }} 个待发放
                </span>
                <span v-if="c.hasPending" class="status-chip">
                  <span class="size-1.5 rounded-full bg-accent"></span>待选奖品
                </span>
              </span>
            </div>
            <p class="mt-4 flex items-baseline gap-1.5">
              <span class="text-display">{{ c.balance }}</span>
              <span class="text-sm text-base-content/55">分</span>
            </p>
            <!-- 宠物区：有 → 逐只展示形象 + 名字 · 阶段（生病加红点）；没有 → 还没领养宠物 -->
            <div v-if="c.pets.length > 0" class="mt-2 flex flex-wrap items-center gap-2 text-sm text-base-content/70">
              <span
                v-for="p in c.pets"
                :key="p.uuid"
                class="inline-flex max-w-full items-center gap-1.5 rounded-full bg-base-200/70 py-0.5 pr-2.5 pl-1"
              >
                <PetThumb
                  :species="p.species"
                  :breed="p.breed"
                  :variant="p.variant"
                  :stage="p.stage"
                  :size="28"
                  shape="circle"
                  backdrop
                />
                <span class="min-w-0 truncate">{{ p.name }} · {{ p.stageName }}</span>
                <span v-if="p.sick" class="status-chip">
                  <span class="size-1.5 rounded-full bg-error"></span>生病了
                </span>
              </span>
            </div>
            <p v-else class="mt-2 text-sm text-base-content/70">还没领养宠物</p>
            <div class="mt-4 flex flex-wrap gap-2">
              <RouterLink
                :to="`/parent/earn?child=${c.id}`"
                class="btn btn-soft btn-primary rounded-full text-brand-ink hover:text-brand-ink max-lg:btn-lg"
              >
                登记得分
              </RouterLink>
              <button
                type="button"
                class="btn btn-ghost rounded-full max-lg:btn-lg"
                @click="enterKid(c.id)"
              >
                进入孩子端
              </button>
            </div>
          </article>
        </div>
      </section>

      <EmptyState
        v-if="info.children.length === 0 && !showOnboarding"
        text="还没有孩子账号，先去「孩子」页添加一个"
      />
    </template>
  </div>
</template>
