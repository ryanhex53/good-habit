<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { api } from '../../api'
import { settleAchievements } from '../../composables/useSettleAchievements'
import AchievementToggle from '../../components/AchievementToggle.vue'
import BillRow from '../../components/BillRow.vue'
import EmptyState from '../../components/ui/EmptyState.vue'
import ListStatus from '../../components/ui/ListStatus.vue'
import PageHeader from '../../components/ui/PageHeader.vue'
import type { LedgerPage, LedgerRow } from '../../types'

const rows = ref<LedgerRow[]>([])
const nextBefore = ref<number | null>(null)
const loading = ref(false)
const done = ref(false)
const onlyAchievements = ref(false)
// 会话号：换筛选时自增；在途的旧请求回来时若会话号已变，结果整体丢弃（Review Focus 4）
let session = 0

async function loadMore() {
  if (loading.value || done.value) return
  const s = session
  loading.value = true
  try {
    const params = new URLSearchParams()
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

// 换筛选：清空已加载行与游标后重载
function reload() {
  session++
  rows.value = []
  nextBefore.value = null
  done.value = false
  loading.value = false
  loadMore()
}

function onScroll() {
  const bottom = document.documentElement.scrollHeight - window.innerHeight - 200
  if (window.scrollY >= bottom) loadMore()
}

// 回到前台：有新达成（多了 🏆 行）才整页重载，否则不打断已翻到的位置
function onVisible() {
  if (document.visibilityState !== 'visible') return
  settleAchievements().then((r) => {
    if (r && r.newlyAchieved.length > 0) reload()
  })
}

onMounted(() => {
  settleAchievements().then(loadMore)
  window.addEventListener('scroll', onScroll, { passive: true })
  document.addEventListener('visibilitychange', onVisible)
})
onUnmounted(() => {
  window.removeEventListener('scroll', onScroll)
  document.removeEventListener('visibilitychange', onVisible)
})
</script>

<template>
  <div>
    <PageHeader title="我的账单" />
    <div class="mb-4"><AchievementToggle v-model="onlyAchievements" @update:model-value="reload" /></div>
    <EmptyState
      v-if="rows.length === 0 && !loading"
      :text="onlyAchievements ? '还没有达成任何成就' : '还没有记录，快去完成第一个积分项吧！'"
    />
    <div class="flex flex-col gap-2 stagger">
      <BillRow v-for="r in rows" :key="r.id" :row="r" />
    </div>
    <ListStatus :loading="loading" :done="done && rows.length > 0" />
  </div>
</template>
