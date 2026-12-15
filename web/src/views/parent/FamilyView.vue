<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, errMsg } from '../../api'
import { useDialogs } from '../../composables/useDialogs'
import { useToast } from '../../composables/useToast'
import { useSession } from '../../session'
import { fmtTime, type FamilyInfo, type InviteCodeInfo, type SessionInfo } from '../../types'
import BaseIcon from '../../components/ui/BaseIcon.vue'
import FormField from '../../components/ui/FormField.vue'
import PageHeader from '../../components/ui/PageHeader.vue'
import QrCode from '../../components/ui/QrCode.vue'

const { me, refresh: refreshSession } = useSession()
const dialogs = useDialogs()
const toast = useToast()

const family = ref<FamilyInfo | null>(null)
const sessions = ref<SessionInfo[]>([])

// 资料编辑
const familyName = ref('')
const displayName = ref('')
const busyProfile = ref(false)

// 家长 PIN
const newPin = ref('')
const busyPin = ref(false)

// 邀请码
const invite = ref<InviteCodeInfo | null>(null)
const busyInvite = ref(false)

// 修改密码
const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')
const busyPw = ref(false)
const pwError = ref('')

const formattedInvite = computed(() => {
  const c = invite.value?.code ?? ''
  return c.length === 8 ? `${c.slice(0, 4)}-${c.slice(4)}` : c
})
const inviteUrl = computed(() =>
  invite.value ? `${location.origin}/register?invite=${encodeURIComponent(invite.value.code)}` : '',
)

async function load() {
  const [fam, sess] = await Promise.all([
    api<FamilyInfo>('GET', '/api/family'),
    api<{ sessions: SessionInfo[] }>('GET', '/api/sessions'),
  ])
  family.value = fam
  familyName.value = fam.name
  invite.value = fam.activeInvite
  const self = fam.parents.find((p) => p.self)
  displayName.value = self?.displayName ?? me.value?.displayName ?? ''
  sessions.value = sess.sessions
}

async function saveProfile() {
  if (busyProfile.value) return
  busyProfile.value = true
  try {
    await api('PATCH', '/api/family', {
      name: familyName.value.trim(),
      displayName: displayName.value.trim(),
    })
    await Promise.all([load(), refreshSession()])
    toast.show('家庭资料已保存', 2000)
  } catch (e) {
    toast.show(errMsg(e), 2500)
  } finally {
    busyProfile.value = false
  }
}

async function savePin() {
  const pin = newPin.value.trim()
  if (!/^[0-9]{4,6}$/.test(pin)) {
    toast.show('PIN 码需为 4–6 位纯数字', 2200)
    return
  }
  if (busyPin.value) return
  busyPin.value = true
  try {
    await api('PUT', '/api/family/pin', { pin })
    newPin.value = ''
    await Promise.all([load(), refreshSession()])
    toast.show('家长 PIN 已更新', 2000)
  } catch (e) {
    toast.show(errMsg(e), 2500)
  } finally {
    busyPin.value = false
  }
}

async function clearPin() {
  const ok = await dialogs.confirm({
    title: '关闭家长 PIN 保护',
    message: '关闭后，在同一设备上从孩子端切回家长端将不再需要输入 PIN 码。',
    confirmText: '关闭 PIN',
    tone: 'error',
  })
  if (!ok) return
  try {
    await api('PUT', '/api/family/pin', { pin: '' })
    await Promise.all([load(), refreshSession()])
    toast.show('已关闭家长 PIN', 2000)
  } catch (e) {
    toast.show(errMsg(e), 2500)
  }
}

async function createInvite() {
  if (busyInvite.value) return
  busyInvite.value = true
  try {
    invite.value = await api<InviteCodeInfo>('POST', '/api/family/invite-code')
  } catch (e) {
    toast.show(errMsg(e), 2500)
  } finally {
    busyInvite.value = false
  }
}

async function revokeInvite() {
  try {
    await api('DELETE', '/api/family/invite-code')
    invite.value = null
    toast.show('已撤销邀请码', 2000)
  } catch (e) {
    toast.show(errMsg(e), 2500)
  }
}

async function copyInvite() {
  if (!inviteUrl.value) return
  try {
    await navigator.clipboard.writeText(inviteUrl.value)
    toast.show('已复制家庭邀请链接', 2000)
  } catch {
    toast.show(`邀请码：${formattedInvite.value}`, 2500)
  }
}

