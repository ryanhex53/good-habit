import { useRouter } from 'vue-router'
import { api, errMsg } from '../api'
import { useDialogs } from './useDialogs'
import { useToast } from './useToast'
import { useSession, type Me } from '../session'

const PIN_PROMPT_KEY = 'gh_pin_prompt_seen'

/**
 * 家长端在共享设备上快速切换至指定孩子视角。
 * 首次进入且未设家长 PIN 时给一次轻量提示（可跳过或直接去设置 PIN）。
 */
export function useEnterKid() {
  const router = useRouter()
  const { me, setMe } = useSession()
  const dialogs = useDialogs()
  const toast = useToast()

  async function enterKid(childId: number): Promise<void> {
    if (me.value && !me.value.hasParentPin && !sessionStorage.getItem(PIN_PROMPT_KEY)) {
      sessionStorage.setItem(PIN_PROMPT_KEY, '1')
      const goPin = await dialogs.confirm({
        title: '建议设置 4 位家长 PIN',
        message: '当前还没设置家长 PIN，孩子点击「返回家长」时可直接切换回来。去设置一个数字 PIN 会更安全哦。',
        confirmText: '去设置 PIN',
        cancelText: '先直接进入',
        tone: 'primary',
      })
      if (goPin) {
        router.push('/parent/family')
        return
      }
    }
    try {
      const res = await api<{ user: Me }>('POST', '/api/auth/enter-kid', { childId })
      setMe(res.user)
      router.push('/kid/home')
    } catch (e) {
      toast.show(errMsg(e), 2600)
    }
  }

  return { enterKid }
}
