<script setup lang="ts">
// 首页宠物卡：整卡是一枚去 /kid/pet 的链接，放在记分板与得分指南之间。
// - 有宠物：形象 + 「名字 · 阶段」+ 命中的状态胶囊（病 / 饿 / 脏；一个都没命中 → 很开心）。
//   hunger / dirt / sick 直接用服务端分级，前端不自行推导阈值。
// - 无宠物：四个物种的小形象当预告（与宠物页领养卡同一套代表形象）+ 领养价。
// - loaded 为假时文字只占位不显示：避免先闪一下「领养一只宠物吧」再跳成有宠物。
import { computed } from 'vue'
import type { PetPrices, PetSpeciesKey, PetView } from '../types'
import PetSprite from './pet/PetSprite.vue'

const props = defineProps<{ pet: PetView | null; prices: PetPrices; loaded: boolean }>()

// 预告的四只：幼崽、普通毛色——鸡 / 鸭 yellow，猫 orange，狗 shiba
const TEASERS: { species: PetSpeciesKey; breed: string }[] = [
  { species: 'chicken', breed: 'yellow' },
  { species: 'duck', breed: 'yellow' },
  { species: 'cat', breed: 'orange' },
  { species: 'dog', breed: 'shiba' },
]

// 状态胶囊：只列命中的；一个都没命中时给一枚「很开心」
const chips = computed(() => {
  const p = props.pet
  if (!p) return []
  const out: { text: string; dot: string }[] = []
  if (p.sick) out.push({ text: '生病了', dot: 'bg-error' })
  if (p.hunger >= 1) out.push({ text: '饿了', dot: 'bg-warning' })
  if (p.dirt >= 1) out.push({ text: '脏了', dot: 'bg-warning' })
  if (out.length === 0) out.push({ text: '很开心', dot: 'bg-success' })
  return out
})
</script>

<template>
  <!-- 未加载时链接名叫「宠物」；加载后名字来自卡片文字 -->
  <RouterLink
    to="/kid/pet"
    class="surface flex items-center gap-4 px-5 py-4 max-lg:min-h-16"
    :aria-label="loaded ? undefined : '宠物'"
  >
    <!-- 有宠物：形象 + 名字 · 阶段 + 状态胶囊 -->
    <template v-if="pet">
      <PetSprite
        class="shrink-0"
        :species="pet.species"
        :breed="pet.breed"
        :variant="pet.variant"
        :stage="pet.stage"
        :hunger="pet.hunger"
        :dirt="pet.dirt"
        :sick="pet.sick"
        :size="56"
        alt=""
        backdrop
      />
      <div class="min-w-0 flex-1">
        <p class="truncate font-medium">{{ pet.name }} · {{ pet.stageName }}</p>
        <div class="mt-1 flex flex-wrap gap-1.5">
          <span v-for="c in chips" :key="c.text" class="status-chip">
            <span class="size-1.5 rounded-full" :class="c.dot"></span>{{ c.text }}
          </span>
        </div>
      </div>
    </template>

    <!-- 无宠物：四只小形象当预告 + 领养价 -->
    <template v-else>
      <!-- 2×2 排：比一行四只省宽度，360 宽下领养价那行也不折行 -->
      <div class="grid shrink-0 grid-cols-2 gap-1" aria-hidden="true">
        <PetSprite
          v-for="t in TEASERS"
          :key="t.species"
          :species="t.species"
          :breed="t.breed"
          variant="common"
          :stage="0"
          :size="36"
          alt=""
          backdrop
        />
      </div>
      <div class="min-w-0 flex-1" :class="loaded ? '' : 'invisible'">
        <p class="truncate font-medium">领养一只宠物吧</p>
        <p class="text-sm text-base-content/60">{{ prices.adopt }} 分 · 随机毛色和性格</p>
      </div>
    </template>

    <span class="shrink-0 text-base-content/40" aria-hidden="true">›</span>
  </RouterLink>
</template>
