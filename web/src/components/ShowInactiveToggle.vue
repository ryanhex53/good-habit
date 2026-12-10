<script setup lang="ts">
// 「显示已停用」筛选按钮：按下 = 列表里连同已停用的项一起显示（默认只显示启用中的）。
// 无已停用项时由父组件不渲染；样式照 AchievementToggle / ChildScopeChips 的胶囊按钮。
defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()
const ON =
  'btn-primary border-primary/25 bg-primary/10 text-brand-ink hover:border-primary/25 hover:bg-primary/15 hover:text-brand-ink'
</script>

<template>
  <button
    type="button"
    class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
    :class="modelValue ? ON : 'btn-soft'"
    :aria-pressed="modelValue"
    @click="emit('update:modelValue', !modelValue)"
  >
    显示已停用
  </button>
</template>
