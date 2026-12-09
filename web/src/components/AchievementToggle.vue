<script setup lang="ts">
// 「🏆成就」开关按钮：按下 = 只看成就入账行。daisyUI 的 toggle 已被裁掉，用带 aria-pressed 的胶囊按钮。
defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()
const ON =
  'btn-primary border-primary/25 bg-primary/10 text-brand-ink hover:border-primary/25 hover:bg-primary/15 hover:text-brand-ink'
</script>

<template>
  <button
    type="button"
    class="btn rounded-full max-lg:btn-lg"
    :class="modelValue ? ON : 'btn-soft'"
    :aria-pressed="modelValue"
    @click="emit('update:modelValue', !modelValue)"
  >
    🏆成就
  </button>
</template>
