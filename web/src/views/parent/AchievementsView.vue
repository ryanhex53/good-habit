<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { api, errMsg } from '../../api'
import AchievementEditDialog from '../../components/AchievementEditDialog.vue'
import EmptyState from '../../components/ui/EmptyState.vue'
import PageHeader from '../../components/ui/PageHeader.vue'
import RowCard from '../../components/ui/RowCard.vue'
import ShowInactiveToggle from '../../components/ShowInactiveToggle.vue'
import { useAchievementCelebration } from '../../composables/useAchievementCelebration'
import type {
  AchievementChildProgress,
  AchievementConditionType,
  AchievementView,
  AchievementsResp,
  ChildView,
  ItemView,
  SpeciesMeta,
} from '../../types'

// 条件类型目录：key 与后端 internal/httpapi/achievements_handlers.go 逐字一致；unit 用在数值标签里
const CONDITIONS: { key: AchievementConditionType; label: string; unit: string }[] = [
  { key: 'item_count', label: '获得积分项', unit: '次' },
  { key: 'adult_pets', label: '成年宠物', unit: '只' },
  { key: 'adopted_pets', label: '领养宠物', unit: '只' },
  { key: 'total_earn_points', label: '累计得分', unit: '分' },
  { key: 'collection_adult', label: '集齐图鉴（养到成年）', unit: '种' },
  { key: 'collection_adopted', label: '集齐图鉴（领养到即算）', unit: '种' },
  { key: 'species_collection_adult', label: '集齐多个物种（养到成年）', unit: '个物种' },
  { key: 'species_collection_adopted', label: '集齐多个物种（领养到即算）', unit: '个物种' },
]

const achievements = ref<AchievementView[]>([])
const species = ref<SpeciesMeta[]>([])
const items = ref<ItemView[]>([])
const children = ref<ChildView[]>([])
const error = ref('')
// 编辑弹窗的目标成就；非空时挂载弹窗，关闭即置回 null
const editing = ref<AchievementView | null>(null)
// 列表默认只显示启用中的成就；有已停用项时才给「显示已停用」开关
const showInactive = ref(false)
const hasInactive = computed(() => achievements.value.some((a) => !a.active))
const visibleAchievements = computed(() =>
  showInactive.value && hasInactive.value
    ? achievements.value.filter((a) => !a.active)
    : achievements.value.filter((a) => a.active),
)

// 「预览庆祝效果」：家长页自己排一条假成就，只演示弹窗 + 礼花，不结算、不发分
const { enqueue: enqueueCelebration } = useAchievementCelebration()
function previewCelebration(): void {
  enqueueCelebration([
    {
      achievementId: 0,
      title: '刷牙小达人',
      rewardPoints: 20,
      achievedAt: Date.now(),
      summary: '累计获得「刷牙」10 次',
    },
  ])
}

// 添加表单：数字输入一律 number | '' | null（v-model.number 清空时给的是 ''，不是 null）
const newTitle = ref('')
const newType = ref<AchievementConditionType | ''>('')
const newValue = ref<number | '' | null>(null)
const newItemId = ref<number | ''>('')
const newSpecies = ref('')
const newReward = ref<number | '' | null>(null)

// 换条件类型 / 目标物种就清空 N：上限跟着变（物种数 4、各物种图鉴 3/15），旧值常常越界，
// 不解释的话「添加」只是变灰，让人以为坏了
watch([newType, newSpecies], () => {
  newValue.value = null
})

const isCollection = computed(
  () => newType.value === 'collection_adult' || newType.value === 'collection_adopted',
)
const isSpeciesCount = computed(
  () => newType.value === 'species_collection_adult' || newType.value === 'species_collection_adopted',
)
const unit = computed(() => CONDITIONS.find((c) => c.key === newType.value)?.unit ?? '')
// 数值标签：未选类型时还没有单位可带
const valueLabel = computed(() => (unit.value ? `数值（${unit.value}）` : '数值'))
// N 上限：收集类取所选物种的图鉴格数，其余 1,000,000（与服务端一致）
const maxValue = computed(() => {
  if (isSpeciesCount.value) return species.value.length
  if (!isCollection.value) return 1_000_000
  return species.value.find((sp) => sp.key === newSpecies.value)?.total ?? 0
})
// 积分项下拉只列启用中的项（接口含停用项）
const activeItems = computed(() => items.value.filter((it) => it.active))

