<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errMsg } from '../../api'
import { useDialogs } from '../../composables/useDialogs'
import { useEnterKid } from '../../composables/useEnterKid'
import { useToast } from '../../composables/useToast'
import BaseIcon from '../../components/ui/BaseIcon.vue'
import PageHeader from '../../components/ui/PageHeader.vue'
import RowCard from '../../components/ui/RowCard.vue'
import PairChildDialog from '../../components/PairChildDialog.vue'
import type { ChildView } from '../../types'

const children = ref<ChildView[]>([])
const error = ref('')
const newDisp = ref('')
const pairTarget = ref<ChildView | null>(null)

const dialogs = useDialogs()
const toast = useToast()
const { enterKid } = useEnterKid()

async function load() {
  children.value = (await api<{ children: ChildView[] }>('GET', '/api/children')).children
}

async function create() {
  const name = newDisp.value.trim()
  if (!name) return
  error.value = ''
  try {
    await api('POST', '/api/children', { displayName: name })
    toast.show(`已添加 ${name}`, 2200)
    newDisp.value = ''
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function rename(c: ChildView) {
  const name = await dialogs.prompt({ title: '修改昵称', label: '新昵称', value: c.displayName })
  if (!name || name.trim() === '') return
  try {
    await api('PATCH', `/api/children/${c.id}`, { displayName: name.trim() })
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function resetPw(c: ChildView) {
  const pw = await dialogs.prompt({
    title: '重置旧账号密码',
    label: `给 ${c.displayName}（${c.username}）设新密码（至少 8 位）`,
    type: 'password',
    autocomplete: 'new-password',
  })
  if (!pw) return
  try {
    await api('PATCH', `/api/children/${c.id}`, { password: pw })
    toast.show(`${c.displayName} 的密码已重置`, 2200)
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function clearPw(c: ChildView) {
  const ok = await dialogs.confirm({
    title: '移除密码登录',
    message: `移除后，${c.displayName} 将不能再通过用户名和密码登录，后续统一使用「进入孩子端」或设备配对码。已配对设备不受影响。`,
    confirmText: '确认移除',
    tone: 'error',
  })
  if (!ok) return
  try {
    await api('PATCH', `/api/children/${c.id}`, { clearPassword: true })
    toast.show(`已移除 ${c.displayName} 的密码`, 2200)
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

async function toggleActive(c: ChildView) {
  const to = !c.active
  const verb = to ? '恢复' : '停用'
  const ok = await dialogs.confirm({
    title: `${verb} ${c.displayName}`,
    message: `确定${verb} ${c.displayName} 吗？${to === false ? '停用后其已登录设备会话立即失效。' : ''}`,
    confirmText: verb,
    tone: to ? 'primary' : 'error',
  })
  if (!ok) return
  try {
    await api('PATCH', `/api/children/${c.id}`, { active: to })
    load()
  } catch (e) {
    error.value = errMsg(e)
  }
}

onMounted(load)
</script>

<template>
  <div>
    <PageHeader title="孩子管理" />
    <div v-if="error" class="alert alert-error py-2 text-sm" role="alert">{{ error }}</div>

    <div class="surface p-5">
      <form class="flex flex-col gap-3" @submit.prevent="create">
        <h3 class="text-base font-semibold">添加孩子</h3>
        <div class="flex flex-col gap-2 sm:flex-row">
          <input
            v-model="newDisp"
            class="input w-full text-base max-lg:input-lg sm:flex-1"
            placeholder="输入孩子昵称（如：小明）"
            maxlength="32"
          />
          <button
            type="submit"
            class="btn btn-primary max-lg:btn-lg sm:min-w-28"
            :disabled="!newDisp.trim()"
          >
            添加孩子
          </button>
        </div>
        <p class="text-xs text-base-content/55">
          无需设置用户名和密码：共用手机可点「进入孩子端」，独立平板可用「配对设备」扫码绑定。
        </p>
      </form>
    </div>

    <div class="mt-6 flex flex-col gap-3">
      <RowCard v-for="c in children" :key="c.id" :class="!c.active ? 'opacity-60' : ''">
        <p class="font-semibold">
          {{ c.displayName }}
          <em v-if="!c.active" class="badge badge-ghost badge-sm ml-1 not-italic">已停用</em>
        </p>
        <p class="text-xs text-base-content/60">
          {{ c.balance }} 分
          <template v-if="c.deviceCount > 0"> · 已配对 {{ c.deviceCount }} 台设备</template>
          <template v-if="c.hasPassword"> · 旧账号 {{ c.username }}</template>
        </p>
        <template #actions>
          <button
            v-if="c.active"
            type="button"
            class="btn btn-soft btn-primary max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
            @click="enterKid(c.id)"
          >
            进入孩子端
          </button>
          <button
            v-if="c.active"
            type="button"
            class="btn btn-ghost gap-1 max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
            @click="pairTarget = c"
          >
            <BaseIcon name="qr" class="size-4" />
            配对设备
          </button>
          <button
            type="button"
            class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
            @click="rename(c)"
          >
            改名
          </button>
          <template v-if="c.hasPassword">
            <button
              type="button"
              class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
              @click="resetPw(c)"
            >
              重置密码
            </button>
            <button
              type="button"
              class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
              @click="clearPw(c)"
            >
              移除密码
            </button>
          </template>
          <button
            type="button"
            class="btn btn-ghost max-lg:min-h-11 lg:h-8 lg:min-h-8 lg:px-2.5 lg:text-sm"
            @click="toggleActive(c)"
          >
            {{ c.active ? '停用' : '恢复' }}
          </button>
        </template>
      </RowCard>
    </div>

    <PairChildDialog v-if="pairTarget" :child="pairTarget" @close="pairTarget = null; load()" />
  </div>
</template>
