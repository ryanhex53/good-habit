<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, errMsg } from '../../api'
import { useDialogs } from '../../composables/useDialogs'
import { useToast } from '../../composables/useToast'
import EmptyState from '../../components/ui/EmptyState.vue'
import PageHeader from '../../components/ui/PageHeader.vue'
import RowCard from '../../components/ui/RowCard.vue'
import ShowInactiveToggle from '../../components/ShowInactiveToggle.vue'
import type { PetConfig, PrizeAdminView } from '../../types'

const prizes = ref<PrizeAdminView[]>([])
const error = ref('')
const newName = ref('')
const newEmoji = ref('')
// 列表默认只显示启用中的奖品；「显示已停用」按下时只列已停用的
const showInactive = ref(false)
const hasInactive = computed(() => prizes.value.some((pz) => !pz.active))
const visiblePrizes = computed(() =>
  showInactive.value && hasInactive.value
    ? prizes.value.filter((pz) => !pz.active)
    : prizes.value.filter((pz) => pz.active),
)

const singleCost = ref<number | null>(null)
const doubleCost = ref<number | null>(null)

// 宠物定价：四项各 1–999、互不约束（与转盘的单 ≤ 双不同），错误提示放在本区块内。
// v-model.number 在输入框清空时给的是 ''（不是 null），类型里带上它才能判空
const petAdopt = ref<number | '' | null>(null)
const petFeed = ref<number | '' | null>(null)
const petBath = ref<number | '' | null>(null)
const petTreat = ref<number | '' | null>(null)
const petError = ref('')
// 只拦空值；范围校验交给服务端，让它的话（「每项价格需在 1–999 之间」）原样透出
const petIncomplete = computed(() =>
  [petAdopt, petFeed, petBath, petTreat].some((v) => v.value === null || v.value === ''),
)

const dialogs = useDialogs()
const toast = useToast()

async function load() {
  prizes.value = (await api<{ prizes: PrizeAdminView[] }>('GET', '/api/prizes')).prizes
  const cfg = await api<{ singleCost: number; doubleCost: number }>('GET', '/api/wheel-config')
  singleCost.value = cfg.singleCost
  doubleCost.value = cfg.doubleCost
  const pet = await api<PetConfig>('GET', '/api/pet-config')
  petAdopt.value = pet.adopt
  petFeed.value = pet.feed
  petBath.value = pet.bath
  petTreat.value = pet.treat
}

