<script setup lang="ts">
// 图鉴弹窗：按目录顺序「品种 × 毛色」36 格常驻：已发现的画形象（阶段取养到的最高阶段），
// 未发现的画剪影 +「???」。
// - 形象是构建期预渲染的静帧 PNG（PetThumb → petThumbnail() 按约定 URL 校验存在，缓存按 物种:品种:毛色:阶段）。
// - 白色弹窗上近白毛色会隐身：已发现的形象一律垫圆盘（backdrop）；剪影本身是黑的，不垫。
// - 数据由父组件拉取（/api/pet/collection），这里只负责画。
import { computed } from 'vue'
import type { PetCollection } from '../../types'
import BaseDialog from '../ui/BaseDialog.vue'
import PetThumb from './PetThumb.vue'

const props = defineProps<{ collection: PetCollection }>()
const emit = defineEmits<{ (e: 'close'): void }>()

const STAGE_ADULT = 4 // 养到成年（阶段 4）才打胶囊
const RARITY_ULTRA = 2 // 超稀有格打 ✨ 角标

// 行 = 每个物种下的每个品种（扁平成一层 v-for）；key 用 物种:品种，鸡鸭的品种 key 都是 yellow 也不撞
const rows = computed(() =>
  props.collection.catalog.flatMap((sp) => sp.breeds.map((br) => ({ species: sp.key, breed: br }))),
)
const total = computed(() => rows.value.reduce((n, r) => n + r.breed.variants.length, 0))
const discovered = computed(() =>
  rows.value.reduce((n, r) => n + r.breed.variants.filter((v) => v.discovered).length, 0),
)
</script>

<template>
  <BaseDialog label="图鉴" @close="emit('close')">
    <div class="flex flex-col gap-3">
      <div class="flex items-baseline justify-between">
        <h3 class="text-xl font-bold">图鉴</h3>
        <span class="text-sm text-base-content/60">已收集 {{ discovered }} / {{ total }}</span>
      </div>

      <!-- 列表区限高、内部滚动；键盘聚焦改用项目同款橙色外扩焦点环 -->
      <div
        class="flex max-h-[68dvh] flex-col gap-2 overflow-y-auto focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      >
        <!-- 每个品种一行：品种名 + 三个毛色槽（普通 / 稀有 / 超稀有） -->
        <div v-for="row in rows" :key="row.species + ':' + row.breed.key" class="flex items-start gap-3">
          <span class="w-14 shrink-0 text-sm leading-14 font-medium">{{ row.breed.name }}</span>
          <div class="flex gap-2">
            <div v-for="v in row.breed.variants" :key="v.key" class="relative w-16 text-center">
              <!-- 已发现：形象（阶段取养到的最高阶段）+ 毛色名 + 养到成年胶囊 + 超稀有角标 -->
              <template v-if="v.discovered">
                <PetThumb
                  class="mx-auto"
                  :species="row.species"
                  :breed="row.breed.key"
                  :variant="v.key"
                  :stage="v.bestStage"
                  :size="56"
                  backdrop
                />
                <p class="text-xs text-base-content/70">{{ v.name }}</p>
                <span v-if="v.bestStage === STAGE_ADULT" class="status-chip px-2">养到成年</span>
                <span v-if="v.rarity === RARITY_ULTRA" class="absolute top-0 right-0 text-sm">✨</span>
              </template>
              <!-- 未发现：透明底剪影 + ???（专读 sil-<species>-<breed>.png，避免带环境背景图变成纯灰方块） -->
              <template v-else>
                <PetThumb
                  class="pet-silhouette mx-auto brightness-0 opacity-20"
                  :species="row.species"
                  :breed="row.breed.key"
                  variant="common"
                  :stage="0"
                  :size="56"
                  silhouette
                />
                <p class="text-xs text-base-content/50">???</p>
              </template>
            </div>
          </div>
        </div>
      </div>
    </div>
  </BaseDialog>
</template>

<style scoped>
/* 深色主题下 20% 的黑影在深色纸面上看不见：反相成白影（brightness-0 / opacity-20 两个工具类照旧，只加一层反相）。
   整条选择器放进 :global()：祖先是 <html data-theme>，不在本组件作用域内 */
:global([data-theme='dark'] .pet-silhouette) {
  filter: brightness(0) invert(1);
}
</style>
