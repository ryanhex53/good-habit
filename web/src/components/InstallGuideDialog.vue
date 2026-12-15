<script setup lang="ts">
import { computed } from 'vue'
import { useInstall } from '../composables/useInstall'
import { useToast } from '../composables/useToast'
import BaseDialog from './ui/BaseDialog.vue'
import BaseIcon from './ui/BaseIcon.vue'

const emit = defineEmits<{ (e: 'close'): void }>()

const { detectEnv, wasInstalled } = useInstall()
const toast = useToast()

// 挂载时现场检测（不缓存）
const env = detectEnv()
const installedBefore = wasInstalled()
const insecure = !window.isSecureContext

interface Step {
  text: string
  icon?: string
}

interface Guide {
  title: string
  steps: Step[]
  /** 是否展示「复制链接」 */
  copy: boolean
  note?: string
}

const guide = computed<Guide>(() => {
  const { os, mac, browser } = env
  if (os === 'ios') {
    if (browser === 'safari') {
      return {
        title: '添加到主屏幕',
        copy: false,
        steps: [
          { text: '点击浏览器的「分享」按钮（iPhone 在屏幕底部，iPad 在屏幕顶部）', icon: 'share' },
          { text: '向下滑动，找到并点击「添加到主屏幕」', icon: 'plus-square' },
          { text: '点击右上角的「添加」' },
        ],
      }
    }
    return {
      title: '添加到主屏幕',
      copy: true,
      steps: [
        { text: '点击浏览器的「分享」按钮', icon: 'share' },
        { text: '选择「添加到主屏幕」', icon: 'plus-square' },
        { text: '如果找不到这个选项，请复制链接，用 Safari 浏览器打开后再操作' },
      ],
    }
  }
  if (os === 'android') {
    if (browser === 'chrome' || browser === 'edge') {
      return {
        title: '添加到主屏幕',
        copy: false,
        steps: [
          { text: '点击浏览器右上角的菜单', icon: 'dots-v' },
          { text: '选择「添加到主屏幕」或「安装应用」' },
          { text: '在弹出的提示里确认「添加」/「安装」' },
        ],
      }
    }
    if (browser === 'samsung') {
      return {
        title: '添加到主屏幕',
        copy: false,
        steps: [
          { text: '点击屏幕底部的菜单（三条横线）' },
          { text: '选择「添加页面至」' },
          { text: '选择「主屏幕」并确认' },
        ],
      }
    }
    return {
      title: '添加到桌面',
      copy: true,
      steps: [
        { text: '打开浏览器菜单（通常是右上角或底部的三点 / 三条横线）', icon: 'dots-v' },
        { text: '找到「添加到桌面」「添加到主屏幕」或「发送到桌面」' },
        { text: '如果桌面上没有出现图标，请到系统设置里给这个浏览器开启「桌面快捷方式」权限' },
        { text: '推荐使用 Chrome 或 Edge 浏览器，体验更好' },
      ],
    }
  }
  // 桌面
  if (browser === 'chrome') {
    return {
      title: '安装应用',
      copy: false,
      steps: [
        { text: '点击地址栏右侧的「安装」图标', icon: 'download' },
        { text: '没有看到的话：点击右上角菜单', icon: 'dots-v' },
        { text: '选择「投放、保存和分享」→「将网页作为应用安装」' },
      ],
    }
  }
  if (browser === 'edge') {
    return {
      title: '安装应用',
      copy: false,
      steps: [
        { text: '点击地址栏右侧的「安装」图标', icon: 'download' },
        { text: '没有看到的话：点击右上角菜单', icon: 'dots-h' },
        { text: '选择「应用」→「将此站点作为应用安装」' },
      ],
    }
  }
  if (browser === 'safari' && mac) {
    return {
      title: '添加到程序坞',
      copy: false,
      steps: [
        { text: '点击屏幕顶部菜单栏的「文件」' },
        { text: '选择「添加到程序坞」' },
        { text: '需要 macOS Sonoma 及以上版本' },
      ],
    }
  }
  return {
    title: '当前浏览器不支持安装',
    copy: true,
    steps: [
      { text: '这个浏览器不支持把网页安装成应用' },
      { text: '建议复制链接，用 Chrome 或 Edge 浏览器打开后再安装' },
      { text: `也可以按 ${mac ? '⌘' : 'Ctrl'}+D 把网页加入收藏夹` },
    ],
  }
})

const isIos = env.os === 'ios'

async function copyLink(): Promise<void> {
  const url = `${location.origin}/`
  try {
    await navigator.clipboard.writeText(url)
  } catch {
    // 非安全上下文 / 微信等 WebView 无剪贴板 API：退回 execCommand
    const ta = document.createElement('textarea')
    ta.value = url
    ta.setAttribute('readonly', '')
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    try {
      document.execCommand('copy')
    } catch {
      /* 忽略 */
    }
    document.body.removeChild(ta)
  }
  toast.show('链接已复制')
}
</script>