async function create() {
  error.value = ''
  try {
    await api('POST', '/api/prizes', {
      name: newName.value,
      emoji: newEmoji.value || undefined,
    })
    newName.value = ''
    newEmoji.value = ''
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function toggle(pz: PrizeAdminView) {
  try {
    await api('PATCH', `/api/prizes/${pz.id}`, { active: !pz.active })
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function rename(pz: PrizeAdminView) {
  const name = await dialogs.prompt({ title: '修改名称', label: '新名称', value: pz.name })
  if (!name || name.trim() === '') return
  try {
    await api('PATCH', `/api/prizes/${pz.id}`, { name: name.trim() })
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function changeEmoji(pz: PrizeAdminView) {
  const emoji = await dialogs.prompt({
    title: '修改 emoji',
    label: '新 emoji（留空使用 🎁）',
    value: pz.emoji,
    allowEmpty: true,
  })
  if (emoji === null) return
  try {
    await api('PATCH', `/api/prizes/${pz.id}`, { emoji: emoji.trim() || '🎁' })
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function saveCost() {
  error.value = ''
  try {
    await api('PUT', '/api/wheel-config', {
      singleCost: singleCost.value,
      doubleCost: doubleCost.value,
    })
    toast.show('定价已更新', 2000)
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function savePetCost() {
  petError.value = ''
  try {
    await api('PUT', '/api/pet-config', {
      adopt: petAdopt.value,
      feed: petFeed.value,
      bath: petBath.value,
      treat: petTreat.value,
    })
    toast.show('宠物定价已更新')
  } catch (e) {
    petError.value = errMsg(e)
  }
}

onMounted(load)
</script>

<template>
  <div>
    <PageHeader title="奖品与定价">
      <template #actions>
        <div v-if="hasInactive" class="flex justify-end">
          <ShowInactiveToggle v-model="showInactive" />
        </div>
      </template>
    </PageHeader>
    <div v-if="error" class="alert alert-error py-2 text-sm" role="alert">{{ error }}</div>

    <div class="surface p-5">
      <div class="flex flex-col gap-3">
        <h3 class="text-base font-semibold">转盘定价</h3>
        <div class="flex flex-wrap items-end gap-3">
          <div>
            <label class="field-label" for="single-cost">单抽</label>
            <input
              id="single-cost"
              v-model.number="singleCost"
              type="number"
              min="1"
              max="999"
              class="input w-24 text-base max-lg:input-lg"
            />
          </div>
          <div>
            <label class="field-label" for="double-cost">保险双抽</label>
            <input
              id="double-cost"
              v-model.number="doubleCost"
              type="number"
              min="1"
              max="999"
              class="input w-24 text-base max-lg:input-lg"
            />
          </div>
          <button
            class="btn btn-primary max-lg:btn-lg"
            :disabled="!singleCost || !doubleCost"
            @click="saveCost"
          >
            保存
          </button>
        </div>
        <p class="text-xs text-base-content/50">约束：1 ≤ 单抽价 ≤ 双抽价 ≤ 999</p>
      </div>
    </div>

    <div class="surface mt-6 p-5">
      <div class="flex flex-col gap-3">
        <h3 class="text-base font-semibold">宠物定价</h3>
        <!-- 手机上四项排成 2×2（一行四项会挤成 3+1），sm 起与转盘定价同款一行到底 -->
        <div class="grid grid-cols-2 gap-3 sm:flex sm:flex-wrap sm:items-end">
          <div>
            <label class="field-label" for="pet-adopt-cost">领养</label>
            <input
              id="pet-adopt-cost"
              v-model.number="petAdopt"
              type="number"
              min="1"
              max="999"
              class="input w-24 text-base max-lg:input-lg"
            />
          </div>
          <div>
            <label class="field-label" for="pet-feed-cost">投喂</label>
            <input
              id="pet-feed-cost"
              v-model.number="petFeed"
              type="number"
              min="1"
              max="999"
              class="input w-24 text-base max-lg:input-lg"
            />
          </div>
          <div>
            <label class="field-label" for="pet-bath-cost">洗澡</label>
            <input
              id="pet-bath-cost"
              v-model.number="petBath"
              type="number"
              min="1"
              max="999"
              class="input w-24 text-base max-lg:input-lg"
            />
          </div>
          <div>
            <label class="field-label" for="pet-treat-cost">治疗</label>
            <input
              id="pet-treat-cost"
              v-model.number="petTreat"
              type="number"
              min="1"
              max="999"
              class="input w-24 text-base max-lg:input-lg"
            />
          </div>
          <button
            class="btn btn-primary justify-self-start max-lg:btn-lg"
            :disabled="petIncomplete"
            @click="savePetCost"
          >
            保存
          </button>
        </div>
        <div v-if="petError" class="alert alert-error py-2 text-sm" role="alert">{{ petError }}</div>
        <p class="text-xs text-base-content/50">每项 1–999 分</p>
      </div>
    </div>

    <div class="surface mt-6 p-5">
      <div class="flex flex-col gap-3">
        <h3 class="text-base font-semibold">添加奖品</h3>
        <!-- 手机上竖向堆叠（join-vertical），lg 起横向拼接 -->
        <div class="join w-full max-lg:join-vertical">
          <input
            v-model="newEmoji"
            class="input join-item w-full text-base max-lg:input-lg lg:w-24"
            placeholder="emoji 🎁"
          />
          <input
            v-model="newName"
            class="input join-item w-full text-base max-lg:input-lg lg:w-auto lg:min-w-36 lg:flex-1"
            placeholder="奖品名，如：水果糖1颗"
          />
          <button
            class="btn btn-primary join-item max-lg:btn-lg"
            :disabled="!newName"
            @click="create"
          >
            添加
          </button>
        </div>
      </div>
    </div>

    <div class="mt-6 flex flex-col gap-3">
      <RowCard v-for="pz in visiblePrizes" :key="pz.id" :class="!pz.active ? 'opacity-60' : ''">
        <p class="flex items-center gap-2">
          <span class="text-2xl">{{ pz.emoji }}</span>
          <span class="font-medium">{{ pz.name }}</span>
        </p>
        <template #actions>
          <button class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm" @click="rename(pz)">改名</button>
          <button class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm" @click="changeEmoji(pz)">
            改 emoji
          </button>
          <button class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm" @click="toggle(pz)">
            {{ pz.active ? '停用' : '启用' }}
          </button>
        </template>
      </RowCard>
    </div>
    <EmptyState
      v-if="visiblePrizes.length === 0"
      :text="
        prizes.length === 0
          ? '转盘还没有奖品'
          : showInactive && hasInactive
            ? '没有已停用的奖品'
            : '没有启用中的奖品'
      "
      :sub="prizes.length === 0 ? '可添加：水果糖 / 巧克力 / 自选零食之类的小奖品' : ''"
    />
  </div>
</template>