// canAdd 镜像服务端校验；服务端的错误仍会在 create() 里透出
const canAdd = computed(() => {
  if (newType.value === '') return false
  if (newTitle.value.trim() === '') return false
  const n = newValue.value
  if (typeof n !== 'number' || !Number.isInteger(n) || n < 1 || n > maxValue.value) return false
  if (newType.value === 'item_count' && typeof newItemId.value !== 'number') return false
  if (isCollection.value && newSpecies.value === '') return false
  const r = newReward.value
  return typeof r === 'number' && Number.isInteger(r) && r >= 1 && r <= 100000
})

async function load() {
  const [resp, kids, list] = await Promise.all([
    api<AchievementsResp>('GET', '/api/achievements'),
    api<{ children: ChildView[] }>('GET', '/api/children'),
    api<{ items: ItemView[] }>('GET', '/api/reward-items'),
  ])
  achievements.value = resp.achievements
  species.value = resp.species
  children.value = kids.children.filter((c) => c.active)
  items.value = list.items
}

async function create() {
  if (!canAdd.value) return
  error.value = ''
  try {
    await api('POST', '/api/achievements', {
      title: newTitle.value,
      conditionType: newType.value,
      conditionValue: newValue.value,
      // 不属于该类型的引用不带上（undefined 在 JSON 里被省略），避免触发类型与引用的互斥校验
      refRewardItemId: newType.value === 'item_count' ? newItemId.value : undefined,
      refSpecies: isCollection.value ? newSpecies.value : undefined,
      rewardPoints: newReward.value,
    })
    newTitle.value = ''
    newType.value = ''
    newValue.value = null
    newItemId.value = ''
    newSpecies.value = ''
    newReward.value = null
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function toggle(a: AchievementView) {
  try {
    await api('PATCH', `/api/achievements/${a.id}`, { active: !a.active })
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

// 编辑弹窗保存成功：关弹窗并刷新列表
function onSaved(): void {
  editing.value = null
  load()
}

// 已达成 ✅昵称 日期；范围外且无历史 不适用；其余 昵称 进度；已达标未结算加 ·待结算
function chipText(a: AchievementView, c: AchievementChildProgress): string {
  const name = children.value.find((x) => x.id === c.childId)?.displayName ?? ''
  if (c.achievedAt !== null) {
    const d = new Date(c.achievedAt)
    return `✅${name} ${d.getMonth() + 1}月${d.getDate()}日`
  }
  if (!c.applicable && c.progress === 0) return `${name} 不适用`
  const progress = a.conditionType.startsWith('species_collection_')
    ? `已集齐 ${c.progress}/${a.conditionValue} 个物种`
    : a.conditionType.startsWith('collection_')
      ? `已集齐 ${c.progress}/${a.conditionValue} 种`
      : `${c.progress}/${a.conditionValue}`
  return c.progress >= a.conditionValue ? `${name} ${progress} ·待结算` : `${name} ${progress}`
}

onMounted(load)
</script>

<template>
  <div>
    <PageHeader title="成就">
      <template #actions>
        <button
          class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
          @click="previewCelebration"
        >
          预览庆祝效果
        </button>
        <div v-if="hasInactive" class="flex justify-end">
          <ShowInactiveToggle v-model="showInactive" />
        </div>
      </template>
    </PageHeader>
    <div v-if="error" class="alert alert-error py-2 text-sm" role="alert">{{ error }}</div>

    <div class="surface p-5">
      <div class="flex flex-col gap-3">
        <h3 class="text-base font-semibold">添加成就</h3>
        <!-- 手机上一项一行，sm 起横向拼接（照 PrizesView 定价卡的折行方式） -->
        <div class="flex flex-wrap items-end gap-3">
          <div class="min-w-0 flex-1 basis-full sm:max-w-64 sm:basis-auto lg:min-w-48">
            <label class="field-label" for="new-ach-title">名称</label>
            <input
              id="new-ach-title"
              v-model="newTitle"
              class="input w-full text-base max-lg:input-lg"
              placeholder="成就名称，如：刷牙小达人"
            />
          </div>
          <div class="w-full sm:w-56">
            <label class="field-label" for="new-ach-type">条件类型</label>
            <select id="new-ach-type" v-model="newType" class="select w-full text-base max-lg:select-lg">
              <option value="" disabled>请选择</option>
              <option v-for="c in CONDITIONS" :key="c.key" :value="c.key">{{ c.label }}</option>
            </select>
          </div>
          <div>
            <!-- 上限提示放进标签行：若放输入框下方，这一列会比别的列高，items-end 会把整列顶上去 -->
            <label class="field-label" for="new-ach-value"
              >{{ valueLabel
              }}<span v-if="(isCollection || isSpeciesCount) && maxValue > 0" class="ml-1.5 font-normal text-base-content/50"
                >最多 {{ maxValue }}</span
              ></label
            >
            <div class="flex items-center gap-2">
              <input
                id="new-ach-value"
                v-model.number="newValue"
                type="number"
                min="1"
                :max="maxValue"
                class="input w-28 text-base max-lg:input-lg"
              />
              <!-- 收集类：一键填满图鉴格数（还没选物种时没有上限可填） -->
              <button
                v-if="(isCollection || isSpeciesCount) && maxValue > 0"
                type="button"
                class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
                @click="newValue = maxValue"
              >
                全部
              </button>
            </div>
          </div>
          <div v-if="newType === 'item_count'" class="w-full sm:w-56">
            <label class="field-label" for="new-ach-item">目标积分项</label>
            <select id="new-ach-item" v-model="newItemId" class="select w-full text-base max-lg:select-lg">
              <option value="" disabled>请选择</option>
              <option v-for="it in activeItems" :key="it.id" :value="it.id">{{ it.title }}</option>
            </select>
          </div>
          <div v-if="isCollection" class="w-full sm:w-40">
            <label class="field-label" for="new-ach-species">目标物种</label>
            <select id="new-ach-species" v-model="newSpecies" class="select w-full text-base max-lg:select-lg">
              <option value="" disabled>请选择</option>
              <option v-for="sp in species" :key="sp.key" :value="sp.key">{{ sp.name }}</option>
            </select>
          </div>
          <div>
            <label class="field-label" for="new-ach-reward">奖励积分</label>
            <input
              id="new-ach-reward"
              v-model.number="newReward"
              type="number"
              min="1"
              max="100000"
              class="input w-28 text-base max-lg:input-lg"
              placeholder="奖励积分"
            />
          </div>
          <button class="btn btn-primary max-lg:btn-lg max-lg:w-full" :disabled="!canAdd" @click="create">
            添加
          </button>
        </div>
        <p class="text-xs text-base-content/50">达成条件创建后不能修改；要换条件请新建一个成就</p>
      </div>
    </div>

    <div class="mt-6 flex flex-col gap-3">
      <RowCard v-for="a in visibleAchievements" :key="a.id" :class="!a.active ? 'opacity-60' : ''">
        <div class="flex flex-col gap-2">
          <p class="flex flex-wrap items-center gap-2">
            <span class="font-medium">{{ a.title }}</span>
            <em class="badge badge-soft not-italic">+{{ a.rewardPoints }} 分</em>
          </p>
          <p class="text-xs text-base-content/50">{{ a.summary }}</p>
          <p v-if="a.children.length > 0" class="flex flex-wrap gap-1.5">
            <span v-for="c in a.children" :key="c.childId" class="status-chip">{{ chipText(a, c) }}</span>
          </p>
        </div>
        <template #actions>
          <button
            class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
            @click="editing = a"
          >
            编辑
          </button>
          <button
            class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
            @click="toggle(a)"
          >
            {{ a.active ? '停用' : '启用' }}
          </button>
        </template>
      </RowCard>
    </div>
    <EmptyState
      v-if="visibleAchievements.length === 0"
      :text="
        achievements.length === 0
          ? '还没有成就'
          : showInactive && hasInactive
            ? '没有已停用的成就'
            : '没有启用中的成就'
      "
    />

    <AchievementEditDialog
      v-if="editing"
      :achievement="editing"
      :species="species"
      @close="editing = null"
      @saved="onSaved"
    />
  </div>
</template>
