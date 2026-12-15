<script setup lang="ts">
import { ref } from 'vue'
import { useInstall } from '../../composables/useInstall'
import BaseIcon from './BaseIcon.vue'
import InstallGuideDialog from '../InstallGuideDialog.vue'

defineOptions({ inheritAttrs: false })

withDefaults(defineProps<{ variant?: 'icon' | 'compact' | 'text' }>(), { variant: 'icon' })

const { visible, label, install } = useInstall()

// 每个实例各管各的弹窗（家长端顶栏与侧栏同时挂载，只开被点的那个）
const showGuide = ref(false)

async function onClick(): Promise<void> {
  if ((await install()) === 'guide') showGuide.value = true
}
</script>

<template>
  <template v-if="visible">
    <button
      v-bind="$attrs"
      type="button"
      class="btn btn-ghost"
      :class="{
        'btn-circle min-h-11 min-w-11': variant === 'icon',
        'btn-circle btn-sm': variant === 'compact',
        'btn-sm w-full justify-start gap-2': variant === 'text',
      }"
      :aria-label="label"
      :title="label"
      @click="onClick"
    >
      <BaseIcon name="download" :class="variant === 'icon' ? 'size-5' : 'size-4'" />
      <span v-if="variant === 'text'">{{ label }}</span>
    </button>
    <InstallGuideDialog v-if="showGuide" @close="showGuide = false" />
  </template>
</template>
