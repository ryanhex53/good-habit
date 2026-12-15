<script setup lang="ts">
import { computed } from 'vue'
import { renderSVG } from 'uqr'

const props = withDefaults(
  defineProps<{
    value: string
    size?: number
    alt?: string
  }>(),
  {
    size: 180,
    alt: '二维码',
  },
)

const src = computed(() => {
  if (!props.value) return ''
  const svg = renderSVG(props.value, { border: 2 })
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
})
</script>

<template>
  <div
    class="inline-flex items-center justify-center rounded-2xl bg-white p-2 shadow-sm ring-1 ring-base-300/80"
  >
    <img
      v-if="src"
      :src="src"
      :alt="alt"
      :width="size"
      :height="size"
      class="block select-none"
    />
  </div>
</template>
