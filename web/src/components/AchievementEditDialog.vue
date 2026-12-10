<script setup lang="ts">
// 「编辑成就」弹窗：只开放名称 / 数值 / 奖励三项——条件类型、目标积分项、目标物种创建后不能修改；
// 自己负责 PATCH、错误就地展示；父组件（AchievementsView）只负责挂载 / 卸载与刷新列表。
import { computed, ref } from 'vue'
import { api, errMsg } from '../api'
import BaseDialog from './ui/BaseDialog.vue'
import type { AchievementView, SpeciesMeta } from '../types'

const props = defineProps<{ achievement: AchievementView; species: SpeciesMeta[] }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'saved'): void }>()

const title = ref(props.achievement.title)
// 数字输入一律 number | '' | null（v-model.number 清空时给的是 ''，不是 null）
const value = ref<number | '' | null>(props.achievement.conditionValue)
const reward = ref<number | '' | null>(props.achievement.rewardPoints)

// N 上限随（不可改的）条件类型而定：收集类取该物种图鉴格数，其余 1,000,000（与服务端一致）
const isCollection = props.achievement.conditionType.startsWith('collection_')
const isSpeciesCount = props.achievement.conditionType.startsWith('species_collection_')
const maxValue = computed(() => {
  if (isSpeciesCount) return props.species.length
  if (!isCollection) return 1_000_000
  return props.species.find((sp) => sp.key === props.achievement.refSpecies)?.total ?? 0
})

// canSave 镜像服务端校验；服务端的错误仍会在 save() 里就地透出
const canSave = computed(() => {
  if (title.value.trim() === '') return false
  const n = value.value
  if (typeof n !== 'number' || !Number.isInteger(n) || n < 1 || n > maxValue.value) return false
  const r = reward.value
  return typeof r === 'number' && Number.isInteger(r) && r >= 1 && r <= 100000
})

const saving = ref(false)
const error = ref('')

async function save(): Promise<void> {
  if (!canSave.value || saving.value) return
  saving.value = true
  error.value = ''
  try {
    await api('PATCH', `/api/achievements/${props.achievement.id}`, {
      title: title.value,
      conditionValue: value.value,
      rewardPoints: reward.value,
    })
    emit('saved')
  } catch (e) {
    error.value = errMsg(e) // 失败不关弹窗，错误就地展示
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseDialog label="编辑成就" @close="!saving && emit('close')">
    <div class="flex flex-col gap-3">
      <h3 class="text-lg font-bold">编辑成就</h3>
      <div>
        <p class="text-sm text-base-content/70">{{ achievement.summary }}</p>
        <p class="mt-1 text-xs text-base-content/50">达成条件创建后不能修改</p>
      </div>
      <div class="flex flex-wrap items-end gap-3">
        <div class="min-w-0 flex-1 sm:max-w-64">
          <label class="field-label" for="edit-ach-title">名称</label>
          <input id="edit-ach-title" v-model="title" class="input w-full text-base" />
        </div>
        <div>
          <!-- 上限提示放进标签行：若放输入框下方，这一列会比别的列高，items-end 会把整列顶上去 -->
          <label class="field-label" for="edit-ach-value"
            >数值<span v-if="(isCollection || isSpeciesCount) && maxValue > 0" class="ml-1.5 font-normal text-base-content/50"
              >最多 {{ maxValue }}</span
            ></label
          >
          <input
            id="edit-ach-value"
            v-model.number="value"
            type="number"
            min="1"
            :max="maxValue"
            class="input w-28 text-base"
          />
        </div>
        <div>
          <label class="field-label" for="edit-ach-reward">奖励积分</label>
          <input
            id="edit-ach-reward"
            v-model.number="reward"
            type="number"
            min="1"
            max="100000"
            class="input w-28 text-base"
          />
        </div>
      </div>
      <div v-if="error" class="alert alert-error py-2 text-sm" role="alert">{{ error }}</div>
      <div class="modal-action">
        <button type="button" class="btn btn-ghost max-lg:btn-lg" :disabled="saving" @click="emit('close')">
          取消
        </button>
        <button
          type="button"
          class="btn btn-primary max-lg:btn-lg"
          :disabled="!canSave || saving"
          @click="save"
        >
          保存
        </button>
      </div>
    </div>
  </BaseDialog>
</template>
