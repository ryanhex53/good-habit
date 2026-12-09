<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { api } from '../../api'
import { settleAchievements } from '../../composables/useSettleAchievements'
import BalanceCard from '../../components/BalanceCard.vue'
import GuideList from '../../components/GuideList.vue'
import PendingBanner from '../../components/PendingBanner.vue'
import PetHomeCard from '../../components/PetHomeCard.vue'
import type { GuideItem, PendingDraw, PetInfo, PetPrices, PetView, WheelInfo } from '../../types'

const balance = ref(0)
const pending = ref<PendingDraw | null>(null)
const items = ref<GuideItem[]>([])
const loaded = ref(false)

// 宠物卡：loaded 为假时卡片只画骨架；prices 的 0 只是加载前占位，不会显示出来
const pets = ref<PetView[]>([])
const petPrices = ref<PetPrices>({ adopt: 0, feed: 0, bath: 0, treat: 0 })
const petLoaded = ref(false)

async function load() {
  const wheel = await api<WheelInfo>('GET', '/api/wheel')
  balance.value = wheel.balance
  pending.value = wheel.pending
  loaded.value = true
  const guide = await api<{ items: GuideItem[] }>('GET', '/api/guide')
  items.value = guide.items
  const info = await api<PetInfo>('GET', '/api/pet')
  pets.value = info.pets
  petPrices.value = info.prices
  petLoaded.value = true
}

// 先结算、后加载：奖励到账后余额才是新的；结算失败不阻塞页面
function enter() {
  settleAchievements().then(load)
}
function onVisible() {
  if (document.visibilityState === 'visible') enter()
}
onMounted(() => {
  enter()
  document.addEventListener('visibilitychange', onVisible)
})
onUnmounted(() => document.removeEventListener('visibilitychange', onVisible))
</script>

<template>
  <div class="flex flex-col gap-6">
    <PendingBanner v-if="pending" :pending="pending" />
    <BalanceCard :balance="balance" :loaded="loaded" />
    <PetHomeCard :pets="pets" :prices="petPrices" :loaded="petLoaded" />
    <GuideList :items="items" />
  </div>
</template>
