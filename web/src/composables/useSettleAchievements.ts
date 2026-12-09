import { api } from '../api'
import type { SettleResp } from '../types'
import { useAchievementCelebration } from './useAchievementCelebration'

// 模块级在途去重：同一时刻的并发结算共用一个请求（写法照 session.ts）。
let inflight: Promise<SettleResp | null> | null = null

/**
 * 调一次孩子结算；同一时刻的并发调用共用一个在途请求。
 * 新达成的成就送进应用级庆祝队列。失败返回 null（调用方照常加载页面）。
 */
export function settleAchievements(): Promise<SettleResp | null> {
  if (inflight) return inflight
  inflight = (async () => {
    try {
      const res = await api<SettleResp>('POST', '/api/achievements/settle')
      if (res.newlyAchieved.length > 0) {
        useAchievementCelebration().enqueue(res.newlyAchieved)
      }
      return res
    } catch {
      return null
    } finally {
      inflight = null
    }
  })()
  return inflight
}
