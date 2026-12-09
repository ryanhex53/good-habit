import { ref, type Ref } from 'vue'
import type { NewAchievement } from '../types'

/** 一条庆祝卡的停留时长（毫秒）。 */
export const CELEBRATE_MS = 3000
/** 两条之间留给淡出动画的间隔（毫秒；toast-fade 离场 0.25s）。 */
export const CELEBRATION_GAP_MS = 260

// 模块级单例：整个应用共享一条队列，且不挂 router.afterEach——
// 普通 toast 切页即清（useToast.ts），庆祝不能走它：孩子播到一半切页面，剩下的继续播完。
const current = ref<NewAchievement | null>(null)
const queue: NewAchievement[] = []

let gapTimer = 0

/** 当前这条播完后取下一条；没有排队的就把 current 留在 null。 */
function promoteNext(): void {
  gapTimer = 0
  if (queue.length === 0) return
  current.value = queue.shift() ?? null
}

/** 当前这条播完：清空卡片，间隔后取下一条（由庆祝宿主在 CELEBRATE_MS 后调用）。 */
function advance(): void {
  current.value = null
  window.clearTimeout(gapTimer)
  gapTimer = window.setTimeout(promoteNext, CELEBRATION_GAP_MS)
}

/** 排入一批新达成的成就；没有正在播、也没有间隔在走时立刻开始第一条。 */
function enqueue(items: NewAchievement[]): void {
  if (items.length === 0) return
  queue.push(...items)
  if (current.value === null && gapTimer === 0) promoteNext()
}

export function useAchievementCelebration(): {
  current: Ref<NewAchievement | null>
  enqueue: (items: NewAchievement[]) => void
  advance: () => void
} {
  return { current, enqueue, advance }
}
