<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api, errMsg } from '../api'
import { useSession, type Me } from '../session'
import BaseDialog from './ui/BaseDialog.vue'
import BaseIcon from './ui/BaseIcon.vue'

const emit = defineEmits<{ (e: 'close'): void }>()

const router = useRouter()
const { me, setMe } = useSession()

// 0 = 返回家长端；>0 = 直接切换至对应兄弟姐妹
const targetChildId = ref(0)
const usePassword = ref(false)
const pin = ref('')
const password = ref('')
const busy = ref(false)
const error = ref('')

const siblings = computed(() => (me.value?.siblings ?? []).filter((s) => s.id !== me.value?.id))
const needVerify = computed(() => me.value?.hasParentPin ?? false)

async function submit() {
  if (busy.value) return
  if (needVerify.value) {
    if (!usePassword.value && pin.value.trim().length < 4) {
      error.value = '请输入 4–6 位家长 PIN 码'
      return
    }
    if (usePassword.value && password.value === '') {
      error.value = '请输入家长登录密码'
      return
    }
  }
  busy.value = true
  error.value = ''
  try {
    const res = await api<{ user: Me }>('POST', '/api/auth/exit-kid', {
      pin: usePassword.value ? '' : pin.value.trim(),
      password: usePassword.value ? password.value : '',
      childId: targetChildId.value || undefined,
    })
    setMe(res.user)
    emit('close')
    if (res.user.role === 'parent') {
      router.push('/parent/overview')
    } else {
      router.replace('/kid/home')
    }
  } catch (e) {
    error.value = errMsg(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog label="切换成员或返回家长端" @close="emit('close')">
    <div class="flex items-center gap-2">
      <span class="inline-flex size-8 items-center justify-center rounded-lg bg-primary/12 text-brand-ink">
        <BaseIcon name="lock" class="size-4" />
      </span>
      <h3 class="text-lg font-semibold">切换成员 / 返回家长端</h3>
    </div>

    <div class="mt-4 flex flex-col gap-3">
      <div>
        <p class="mb-1.5 text-xs font-medium text-base-content/60">切换到</p>
        <div class="flex flex-wrap gap-2">
          <button
            type="button"
            class="btn btn-sm rounded-full"
            :class="targetChildId === 0 ? 'btn-primary' : 'btn-ghost bg-base-200'"
            @click="targetChildId = 0"
          >
            家长管理端
          </button>
          <button
            v-for="s in siblings"
            :key="s.id"
            type="button"
            class="btn btn-sm rounded-full"
            :class="targetChildId === s.id ? 'btn-primary' : 'btn-ghost bg-base-200'"
            @click="targetChildId = s.id"
          >
            {{ s.displayName }}
          </button>
        </div>
      </div>

      <form class="flex flex-col gap-2" @submit.prevent="submit">
        <template v-if="needVerify">
          <template v-if="!usePassword">
            <label for="exit-pin" class="text-sm font-medium">家长 PIN 码</label>
            <input
              id="exit-pin"
              v-model="pin"
              type="password"
              inputmode="numeric"
              maxlength="6"
              placeholder="输入 4–6 位数字 PIN"
              class="input w-full text-center text-xl tracking-[0.35em] tabular-nums max-lg:input-lg"
              autofocus
            />
            <button
              type="button"
              class="btn btn-ghost btn-xs self-start px-0 text-base-content/60"
              @click="usePassword = true; error = ''"
            >
              忘记 PIN？改用家长登录密码验证
            </button>
          </template>
          <template v-else>
            <label for="exit-pw" class="text-sm font-medium">家长登录密码</label>
            <input
              id="exit-pw"
              v-model="password"
              type="password"
              autocomplete="current-password"
              placeholder="输入当前家长账号密码"
              class="input w-full text-base max-lg:input-lg"
              autofocus
            />
            <button
              type="button"
              class="btn btn-ghost btn-xs self-start px-0 text-base-content/60"
              @click="usePassword = false; error = ''"
            >
              改回用家长 PIN 码
            </button>
          </template>
        </template>
        <p v-else class="text-sm text-base-content/65">
          当前家庭尚未设置家长 PIN，点击确认即可直接切换。
        </p>

        <p v-if="error" class="text-sm text-error" role="alert">{{ error }}</p>

        <div class="modal-action">
          <button type="button" class="btn btn-ghost" @click="emit('close')">取消</button>
          <button type="submit" class="btn btn-primary" :disabled="busy">确认切换</button>
        </div>
      </form>
    </div>
  </BaseDialog>
</template>
