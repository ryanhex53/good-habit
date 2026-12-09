<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { api } from '../../api'
import AchievementToggle from '../../components/AchievementToggle.vue'
import BillRow from '../../components/BillRow.vue'
import EmptyState from '../../components/ui/EmptyState.vue'
import ListStatus from '../../components/ui/ListStatus.vue'
import PageHeader from '../../components/ui/PageHeader.vue'
import type { ChildView, LedgerPage, LedgerRow } from '../../types'

const children = ref<ChildView[]>([])
const childId = ref(0) // 0 = 全家
const onlyAchievements = ref(false) // true = 只看 🏆 成就入账行
const rows = ref<LedgerRow[]>([])
const nextBefore = ref<number | null>(null)
const done = ref(false)
const loading = ref(false)

// 会话号：换筛选时自增；在途的旧请求回来时若会话号已变，结果整体丢弃
let session = 0

function reload() {
  session++
  rows.value = []
  nextBefore.value = null
  done.value = false
  loading.value = false
  loadMore()
}

async function loadMore() {
  if (loading.value || done.value) return
  const s = session
  loading.value = true
  try {
    const params = new URLSearchParams()
    if (childId.value !== 0) params.set('childId', String(childId.value))
    if (onlyAchievements.value) params.set('kind', 'achievement')
    if (nextBefore.value !== null) params.set('before', String(nextBefore.value))
    const qs = params.toString()
    const page = await api<LedgerPage>('GET', qs ? `/api/ledger?${qs}` : '/api/ledger')
    if (s !== session) return
    rows.value.push(...page.rows)
    nextBefore.value = page.nextBefore
    if (page.nextBefore === null) done.value = true
  } finally {
    if (s === session) loading.value = false
  }
}

function switchChild() {
  reload()
}

function onScroll() {
  const bottom = document.documentElement.scrollHeight - window.innerHeight - 200
  if (window.scrollY >= bottom) loadMore()
}

onMounted(() => {
  loadMore()
  api<{ children: ChildView[] }>('GET', '/api/children').then((r) => {
    children.value = r.children.filter((c) => c.active)
  })
  window.addEventListener('scroll', onScroll, { passive: true })
})
onUnmounted(() => window.removeEventListener('scroll', onScroll))
</script>

<template>
  <div>
    <PageHeader title="家庭账单" />

    <div class="mb-4 flex flex-wrap items-center gap-2">
      <select
        v-model.number="childId"
        class="select w-full max-w-[240px] text-base max-lg:select-lg"
        @change="switchChild"
      >
        <option :value="0">全部孩子</option>
        <option v-for="c in children" :key="c.id" :value="c.id">{{ c.displayName }}</option>
      </select>
      <AchievementToggle v-model="onlyAchievements" @update:model-value="reload" />
    </div>

    <EmptyState
      v-if="rows.length === 0 && !loading"
      :text="onlyAchievements ? '还没有达成任何成就' : '还没有账单记录'"
    />
    <div class="flex flex-col gap-2 stagger">
      <BillRow v-for="r in rows" :key="r.id" :row="r" :show-child="childId === 0" />
    </div>
    <ListStatus :loading="loading" :done="done && rows.length > 0" />
  </div>
</template>
