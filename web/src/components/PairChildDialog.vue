<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, errMsg } from '../api'
import { useToast } from '../composables/useToast'
import type { PairCodeResp } from '../types'
import BaseDialog from './ui/BaseDialog.vue'
import BaseIcon from './ui/BaseIcon.vue'
import QrCode from './ui/QrCode.vue'

const props = defineProps<{
  child: { id: number; displayName: string }
}>()
const emit = defineEmits<{ (e: 'close'): void }>()

const toast = useToast()
const code = ref('')
const expiresAt = ref(0)
const nowMs = ref(Date.now())
const busy = ref(false)
const error = ref('')
let timer: number | undefined

const formattedCode = computed(() =>
  code.value.length === 6 ? `${code.value.slice(0, 3)} ${code.value.slice(3)}` : code.value,
)
const joinUrl = computed(() =>
  code.value ? `${location.origin}/join?code=${encodeURIComponent(code.value)}` : '',
)
const remainSec = computed(() => Math.max(0, Math.floor((expiresAt.value - nowMs.value) / 1000)))
const remainText = computed(() => {
  const s = remainSec.value
  if (s <= 0) return '已过期，请点击重新生成'
  const m = Math.floor(s / 60)
  const r = s % 60
  return `剩余 ${m} 分 ${String(r).padStart(2, '0')} 秒`
})

async function generate() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const res = await api<PairCodeResp>('POST', `/api/children/${props.child.id}/pair-code`)
    code.value = res.code
    expiresAt.value = res.expiresAt
    nowMs.value = Date.now()
  } catch (e) {
    error.value = errMsg(e)
  } finally {
    busy.value = false
  }
}

async function copyLink() {
  if (!joinUrl.value) return
  try {
    await navigator.clipboard.writeText(joinUrl.value)
    toast.show('已复制配对链接', 2000)
  } catch {
    toast.show(`配对码：${code.value}`, 2500)
  }
}

onMounted(() => {
  generate()
  timer = window.setInterval(() => {
    nowMs.value = Date.now()
  }, 1000)
})

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})
</script>

<template>
  <BaseDialog :label="`配对 ${child.displayName} 的设备`" @close="emit('close')">
    <h3 class="text-lg font-semibold">绑定「{{ child.displayName }}」的独立设备</h3>
    <p class="mt-1 text-sm text-base-content/65">
      用孩子的平板或手机扫码，或在登录页切到「孩子设备加入」输入下方 6 位数字。
    </p>

    <div v-if="error" class="alert alert-error mt-4 py-2 text-sm">{{ error }}</div>

    <div v-else class="mt-5 flex flex-col items-center gap-3">
      <QrCode v-if="joinUrl" :value="joinUrl" :size="176" :alt="`${child.displayName} 设备配对二维码`" />
      <div v-else class="skeleton size-48 rounded-2xl"></div>

      <div class="text-center">
        <p class="font-mono text-3xl font-bold tracking-[0.2em] tabular-nums">
          {{ formattedCode || '--- ---' }}
        </p>
        <p class="mt-1 text-xs" :class="remainSec <= 0 ? 'text-error' : 'text-base-content/55'">
          {{ code ? remainText : '正在生成…' }}
        </p>
      </div>
    </div>

    <div class="modal-action flex-wrap gap-2">
      <button type="button" class="btn btn-soft btn-sm gap-1.5" :disabled="!joinUrl" @click="copyLink">
        <BaseIcon name="copy" class="size-4" />
        复制链接
      </button>
      <button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="generate">
        重新生成
      </button>
      <button type="button" class="btn btn-primary btn-sm ml-auto" @click="emit('close')">完成</button>
    </div>
  </BaseDialog>
</template>