<template>
  <!-- 微信 / QQ 等内置浏览器：全屏遮罩，箭头指向右上角菜单 -->
  <Teleport v-if="env.inApp" to="body">
    <div
      class="fixed inset-0 z-[100] bg-black/75 px-6 pt-[calc(env(safe-area-inset-top)+1rem)] text-white"
      role="dialog"
      aria-modal="true"
      aria-label="添加到桌面"
      @click="emit('close')"
    >
      <svg
        class="absolute top-[calc(env(safe-area-inset-top)+0.5rem)] right-6 h-24 w-16"
        viewBox="0 0 64 96"
        fill="none"
        stroke="currentColor"
        stroke-width="3"
        stroke-linecap="round"
        stroke-linejoin="round"
        aria-hidden="true"
      >
        <path d="M8 90C8 50 30 28 50 10" />
        <path d="M30 8h22v22" />
      </svg>

      <div class="mx-auto mt-28 max-w-sm">
        <h3 class="text-xl font-bold">{{ env.inApp }}里不能直接添加到桌面</h3>
        <ol class="mt-4 flex flex-col gap-3 text-base">
          <li class="flex items-start gap-3">
            <span class="step-no">1</span>
            <span class="flex flex-wrap items-center gap-1">
              点击右上角的
              <span class="inline-flex size-7 items-center justify-center rounded-md bg-white/20">
                <BaseIcon name="dots-h" class="size-5 stroke-[3]" />
              </span>
            </span>
          </li>
          <li class="flex items-start gap-3">
            <span class="step-no">2</span>
            <span>选择「{{ isIos ? '在 Safari 中打开' : '在浏览器打开' }}」</span>
          </li>
          <li class="flex items-start gap-3">
            <span class="step-no">3</span>
            <span>在浏览器里再点一次「添加到桌面」按钮</span>
          </li>
        </ol>
        <p v-if="insecure" class="mt-4 text-sm text-warning">需通过 HTTPS 访问才能安装</p>
        <button type="button" class="btn btn-outline mt-6 gap-2 border-white/60 text-white" @click.stop="copyLink">
          <BaseIcon name="copy" class="size-4" />
          复制链接
        </button>
        <p class="mt-2 text-sm text-white/70">也可以复制链接，粘贴到浏览器里打开</p>
        <p class="mt-6 text-center text-sm text-white/60">点击任意位置关闭</p>
      </div>
    </div>
  </Teleport>

  <BaseDialog v-else label="添加到桌面" @close="emit('close')">
    <div class="flex flex-col gap-3">
      <h3 class="text-lg font-bold">{{ guide.title }}</h3>

      <p v-if="installedBefore" class="rounded-lg bg-info/10 p-2 text-sm text-info-content">
        你可能已经安装过，可直接从桌面 / 开始菜单 / 应用列表打开
      </p>
      <p v-if="insecure" class="rounded-lg bg-warning/15 p-2 text-sm">需通过 HTTPS 访问才能安装</p>

      <ol class="flex flex-col gap-3 text-sm">
        <li v-for="(s, i) in guide.steps" :key="i" class="flex items-start gap-3">
          <span class="step-no-dark">{{ i + 1 }}</span>
          <span class="flex-1 pt-0.5">{{ s.text }}</span>
          <BaseIcon
            v-if="s.icon"
            :name="s.icon"
            class="mt-0.5 size-5 shrink-0 text-base-content/60"
            :class="s.icon.startsWith('dots') ? 'stroke-[3]' : ''"
          />
        </li>
      </ol>

      <div class="modal-action items-center">
        <button v-if="guide.copy" type="button" class="btn btn-ghost gap-1.5 max-lg:btn-lg" @click="copyLink">
          <BaseIcon name="copy" class="size-4" />
          复制链接
        </button>
        <button type="button" class="btn btn-primary max-lg:btn-lg" @click="emit('close')">知道了</button>
      </div>
    </div>
  </BaseDialog>
</template>

<style scoped>
.step-no {
  display: inline-flex;
  width: 1.5rem;
  height: 1.5rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 9999px;
  background: rgb(255 255 255 / 0.25);
  font-size: 0.875rem;
  font-weight: 600;
}
.step-no-dark {
  display: inline-flex;
  width: 1.5rem;
  height: 1.5rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 9999px;
  background: color-mix(in oklab, var(--color-primary) 15%, transparent);
  font-size: 0.875rem;
  font-weight: 600;
}
</style>
