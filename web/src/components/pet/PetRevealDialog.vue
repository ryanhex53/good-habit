<script setup lang="ts">
// 开箱揭晓弹窗：挂载即开始。0–1200ms 纸箱摇动（这一段不可关闭：Esc 被拦、不渲染遮罩表单），
// ≥1200ms 揭晓——形象弹入 + 按稀有度出特效 + 性格卡 + 「带它回家」。
// - 纸箱阶段就开始预取 Rive 运行时与该物种的 .riv 字节：1.2s 的摇箱动画正好吸收下载，
//   揭晓瞬间 PetStage 挂载时 wasm / 文件多半已就绪，不用再等。
// - 关闭一律经父组件卸载完成：按钮 / Esc / 遮罩三条路都 emit('close')，父组件在 @close 里落地
//   领养结果——宠物不会因为弹窗怎么关而丢。
// - prefers-reduced-motion：跳过纸箱阶段直接揭晓（不起定时器）。
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { PetView } from '../../types'
import BaseDialog from '../ui/BaseDialog.vue'
import PetStage from './PetStage.vue'
import { loadRive, petRiveBuffer } from './riveHost'

const BOX_MS = 1200 // 纸箱摇动的时长

const props = defineProps<{ pet: PetView; sleep?: boolean }>()
const emit = defineEmits<{ (e: 'close'): void }>()

// ---- 阶段：false = 纸箱，true = 揭晓（减少动态效果时直接揭晓）----
const revealed = ref(window.matchMedia('(prefers-reduced-motion: reduce)').matches)
let timer: ReturnType<typeof setTimeout> | undefined

onMounted(() => {
  // 预取失败静默（PetStage 挂载时会再试一次并走表情兜底）
  void loadRive().catch(() => undefined)
  void petRiveBuffer(props.pet.species).catch(() => undefined)
  if (revealed.value) return
  timer = setTimeout(() => {
    revealed.value = true
    timer = undefined
  }, BOX_MS)
})

onUnmounted(() => {
  if (timer !== undefined) clearTimeout(timer)
})

// ---- 纸箱配色（与品种无关的固定色，模板中不出现十六进制）----
const SHADOW = '#2B2722' // 地面阴影（墨色）
const BOX = '#D9A066' // 箱体：牛皮纸黄
const LID = '#B07A4A' // 箱盖：更深一档
const Q = '#6B4423' // 问号

// ---- 稀有度特效：超稀有三个 ✦ 绕形象飘，稀有两个 ★，普通两个 ♥ ----
// pos = 围绕形象的锚点（left / top，相对 180 形象框的百分比）；d = 动画错峰
const SPARKS: Record<PetView['rarity'], { glyph: string; cls: string; pos: [number, number]; d: string }[]> = {
  2: [
    { glyph: '✦', cls: 'text-accent', pos: [2, 38], d: '0s' },
    { glyph: '✦', cls: 'text-accent', pos: [88, 30], d: '.45s' },
    { glyph: '✦', cls: 'text-accent', pos: [45, 4], d: '.9s' },
  ],
  1: [
    { glyph: '★', cls: 'text-warning', pos: [4, 40], d: '0s' },
    { glyph: '★', cls: 'text-warning', pos: [86, 32], d: '.5s' },
  ],
  0: [
    { glyph: '♥', cls: 'text-error', pos: [6, 42], d: '0s' },
    { glyph: '♥', cls: 'text-error', pos: [84, 34], d: '.5s' },
  ],
}
const sparks = computed(() => SPARKS[props.pet.rarity])
</script>

<template>
  <!-- 纸箱阶段 dismissible=false：BaseDialog 吞掉 Esc 且不渲染遮罩表单；揭晓后三条关闭路径都 emit('close') -->
  <BaseDialog :dismissible="revealed" label="开箱揭晓" @close="emit('close')">
    <div class="flex flex-col items-center gap-2 py-2 text-center">
      <!-- 纸箱：摇一摇 -->
      <template v-if="!revealed">
        <svg class="pet-box" viewBox="0 0 200 200" width="180" height="180" role="img" aria-label="纸箱">
          <ellipse cx="100" cy="184" rx="58" ry="7" :fill="SHADOW" opacity=".16" />
          <rect x="44" y="88" width="112" height="92" rx="8" :fill="BOX" />
          <!-- 箱盖比箱体宽一圈、更深一档 -->
          <rect x="36" y="68" width="128" height="28" rx="8" :fill="LID" />
          <text x="100" y="160" text-anchor="middle" font-size="58" font-weight="700" :fill="Q">?</text>
        </svg>
        <p class="text-base text-base-content/70">摇一摇…</p>
      </template>

      <!-- 揭晓：超稀有横幅 → 形象（含稀有度特效）→「是 品种 · 毛色！」→ 稀有胶囊 → 性格卡 → 带它回家 -->
      <template v-else>
        <p v-if="pet.rarity === 2" class="text-lg font-bold text-accent">✨ 超稀有 ✨</p>
        <div class="relative">
          <!-- Rive 舞台（环境 + 形象）只在揭晓后挂载（本分支 v-else 仅 revealed 后渲染）；弹入动画留在圆形裁切框上 -->
          <div class="animate-pop overflow-hidden rounded-full">
            <PetStage
              :species="pet.species"
              :breed="pet.breed"
              :variant="pet.variant"
              :stage="pet.stage"
              :sleep="sleep"
              :size="180"
            />
          </div>
          <span
            v-for="(s, i) in sparks"
            :key="i"
            class="pet-spark text-xl"
            :class="s.cls"
            :style="{ left: s.pos[0] + '%', top: s.pos[1] + '%', animationDelay: s.d }"
            aria-hidden="true"
          >
            {{ s.glyph }}
          </span>
        </div>
        <p class="text-xl font-bold">是 {{ pet.breedName }} · {{ pet.variantName }}！</p>
        <p v-if="pet.rarity === 1">
          <span class="status-chip">稀有</span>
        </p>
        <p>
          <span class="status-chip">{{ pet.personalityName }}：{{ pet.personalityDesc }}</span>
        </p>
        <button type="button" class="btn btn-primary btn-block mt-2 max-lg:btn-lg" @click="emit('close')">
          带它回家
        </button>
      </template>
    </div>
  </BaseDialog>
</template>

<style scoped>
/* 纸箱摇动：复用全局 wiggle 关键帧，改成循环（原版摇两下就停） */
.pet-box {
  animation: var(--animate-wiggle);
  animation-iteration-count: infinite;
}

/* 稀有度特效：从形象两侧往上飘、渐隐，循环；backwards 让错峰等待期间也不露原形 */
.pet-spark {
  position: absolute;
  pointer-events: none;
  line-height: 1;
  animation: pet-spark 1.8s ease-out infinite backwards;
}
@keyframes pet-spark {
  0% {
    transform: translateY(8px) scale(0.6);
    opacity: 0;
  }
  30% {
    opacity: 1;
  }
  100% {
    transform: translateY(-22px) scale(1);
    opacity: 0;
  }
}
</style>
