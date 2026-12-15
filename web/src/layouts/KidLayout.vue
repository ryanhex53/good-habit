<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useSession } from '../session'
import { useDialogs } from '../composables/useDialogs'
import BaseIcon from '../components/ui/BaseIcon.vue'
import ThemeToggle from '../components/ui/ThemeToggle.vue'
import InstallButton from '../components/ui/InstallButton.vue'
import ExitKidDialog from '../components/ExitKidDialog.vue'

const router = useRouter()
const route = useRoute()
const { me, logout } = useSession()
const dialogs = useDialogs()

const showExitDialog = ref(false)
const hasSiblings = computed(() => (me.value?.siblings?.length ?? 0) > 1)

const links = [
  { to: '/kid/home', label: '首页', icon: 'home' },
  { to: '/kid/pet', label: '宠物', icon: 'paw' },
  { to: '/kid/wheel', label: '转盘', icon: 'wheel' },
  { to: '/kid/bills', label: '账单', icon: 'receipt' },
]

function isActive(to: string): boolean {
  return route.path === to
}

async function doLogout() {
  const ok = await dialogs.confirm({
    title: '退出登录',
    message: '确定退出这台设备的孩子账号吗？退出后需要家长重新配对或输入密码才能进入。',
    confirmText: '退出登录',
    tone: 'error',
  })
  if (!ok) return
  await logout()
  router.push('/login')
}
</script>

<template>
  <div class="min-h-dvh bg-base-200">
    <!-- 顶栏：昵称 + 主题切换 + 共享设备返回家长 / 独立设备登出（触控目标 ≥44px） -->
    <header class="navbar min-h-14 bg-base-100 px-3 pt-[env(safe-area-inset-top)]">
      <div class="flex-1 truncate text-lg font-semibold">{{ me?.displayName }}</div>
      <div class="flex items-center gap-1">
        <InstallButton />
        <ThemeToggle />
        <button
          v-if="me?.canReturnToParent"
          type="button"
          class="btn btn-soft btn-sm min-h-10 gap-1.5 rounded-full px-3"
          @click="showExitDialog = true"
        >
          <BaseIcon name="lock" class="size-4" />
          <span>{{ hasSiblings ? '切换 / 家长' : '返回家长' }}</span>
        </button>
        <button
          v-else
          type="button"
          class="btn btn-ghost max-lg:btn-circle min-h-11 min-w-11 gap-2"
          aria-label="退出登录"
          @click="doLogout"
        >
          <BaseIcon name="log-out" class="size-5" />
          <span class="hidden lg:inline">退出</span>
        </button>
      </div>
    </header>

    <!-- 桌面页签（≥1024px） -->
    <nav class="hidden justify-center px-4 pt-4 lg:flex">
      <div class="tabs tabs-box">
        <RouterLink
          v-for="l in links"
          :key="l.to"
          :to="l.to"
          class="tab min-h-11 gap-2"
          :class="isActive(l.to) ? 'tab-active font-semibold text-brand-ink' : ''"
          :aria-current="isActive(l.to) ? 'page' : undefined"
        >
          <BaseIcon :name="l.icon" class="size-4" />
          {{ l.label }}
        </RouterLink>
      </div>
    </nav>

    <main
      class="mx-auto w-full max-w-2xl px-4 pt-6 pb-[calc(env(safe-area-inset-bottom)+5.5rem)] lg:px-6 lg:pt-8 lg:pb-16"
    >
      <RouterView v-slot="{ Component }">
        <Transition name="page" mode="out-in" appear>
          <component :is="Component" :key="me?.id" />
        </Transition>
      </RouterView>
    </main>

    <!-- 手机底部 Tab 栏（不用 daisyUI dock：小屏会隐藏文字标签）；当前页图标坐在一枚浅橙胶囊里 -->
    <nav
      class="fixed inset-x-0 bottom-0 z-10 border-t border-base-300 bg-base-100 pb-[env(safe-area-inset-bottom)] lg:hidden"
    >
      <div class="mx-auto grid max-w-2xl grid-cols-4">
        <RouterLink
          v-for="l in links"
          :key="l.to"
          :to="l.to"
          class="flex min-h-14 flex-col items-center justify-center gap-0.5"
          :class="isActive(l.to) ? '' : 'text-base-content/60'"
          :aria-current="isActive(l.to) ? 'page' : undefined"
        >
          <span
            class="flex h-7 w-12 items-center justify-center"
            :class="isActive(l.to) ? 'rounded-full bg-primary/12' : ''"
          >
            <BaseIcon :name="l.icon" class="size-5" :class="isActive(l.to) ? 'text-brand-ink' : ''" />
          </span>
          <span class="text-xs" :class="isActive(l.to) ? 'font-semibold text-brand-ink' : 'font-medium'">
            {{ l.label }}
          </span>
        </RouterLink>
      </div>
    </nav>

    <ExitKidDialog v-if="showExitDialog" @close="showExitDialog = false" />
  </div>
</template>
