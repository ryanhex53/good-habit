<script setup lang="ts">
// 庆祝宿主：常驻 App.vue。每轮到一条新成就就喷一次礼花，并弹出带「收下」按钮的对话框——
// 点了才播下一条（toast 停几秒就没了，孩子容易整段错过）。
// 队列是模块级单例，路由切换不清——孩子看着弹窗时切页面，弹窗留着、剩下的继续播完。
import { watch } from 'vue'
import { useAchievementCelebration } from '../composables/useAchievementCelebration'
import { burstConfetti } from '../fx/confetti'
import BaseDialog from './ui/BaseDialog.vue'

const { current, advance } = useAchievementCelebration()
watch(
  current,
  (item) => {
    if (item) burstConfetti()
  },
  // post：等弹窗真正挂载（showModal 进 top layer）之后再喷，礼花画布才能挂进弹窗、盖在它上面
  { immediate: true, flush: 'post' },
)
</script>

<template>
  <!-- 不可关闭（Esc 与点遮罩都无效）：必须点「收下」。只有模态对话框默认的轻微压暗，不另加遮罩层；礼花画布挂在弹窗内部（top layer），碎片会盖在弹窗上层。 -->
  <BaseDialog v-if="current" :label="`达成成就「${current.title}」`" :dismissible="false">
    <div class="flex flex-col items-center gap-2 py-2 text-center">
      <p class="font-bold text-brand-ink">🎉 达成成就 🎉</p>
      <p class="text-xl font-bold">{{ current.title }}</p>
      <p class="text-2xl font-extrabold text-success">+{{ current.rewardPoints }} 积分</p>
      <p class="text-base text-base-content/70">{{ current.summary }}</p>
      <button class="btn btn-primary btn-block mt-2 max-lg:btn-lg" @click="advance">收下</button>
    </div>
  </BaseDialog>
</template>