function sessionRoleLabel(s: SessionInfo): string {
  if (s.ownerName) return `${s.ownerName}（正在体验 ${s.actingAs}）`
  if (s.role === 'parent') return `${s.userName} · 家长`
  return `${s.userName} · 孩子独立设备`
}

async function revokeSession(s: SessionInfo) {
  const ok = await dialogs.confirm({
    title: '下线设备',
    message: `确定让「${sessionRoleLabel(s)}」（${s.device || '未知设备'}）退出登录吗？`,
    confirmText: '确认下线',
    tone: 'error',
  })
  if (!ok) return
  try {
    await api('DELETE', `/api/sessions/${s.id}`)
    sessions.value = sessions.value.filter((it) => it.id !== s.id)
    toast.show('设备已下线', 2000)
  } catch (e) {
    toast.show(errMsg(e), 2500)
  }
}

async function changePassword() {
  pwError.value = ''
  if (newPassword.value.length < 8) {
    pwError.value = '新密码至少 8 位'
    return
  }
  if (newPassword.value !== confirmPassword.value) {
    pwError.value = '两次输入的新密码不一致'
    return
  }
  if (busyPw.value) return
  busyPw.value = true
  try {
    await api('POST', '/api/auth/change-password', {
      currentPassword: currentPassword.value,
      newPassword: newPassword.value,
    })
    currentPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    toast.show('密码已修改，其他设备已自动下线', 2600)
    load()
  } catch (e) {
    pwError.value = errMsg(e)
  } finally {
    busyPw.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="flex flex-col gap-6">
    <PageHeader title="家庭与账号" />

    <!-- 1. 家庭与个人资料 -->
    <section class="surface p-5">
      <h3 class="text-base font-semibold">家庭与个人资料</h3>
      <form class="mt-4 grid gap-3 sm:grid-cols-2" @submit.prevent="saveProfile">
        <FormField label="家庭名称" for-id="fam-name">
          <input id="fam-name" v-model="familyName" class="input w-full text-base" maxlength="30" />
        </FormField>
        <FormField label="我的称呼" hint="账单上会显示操作人称呼" for-id="my-disp">
          <input id="my-disp" v-model="displayName" class="input w-full text-base" maxlength="20" />
        </FormField>
        <div class="sm:col-span-2">
          <button type="submit" class="btn btn-primary max-lg:btn-lg" :disabled="busyProfile">
            保存资料
          </button>
        </div>
      </form>
    </section>

    <!-- 2. 家长 PIN 码 -->
    <section class="surface p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <BaseIcon name="shield" class="size-5 text-brand-ink" />
          <h3 class="text-base font-semibold">家长切换 PIN 码</h3>
        </div>
        <span class="badge" :class="family?.hasParentPin ? 'badge-success badge-soft' : 'badge-ghost'">
          {{ family?.hasParentPin ? '已开启保护' : '未设置' }}
        </span>
      </div>
      <p class="mt-1 text-sm text-base-content/65">
        在共享手机/平板上「进入孩子端」后，切回家长端或切换其他孩子时需验证此 PIN（4–6 位数字）。
      </p>
      <form class="mt-4 flex flex-wrap items-center gap-2" @submit.prevent="savePin">
        <input
          v-model="newPin"
          type="password"
          inputmode="numeric"
          maxlength="6"
          placeholder="输入 4–6 位新 PIN"
          class="input w-52 text-base tracking-widest tabular-nums"
        />
        <button type="submit" class="btn btn-primary" :disabled="busyPin || newPin.trim().length < 4">
          {{ family?.hasParentPin ? '修改 PIN' : '开启 PIN' }}
        </button>
        <button
          v-if="family?.hasParentPin"
          type="button"
          class="btn btn-ghost text-error"
          @click="clearPin"
        >
          关闭 PIN
        </button>
      </form>
    </section>

    <!-- 3. 家庭成员与多家长邀请 -->
    <section class="surface p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="text-base font-semibold">家庭管理员</h3>
          <p class="mt-0.5 text-sm text-base-content/60">邀请爸爸/妈妈用各自账号加入，共同管理家庭积分</p>
        </div>
        <button type="button" class="btn btn-soft btn-primary gap-1.5" :disabled="busyInvite" @click="createInvite">
          <BaseIcon name="user-plus" class="size-4" />
          {{ invite ? '重新生成邀请码' : '邀请另一位家长' }}
        </button>
      </div>

      <div v-if="family" class="mt-4 flex flex-col gap-2">
        <div
          v-for="p in family.parents"
          :key="p.id"
          class="flex items-center justify-between rounded-xl bg-base-200/60 px-3.5 py-2.5"
        >
          <div class="min-w-0">
            <p class="font-medium">
              {{ p.displayName }}
              <span v-if="p.self" class="badge badge-primary badge-soft badge-sm ml-1">我</span>
            </p>
            <p class="text-xs text-base-content/55">@{{ p.username }} · 加入于 {{ fmtTime(p.createdAt) }}</p>
          </div>
        </div>
      </div>

      <div v-if="invite" class="mt-4 flex flex-col items-center gap-4 rounded-2xl border border-base-300 p-4 sm:flex-row">
        <QrCode :value="inviteUrl" :size="140" alt="家庭邀请二维码" />
        <div class="flex-1 text-center sm:text-left">
          <p class="text-xs font-medium text-base-content/60">一次性家庭邀请码（24 小时有效）</p>
          <p class="mt-1 font-mono text-2xl font-bold tracking-widest">{{ formattedInvite }}</p>
          <p class="mt-1 text-xs text-base-content/55">
            有效期至 {{ fmtTime(invite.expiresAt) }} · 注册后自动失效
          </p>
          <div class="mt-3 flex flex-wrap justify-center gap-2 sm:justify-start">
            <button type="button" class="btn btn-soft btn-sm gap-1.5" @click="copyInvite">
              <BaseIcon name="copy" class="size-4" />
              复制邀请链接
            </button>
            <button type="button" class="btn btn-ghost btn-sm text-error" @click="revokeInvite">
              撤销
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- 4. 已登录设备管理 -->
    <section class="surface p-5">
      <h3 class="text-base font-semibold">已登录设备</h3>
      <p class="mt-0.5 text-sm text-base-content/60">包括家长手机、共享平板以及已配对的孩子独立设备</p>

      <div class="mt-4 flex flex-col gap-2">
        <div
          v-for="s in sessions"
          :key="s.id"
          class="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-base-200/60 px-3.5 py-2.5"
        >
          <div class="min-w-0 flex-1">
            <p class="flex flex-wrap items-center gap-1.5 font-medium">
              <span>{{ sessionRoleLabel(s) }}</span>
              <span v-if="s.current" class="badge badge-primary badge-soft badge-sm">当前设备</span>
            </p>
            <p class="text-xs text-base-content/55">
              {{ s.device || '浏览器设备' }} · 最近活跃 {{ fmtTime(s.lastSeenAt || s.createdAt) }}
            </p>
          </div>
          <button
            v-if="!s.current"
            type="button"
            class="btn btn-ghost btn-sm text-error"
            @click="revokeSession(s)"
          >
            下线
          </button>
        </div>
      </div>
    </section>

    <!-- 5. 修改登录密码 -->
    <section class="surface p-5">
      <h3 class="text-base font-semibold">修改登录密码</h3>
      <p class="mt-0.5 text-sm text-base-content/60">修改后当前设备保持登录，你的其他设备会自动下线</p>
      <form class="mt-4 flex max-w-sm flex-col gap-3" @submit.prevent="changePassword">
        <FormField label="当前密码" for-id="cur-pw">
          <input
            id="cur-pw"
            v-model="currentPassword"
            type="password"
            autocomplete="current-password"
            class="input w-full text-base"
          />
        </FormField>
        <FormField label="新密码" hint="至少 8 位" for-id="new-pw">
          <input
            id="new-pw"
            v-model="newPassword"
            type="password"
            autocomplete="new-password"
            class="input w-full text-base"
          />
        </FormField>
        <FormField label="确认新密码" for-id="cfm-pw">
          <input
            id="cfm-pw"
            v-model="confirmPassword"
            type="password"
            autocomplete="new-password"
            class="input w-full text-base"
          />
        </FormField>
        <p v-if="pwError" class="text-sm text-error" role="alert">{{ pwError }}</p>
        <button
          type="submit"
          class="btn btn-primary self-start"
          :disabled="busyPw || !currentPassword || !newPassword || !confirmPassword"
        >
          更新密码
        </button>
      </form>
    </section>
  </div>
</template>
