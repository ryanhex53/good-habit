<script setup lang="ts">
// 宠物缩略图：构建期预渲染的 Scene 环境静帧 PNG（gen-thumbs.mts 产物，petThumbnail() 按 URL 校验存在），
// 按 物种:品种:毛色:阶段 缓存；加载中留空，失败显示表情占位。
// - shape：'rounded'（默认，圆角方形画框，卡片 / 领养 / 图鉴展示更多环境）或 'circle'（圆形头像，胶囊小图用）。
// - silhouette：图鉴未发现格用透明底剪影（sil-<species>-<breed>.png），不加画框裁切与描边。
// - backdrop：兼容旧调用方保留；环境图本身不透明，仅在加载失败退回表情占位或留白时垫柔和底色。
// - alt 缺省为空：这些位置旁边都有名字 / 物种名文字，形象不重复报读。
import { computed, onMounted, ref, watch } from 'vue'
import { petSilhouette, petThumbnail } from './thumbnail'
import { SPECIES_EMOJI, type PetStageLevel } from './riveHost'
import type { PetSpeciesKey, PetVariant } from '../../types'

const props = withDefaults(
  defineProps<{
    species: PetSpeciesKey
    breed: string
    variant: PetVariant
    stage?: PetStageLevel
    size?: number // 边长（px）
    alt?: string
    backdrop?: boolean
    shape?: 'rounded' | 'circle'
    silhouette?: boolean
  }>(),
  { stage: 0, size: 56, alt: '', backdrop: false, shape: 'rounded', silhouette: false },
)

const src = ref('') // URL；'' = 还没好
const failed = ref(false)
let generation = 0 // 换 key 时让迟到的结果失效

const radiusClass = computed(() => {
  if (props.silhouette) return ''
  if (props.shape === 'circle') return 'rounded-full'
  return props.size <= 40 ? 'rounded-lg' : 'rounded-xl'
})

const frameClass = computed(() => {
  if (props.silhouette) return ''
  if (failed.value) return props.backdrop ? `${radiusClass.value} bg-base-300/55` : radiusClass.value
  return `${radiusClass.value} overflow-hidden ring-1 ring-base-content/10`
})

async function load(): Promise<void> {
  const gen = ++generation
  failed.value = false
  const url = props.silhouette
    ? await petSilhouette(props.species, props.breed)
    : await petThumbnail(props.species, props.breed, props.variant, props.stage)
  if (gen !== generation) return
  src.value = url
  failed.value = url === ''
}

onMounted(load)
watch(() => [props.species, props.breed, props.variant, props.stage, props.silhouette], load)
</script>

<template>
  <span
    class="flex shrink-0 items-center justify-center"
    :class="frameClass"
    :style="{ width: size + 'px', height: size + 'px' }"
  >
    <img
      v-if="src && !failed"
      :src="src"
      :width="size"
      :height="size"
      :alt="alt"
      class="block size-full object-cover"
      draggable="false"
      decoding="async"
    />
    <span
      v-else-if="failed"
      class="leading-none"
      :style="{ fontSize: Math.round(size * 0.5) + 'px' }"
      aria-hidden="true"
      >{{ SPECIES_EMOJI[species] }}</span
    >
  </span>
</template>
