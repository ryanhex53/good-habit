import { computed, ref, type ComputedRef } from 'vue'
import { useToast } from './useToast'

interface BeforeInstallPromptEvent extends Event {
  prompt(): Promise<void>
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed'; platform: string }>
}

declare global {
  interface Window {
    __ghInstallPrompt?: BeforeInstallPromptEvent | null
  }
  interface WindowEventMap {
    beforeinstallprompt: BeforeInstallPromptEvent
    appinstalled: Event
  }
}

export interface InstallEnv {
  os: 'ios' | 'android' | 'desktop'
  mac: boolean
  /** 内置浏览器（微信等）的中文名，非内置浏览器为 null */
  inApp: string | null
  browser: 'safari' | 'chrome' | 'edge' | 'samsung' | 'firefox' | 'cn' | 'other'
}

const INSTALLED_KEY = 'gh-pwa-installed'

function lsGet(): boolean {
  try {
    return localStorage.getItem(INSTALLED_KEY) === '1'
  } catch {
    return false
  }
}

function lsSet(v: boolean): void {
  try {
    if (v) localStorage.setItem(INSTALLED_KEY, '1')
    else localStorage.removeItem(INSTALLED_KEY)
  } catch {
    /* 隐私模式等场景忽略 */
  }
}

function isStandalone(): boolean {
  const modes = ['standalone', 'fullscreen', 'minimal-ui']
  if (modes.some((m) => window.matchMedia(`(display-mode: ${m})`).matches)) return true
  return (navigator as Navigator & { standalone?: boolean }).standalone === true
}

// 模块级单例（仿 useTheme.ts）。index.html 里的内联脚本已先行捕获事件。
const deferred = ref<BeforeInstallPromptEvent | null>(window.__ghInstallPrompt ?? null)
const standalone = ref(isStandalone())

window.addEventListener('beforeinstallprompt', (e) => {
  e.preventDefault()
  deferred.value = e
  window.__ghInstallPrompt = e
  // 能触发说明当前并未安装
  lsSet(false)
})

window.addEventListener('appinstalled', () => {
  deferred.value = null
  window.__ghInstallPrompt = null
  lsSet(true)
  useToast().show('已添加到桌面')
})

for (const m of ['standalone', 'fullscreen', 'minimal-ui']) {
  window.matchMedia(`(display-mode: ${m})`).addEventListener('change', () => {
    standalone.value = isStandalone()
  })
}

const IN_APPS: Array<[RegExp, string]> = [
  [/MicroMessenger/i, '微信'],
  [/\sQQ\/\d/i, 'QQ'],
  [/Weibo/i, '微博'],
  [/AlipayClient/i, '支付宝'],
  [/DingTalk/i, '钉钉'],
  [/Lark|Feishu/i, '飞书'],
  [/aweme|BytedanceWebview/i, '抖音'],
]

/** 点击 / 挂载时现场检测，不缓存（便于测试时改 UA） */
function detectEnv(): InstallEnv {
  const ua = navigator.userAgent
  const iPadOS = navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1
  const os: InstallEnv['os'] =
    /iPhone|iPad|iPod/i.test(ua) || iPadOS ? 'ios' : /Android/i.test(ua) ? 'android' : 'desktop'
  const mac = os === 'desktop' && /Macintosh|Mac OS X/i.test(ua)

  let inApp: string | null = null
  for (const [re, name] of IN_APPS) {
    if (re.test(ua)) {
      inApp = name
      break
    }
  }

  let browser: InstallEnv['browser']
  if (/Edg(A|iOS)?\//.test(ua)) browser = 'edge'
  else if (/SamsungBrowser/.test(ua)) browser = 'samsung'
  else if (/Firefox|FxiOS/.test(ua)) browser = 'firefox'
  else if (
    /UCBrowser|MQQBrowser|QQBrowser|Quark|MiuiBrowser|HuaweiBrowser|HeyTapBrowser|VivoBrowser|baiduboxapp|SogouMobileBrowser|360/i.test(
      ua,
    )
  )
    browser = 'cn'
  else if (os === 'ios' && /Safari/.test(ua) && !/CriOS|FxiOS|EdgiOS/.test(ua)) browser = 'safari'
  else if (mac && /Safari/.test(ua) && !/Chrome|Chromium/.test(ua)) browser = 'safari'
  else if (/Chrome\/|CriOS/.test(ua)) browser = 'chrome'
  else browser = 'other'

  return { os, mac, inApp, browser }
}

export function useInstall(): {
  visible: ComputedRef<boolean>
  label: ComputedRef<string>
  install: () => Promise<'prompted' | 'guide'>
  detectEnv: () => InstallEnv
  wasInstalled: () => boolean
} {
  const visible = computed(() => !standalone.value)
  const label = computed(() => (detectEnv().os === 'desktop' ? '安装应用' : '添加到桌面'))

  /** 有原生提示则弹出并返回 'prompted'，否则返回 'guide'（调用方打开指引） */
  async function install(): Promise<'prompted' | 'guide'> {
    const e = deferred.value
    if (!e) return 'guide'
    // 事件只能用一次
    deferred.value = null
    window.__ghInstallPrompt = null
    await e.prompt()
    await e.userChoice
    return 'prompted'
  }

  return { visible, label, install, detectEnv, wasInstalled: lsGet }
}
