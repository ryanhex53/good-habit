<script setup lang="ts">
// 庆祝宿主：常驻 App.vue。每轮到一条新成就就喷一次礼花，停留 CELEBRATE_MS 后播下一条。
// 队列是模块级单例，路由切换不清——孩子播到一半切页面，剩下的继续播完。
import { onUnmounted, watch } from 'vue'
import { CELEBRATE_MS, useAchievementCelebration } from '../composables/useAchievementCelebration'
import { burstConfetti, CONFETTI_ORIGIN_Y_RATIO } from '../fx/confetti'

const { current, advance } = useAchievementCelebration()
let timer = 0
watch(current, (item) => {
  window.clearTimeout(timer)
  if (!item) return
  burstConfetti(window.innerWidth / 2, window.innerHeight * CONFETTI_ORIGIN_Y_RATIO)
  timer = window.setTimeout(advance, CELEBRATE_MS)
})
onUnmounted(() => window.clearTimeout(timer))
</script>

<template>
  <!-- 比普通 toast 再抬高一层：两者同时出现时上下排开，互不遮挡 -->
  <Transition name="toast-fade">
    <div
      v-if="current"
      class="toast toast-center toast-bottom pointer-events-none z-50 mb-40 lg:mb-20"
      role="status"
      aria-live="polite"
    >
      <div class="alert alert-success border-none py-2 shadow-overlay">
        <span class="text-sm font-medium">🎉 达成成就「{{ current.title }}」+{{ current.rewardPoints }} 积分！</span>
      </div>
    </div>
  </Transition>
</template>
