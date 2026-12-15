<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, errMsg } from '../api'
import { useSession } from '../session'
import { homeOf } from '../router'
import BaseIcon from '../components/ui/BaseIcon.vue'
import FormField from '../components/ui/FormField.vue'

const route = useRoute()
const router = useRouter()
const { me, refresh } = useSession()

const code = ref('')
const busy = ref(false)
const error = ref('')

onMounted(() => {
  const q = route.query.code
  if (typeof q === 'string' && q.trim() !== '') {
    code.value = q.replace(/\D/g, '').slice(0, 6)
  }
})

async function submit() {
  if (busy.value) return
  const digits = code.value.replace(/\D/g, '')
  if (digits.length !== 6) {
    error.value = '请输入 6 位数字配对码'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await api('POST', '/api/auth/pair-child', { code: digits })
    await refresh()
    router.push('/kid/home')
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
              <BaseIcon name="smartphone" class="size-6" />
            </span>
            <h1 class="text-2xl font-bold">孩子设备加入</h1>
          </div>
          <p class="mt-1 text-sm text-base-content/60">输入家长提供的 6 位配对码即可长期使用</p>
        </div>

        <div v-if="me" class="alert alert-warning py-2.5 text-sm">
          <span>
            当前设备已登录为「{{ me.displayName }}」，继续绑定将切换为新的孩子独立设备。
            <RouterLink :to="homeOf(me.role)" class="link ml-1 font-medium">返回当前首页</RouterLink>
          </span>
        </div>

        <form class="flex flex-col gap-3" @submit.prevent="submit">
          <FormField label="6 位配对码" for-id="join-code">
            <input
              id="join-code"
              v-model="code"
              inputmode="numeric"
              maxlength="8"
              placeholder="123456"
              class="input w-full text-center text-2xl font-bold tracking-[0.25em] tabular-nums max-lg:input-lg"
              autofocus
            />
          </FormField>
          <p class="min-h-5 text-sm text-error" role="alert">{{ error }}</p>
          <button type="submit" class="btn btn-primary btn-block max-lg:btn-lg" :disabled="busy">
            确认加入
          </button>
        </form>

        <p class="text-center text-sm text-base-content/60">
          <RouterLink to="/login" class="link text-brand-ink">改用家庭账号登录</RouterLink>
        </p>
      </div>
    </div>
  </div>
</template>
