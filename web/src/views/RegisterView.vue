<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api'
import { useSession } from '../session'
import { homeOf } from '../router'
import BaseIcon from '../components/ui/BaseIcon.vue'
import FormField from '../components/ui/FormField.vue'

const route = useRoute()
const router = useRouter()
const { me, refresh } = useSession()

const username = ref('')
const password = ref('')
const displayName = ref('')
const familyName = ref('')
const inviteCode = ref('')
const showInviteInput = ref(false)
const inviteFamilyName = ref('')
const inviteErr = ref('')
const busy = ref(false)
const error = ref('')

const cleanInvite = computed(() => inviteCode.value.replace(/[\s-]/g, '').toUpperCase())
const isInvited = computed(() => cleanInvite.value.length === 8 && inviteFamilyName.value !== '')

let checkSeq = 0
async function lookupInvite() {
  const code = cleanInvite.value
  inviteFamilyName.value = ''
  inviteErr.value = ''
  if (code.length === 0) return
  if (code.length < 8) return
  const seq = ++checkSeq
  try {
    const res = await api<{ familyName: string }>(
      'GET',
      `/api/auth/invite-info?code=${encodeURIComponent(code)}`,
    )
    if (seq !== checkSeq) return
    inviteFamilyName.value = res.familyName
  } catch (e) {
    if (seq !== checkSeq) return
    inviteErr.value = errMsg(e)
  }
}

watch(inviteCode, lookupInvite)

onMounted(() => {
  const q = route.query.invite
  if (typeof q === 'string' && q.trim() !== '') {
    inviteCode.value = q.trim().toUpperCase()
    showInviteInput.value = true
    lookupInvite()
  }
})

async function submit() {
  if (busy.value) return
  if (cleanInvite.value.length > 0 && cleanInvite.value.length !== 8) {
    error.value = '邀请码应为 8 位字符，或清空以创建新家庭'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await api('POST', '/api/auth/register', {
      username: username.value,
      password: password.value,
      displayName: displayName.value || undefined,
      familyName: isInvited.value ? undefined : familyName.value || undefined,
      inviteCode: cleanInvite.value || undefined,
    })
    await refresh()
    // 同 LoginView：push('/') 经重定向回到当前路由会被静默中止，直接跳角色首页
    router.push(me.value ? homeOf(me.value.role) : '/login')
  } catch (e) {
    error.value = errMsg(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="relative grid min-h-dvh overflow-hidden place-items-center bg-base-200 p-4">
    <div
      class="pointer-events-none absolute -top-24 -right-24 size-96 rounded-full bg-primary/10 blur-3xl"
      aria-hidden="true"
    ></div>

    <div class="card relative w-full max-w-sm bg-base-100 shadow-overlay">
      <div class="card-body gap-4">
        <div class="text-center">
          <div class="flex items-center justify-center gap-2">
            <span
              class="inline-flex size-10 items-center justify-center rounded-xl bg-primary text-primary-content"
            >
              <BaseIcon name="star" class="size-6" />
            </span>
            <h1 class="text-2xl font-bold">{{ isInvited ? '加入家庭' : '注册' }}</h1>
          </div>
          <p class="mt-1 text-sm text-base-content/60">
            {{ isInvited ? `受邀加入「${inviteFamilyName}」，创建你的个人账号` : '创建你的家庭积分账户' }}
          </p>
        </div>

        <div v-if="isInvited" class="alert alert-success py-2 text-sm">
          <span>正在加入家庭：<strong>{{ inviteFamilyName }}</strong></span>
        </div>

        <form class="flex flex-col gap-3" @submit.prevent="submit">
          <FormField label="我的称呼" hint="如：爸爸、妈妈（可不填）" for-id="display-name">
            <input
              id="display-name"
              v-model="displayName"
              placeholder="例如：爸爸"
              class="input w-full text-base max-lg:input-lg"
            />
          </FormField>
          <FormField label="登录用户名" hint="3-32 位小写字母/数字/下划线" for-id="username">
            <input
              id="username"
              v-model="username"
              class="input w-full text-base max-lg:input-lg"
              autocomplete="username"
            />
          </FormField>
          <FormField label="密码" hint="至少 8 位" for-id="password">
            <input
              id="password"
              v-model="password"
              type="password"
              class="input w-full text-base max-lg:input-lg"
              autocomplete="new-password"
            />
          </FormField>
          <FormField v-if="!isInvited" label="家庭名" hint="可不填，默认「我们家」" for-id="family">
            <input
              id="family"
              v-model="familyName"
              placeholder="我们家"
              class="input w-full text-base max-lg:input-lg"
            />
          </FormField>

          <div v-if="showInviteInput">
            <FormField label="家庭邀请码" hint="若要新建家庭请清空此项" for-id="invite-code">
              <input
                id="invite-code"
                v-model="inviteCode"
                placeholder="XXXX-XXXX"
                class="input w-full font-mono uppercase tracking-wider text-base max-lg:input-lg"
              />
            </FormField>
            <p v-if="inviteErr" class="mt-1 text-xs text-error">{{ inviteErr }}</p>
          </div>
          <button
            v-else
            type="button"
            class="btn btn-ghost btn-xs self-start px-0 text-base-content/60"
            @click="showInviteInput = true"
          >
            已有另一位家长的邀请码？点此填写
          </button>

          <p class="min-h-5 text-sm text-error" role="alert">{{ error }}</p>
          <button type="submit" class="btn btn-primary btn-block max-lg:btn-lg" :disabled="busy">
            {{ isInvited ? '加入并进入' : '注册并进入' }}
          </button>
        </form>

        <p class="text-center text-sm text-base-content/60">
          已有账号？<RouterLink to="/login" class="link text-brand-ink">去登录</RouterLink>
        </p>
      </div>
    </div>
  </div>
</template>
