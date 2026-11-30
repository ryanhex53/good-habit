<script setup lang="ts">
// 宠物缩略图：构建期预渲染的静帧 PNG（gen-thumbs.mts 产物，petThumbnail() 按 URL 校验存在），
// 按 物种:品种:毛色:阶段 缓存；加载中留空，失败显示表情占位。
// - 替代原来所有静态位置的 PetSprite（首页卡 / 总览卡 / 领养卡 / 图鉴 / 纪念册）；要动的舞台用 PetStage。
// - backdrop：形象后垫一枚柔和圆盘（等价于旧 PetSprite 的 backdrop prop）——近白毛色在白色纸面上会隐身，
//   白色表面上的小图才开；剪影（brightness-0）不垫。
// - alt 缺省为空：这些位置旁边都有名字 / 物种名文字，形象不重复报读。
import { onMounted, ref, watch } from 'vue'
import { petThumbnail } from './thumbnail'
import { SPECIES_EMOJI, type PetStageLevel } from './riveHost'
import type { PetSpeciesKey, PetVariant } from '../../types'

const props = withDefaults(
  defineProps<{
    species: PetSpeciesKey
    breed: string
    variant: PetVariant
    stage?: PetStageLevel
    size?: number // 边长（px），圆盘与图片同尺寸
    alt?: string
    backdrop?: boolean
  }>(),
  { stage: 0, size: 56, alt: '', backdrop: false },
)

const src = ref('') // data URL；'' = 还没好
const failed = ref(false)
let generation = 0 // 换 key 时让迟到的结果失效

async function load(): Promise<void> {
  const gen = ++generation
  failed.value = false
  const url = await petThumbnail(props.species, props.breed, props.variant, props.stage)
  if (gen !== generation) return
  src.value = url
  failed.value = url === ''
}

onMounted(load)
watch(() => [props.species, props.breed, props.variant, props.stage], load)
</script>

<template>
  <span
    class="flex shrink-0 items-center justify-center"
    :class="backdrop && !failed ? 'rounded-full bg-base-300/55' : ''"
    :style="{ width: size + 'px', height: size + 'px' }"
  >
    <img
      v-if="src && !failed"
      :src="src"
      :width="size"
      :height="size"
      :alt="alt"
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
