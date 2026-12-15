import { ref, type Ref } from 'vue'
import { api } from './api'

export interface SiblingOption {
  id: number
  displayName: string
}

export interface Me {
  id: number
  username: string
  displayName: string
  role: 'parent' | 'child'
  familyId: number
  familyName: string
  canReturnToParent: boolean
  hasParentPin: boolean
  siblings?: SiblingOption[]
}

// 模块级单例：整个应用共享一份会话状态。
const me: Ref<Me | null> = ref(null)
let inflight: Promise<void> | null = null

export function useSession() {
  async function refresh(): Promise<void> {
    if (inflight) return inflight
    inflight = (async () => {
      try {
        const res = await api<{ user: Me }>('GET', '/api/me')
        me.value = res.user
      } catch {
        me.value = null
      } finally {
        inflight = null
      }
    })()
    return inflight
  }

  function setMe(user: Me | null): void {
    me.value = user
  }

  async function logout(): Promise<void> {
    try {
      await api('POST', '/api/auth/logout')
    } finally {
      me.value = null
    }
  }

  return { me, setMe, refresh, logout }
}
