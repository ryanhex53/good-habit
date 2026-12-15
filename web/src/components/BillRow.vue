<script setup lang="ts">
import { computed } from 'vue'
import { fmtTime, type LedgerRow } from '../types'
import { PET_ACTION_LABEL } from './pet/catalog'

// showChild：家长端「全部孩子」视图下，在「当时」前标注孩子名字；孩子端只看自己，不传。
const props = defineProps<{ row: LedgerRow; showChild?: boolean }>()

const icon = computed(() =>
  props.row.kind === 'earn'
    ? '⭐'
    : props.row.kind === 'draw'
      ? '🎡'
      : props.row.kind === 'pet'
        ? '🐾'
        : props.row.kind === 'achievement'
          ? '🏆'
          : '✏️',
)
const reason = computed(() => {
  if (props.row.kind === 'earn') return props.row.itemTitle
  if (props.row.kind === 'draw') {
    return `${props.row.prizeName}${props.row.mode === 'double' ? '（保险抽）' : ''}`
  }
  // 宠物行：动作名（领养宠物 / 投喂 / 洗澡 / 治疗）· 宠物名
  if (props.row.kind === 'pet') {
    return `${PET_ACTION_LABEL[props.row.petAction] ?? '宠物'} · ${props.row.note}`
  }
  // 🏆 行：note = 达成成就「{标题}」
  if (props.row.kind === 'achievement') return props.row.note
  return props.row.note || '手动调整'
})
// 静态颜色映射（earn/achievement=绿，draw/adjust/pet=品牌橙，与原实现一致；小字用 brand-ink 保证对比度）
const deltaClass: Record<string, string> = {
  earn: 'text-success',
  draw: 'text-brand-ink',
  adjust: 'text-brand-ink',
  pet: 'text-brand-ink',
  achievement: 'text-success',
}
const metaLine = computed(() =>
  [fmtTime(props.row.createdAt), props.row.actorName, props.row.device].filter(Boolean).join(' · '),
)
</script>

<template>
  <div class="surface">
    <div class="flex items-center gap-3 px-5 py-3.5">
      <span class="shrink-0 text-xl">{{ icon }}</span>
      <div class="min-w-0 flex-1">
        <p class="truncate text-base font-medium">{{ reason }}</p>
        <p class="text-xs text-base-content/60">{{ metaLine }}</p>
      </div>
      <div class="shrink-0 text-right">
        <p class="text-lg font-semibold tabular-nums" :class="deltaClass[row.kind]">
          {{ row.delta > 0 ? '+' : '' }}{{ row.delta }}
        </p>
        <p class="text-xs text-base-content/60">
          <template v-if="showChild && row.childName">{{ row.childName + ' · ' }}</template>当时 {{ row.balanceAfter }}
        </p>
      </div>
    </div>
  </div>
</template>
