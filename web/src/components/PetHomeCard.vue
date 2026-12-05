<script setup lang="ts">
// 首页宠物卡：整卡是一枚去 /kid/pet 的链接，放在记分板与得分指南之间。
// - 0 只宠物：四个物种的小形象当预告 + 领养价。
// - 1 只宠物：形象 + 「名字 · 阶段」+ 状态胶囊（病 / 饿 / 脏；否则很开心）。
// - 多只宠物：最多 4 只缩略图（超出显示 +N）+ 「我的宠物 · 共 N 只」+ 汇总状态胶囊。
// - hunger / dirt / sick 直接用服务端分级，前端不自行推导阈值。
// - loaded 为假时文字只占位不显示：避免先闪一下「领养一只宠物吧」再跳成有宠物。
import { computed } from 'vue'
import type { PetPrices, PetSpeciesKey, PetView } from '../types'
import PetThumb from './pet/PetThumb.vue'

const props = defineProps<{ pets: PetView[]; prices: PetPrices; loaded: boolean }>()

// 预告的四只：幼崽、普通毛色——鸡 / 鸭 yellow，猫 orange，狗 shiba
const TEASERS: { species: PetSpeciesKey; breed: string }[] = [
  { species: 'chicken', breed: 'yellow' },
  { species: 'duck', breed: 'yellow' },
  { species: 'cat', breed: 'orange' },
  { species: 'dog', breed: 'shiba' },
]

const single = computed(() => (props.pets.length === 1 ? props.pets[0] : null))
const previewPets = computed(() => props.pets.slice(0, 4))
const extraCount = computed(() => Math.max(0, props.pets.length - 4))

// 单宠状态胶囊：只列命中的；一个都没命中时给一枚「很开心」
const singleChips = computed(() => {
  const p = single.value
  if (!p) return []
  const out: { text: string; dot: string }[] = []
  if (p.sick) out.push({ text: '生病了', dot: 'bg-error' })
  if (p.hunger >= 1) out.push({ text: '饿了', dot: 'bg-warning' })
  if (p.dirt >= 1) out.push({ text: '脏了', dot: 'bg-warning' })
  if (out.length === 0) out.push({ text: '很开心', dot: 'bg-success' })
  return out
})

// 多宠汇总胶囊：按生病 / 饿 / 脏汇总只数；全员良好 → 「都很开心」
const multiChips = computed(() => {
  if (props.pets.length < 2) return []
  const sickN = props.pets.filter((p) => p.sick).length
  const hungryN = props.pets.filter((p) => p.hunger >= 1).length
  const dirtyN = props.pets.filter((p) => p.dirt >= 1).length
  const out: { text: string; dot: string }[] = []
  if (sickN > 0) out.push({ text: `${sickN} 只生病了`, dot: 'bg-error' })
  if (hungryN > 0) out.push({ text: `${hungryN} 只饿了`, dot: 'bg-warning' })
  if (dirtyN > 0) out.push({ text: `${dirtyN} 只脏了`, dot: 'bg-warning' })
  if (out.length === 0) out.push({ text: '都很开心', dot: 'bg-success' })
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
    <!-- 单只宠物：形象 + 名字 · 阶段 + 状态胶囊 -->
    <template v-if="single">
      <PetThumb
        :species="single.species"
        :breed="single.breed"
        :variant="single.variant"
        :stage="single.stage"
        :size="56"
        backdrop
      />
      <div class="min-w-0 flex-1">
        <p class="truncate font-medium">{{ single.name }} · {{ single.stageName }}</p>
        <div class="mt-1 flex flex-wrap gap-1.5">
          <span v-for="c in singleChips" :key="c.text" class="status-chip">
            <span class="size-1.5 rounded-full" :class="c.dot"></span>{{ c.text }}
          </span>
        </div>
      </div>
    </template>

    <!-- 多只宠物：2×2 缩略图（最多 4 只，超出带 +N）+ 数量 + 汇总状态胶囊 -->
    <template v-else-if="pets.length >= 2">
      <div class="relative grid shrink-0 grid-cols-2 gap-1" aria-hidden="true">
        <PetThumb
          v-for="p in previewPets"
          :key="p.uuid"
          :species="p.species"
          :breed="p.breed"
          :variant="p.variant"
          :stage="p.stage"
          :size="36"
          backdrop
        />
        <span
          v-if="extraCount > 0"
          class="absolute -right-1 -bottom-1 rounded-full bg-base-300 px-1.5 text-[10px] leading-4 font-semibold text-base-content"
        >
          +{{ extraCount }}
        </span>
      </div>
      <div class="min-w-0 flex-1">
        <p class="truncate font-medium">我的宠物 · 共 {{ pets.length }} 只</p>
        <div class="mt-1 flex flex-wrap gap-1.5">
          <span v-for="c in multiChips" :key="c.text" class="status-chip">
            <span class="size-1.5 rounded-full" :class="c.dot"></span>{{ c.text }}
          </span>
        </div>
      </div>
    </template>

    <!-- 无宠物：四只小形象当预告 + 领养价 -->
    <template v-else>
      <!-- 2×2 排：比一行四只省宽度，360 宽下领养价那行也不折行 -->
      <div class="grid shrink-0 grid-cols-2 gap-1" aria-hidden="true">
        <PetThumb
          v-for="t in TEASERS"
          :key="t.species"
          :species="t.species"
          :breed="t.breed"
          variant="common"
          :stage="0"
          :size="36"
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
