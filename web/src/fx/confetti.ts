// 手写 canvas 礼花（无第三方依赖）：屏幕左下、右下两角各一门「礼炮」，同时向中上方喷射彩色碎片；
// 碎片边飞边由小变大，升到半空后减速飘落、边转边翻，覆盖整个屏幕——经典的双侧礼炮。
// - 全屏固定画布在模块内懒创建；无粒子时停掉 rAF，画布留着复用。
// - 原生 <dialog> 用 showModal() 打开时位于浏览器 top layer，z-index 再大也压不过它；
//   要把礼花画到弹窗上层，画布必须挂进那个 <dialog> 里（top layer 内按 DOM 顺序叠加），
//   弹窗关闭时再挪回 body，让剩余碎片继续飘完。
// - 颜色取主题 CSS 变量的当前计算值：深浅主题各自正确。
// - 标签页切后台时 rAF 会暂停，dt 设了上限，回前台不会把缺的时长一口气走完。

// 运动规格（设计文档 D11；都是观感参数，验收时按观感调）
const CANNON_COUNT = 90 // 每门礼炮的碎片数（两门共 180 片）
const SIZE_MIN = 9 // 碎片边长 9–18px，宽高比约 0.6
const SIZE_MAX = 18
const ASPECT = 0.6
const RISE_MIN = 0.45 // 最高点离屏幕底部的距离：屏幕高度的 45%–92%（各碎片参差，铺满上半屏）
const RISE_MAX = 0.92
const APEX_X_MIN = 0.15 // 最高点的横向位置：屏幕宽度的 15%–80%（左炮；右炮镜像），两炮在中间交汇
const APEX_X_MAX = 0.8
const SCALE_START = 0.25 // 初始缩放，前 0.3s 放大到 1（「由小变大」）
const SCALE_IN_S = 0.3
const GRAVITY = 900 // px/s²：上升段是抛体
const FALL_MIN = 220 // 下落终速 220–420 px/s：过了最高点是飘下来，不是砸下来
const FALL_MAX = 420
const DRIFT_DECAY = 1.6 // 横向速度的衰减率（每秒只剩 e^-1.6 ≈ 20%）：飞到中上方后不再横冲直撞
const SPIN_MAX = (360 * Math.PI) / 180 // 自转 ±360°/s
const FLIP_MAX = (540 * Math.PI) / 180 // 翻转 ±540°/s（绕水平轴翻滚，像纸片）
const SWAY_AMP_MIN = 30 // 横向摆动 30–80 px/s
const SWAY_AMP_MAX = 80
const LIFE_MIN = 2.8 // 寿命 2.8–3.4 秒
const LIFE_MAX = 3.4
const FADE_TAIL = 0.25 // 最后 25% 寿命内淡出
const OFFSCREEN_PAD = 24 // 出屏判定留的余量（上方除外：冲出顶端还会落回来）

// 颜色来源：daisyUI 主题语义色（浅色 / 深色两套，见 styles/app.css）
const COLOR_VARS = [
  '--color-primary',
  '--color-accent',
  '--color-secondary',
  '--color-success',
  '--color-warning',
  '--color-error',
]

interface Fragment {
  x: number
  y: number
  vx: number
  vy: number
  fall: number // 下落终速（px/s）
  w: number
  h: number
  color: string
  rotation: number // 当前自转角（弧度）
  spin: number // 自转角速度（弧度/秒）
  flip: number // 当前翻转角（弧度）
  flipSpeed: number // 翻转角速度（弧度/秒）
  swayAmp: number // 横向摆动幅度（px/s）
  swaySpeed: number // 摆动角速度（弧度/秒）
  swayPhase: number
  life: number
  age: number
}

let canvas: HTMLCanvasElement | null = null
let ctx: CanvasRenderingContext2D | null = null
let fragments: Fragment[] = []
let raf = 0
let lastTime = 0

const rand = (min: number, max: number) => min + Math.random() * (max - min)

// 按 devicePixelRatio 重设画布尺寸；之后绘制一律用 CSS 像素坐标（与视口坐标一致）。
function resize(): void {
  if (!canvas || !ctx) return
  const dpr = window.devicePixelRatio || 1
  const w = Math.round(window.innerWidth * dpr)
  const h = Math.round(window.innerHeight * dpr)
  // 尺寸没变就别动：重设 width / height 会清空位图，飞行中的碎片会空白一帧
  if (canvas.width === w && canvas.height === h) return
  canvas.width = w
  canvas.height = h
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
}

// 原生 <dialog> 用 showModal() 打开时位于浏览器 top layer，普通 DOM 里的 z-index 压不过它。
// 画布挂进当前打开的 <dialog> 才能画在弹窗上层；弹窗关闭（close 事件）时挪回 body 继续飘。
function openDialog(): HTMLDialogElement | null {
  return document.querySelector<HTMLDialogElement>('dialog[open]')
}

function moveIntoDialog(el: HTMLCanvasElement, dlg: HTMLDialogElement): void {
  dlg.appendChild(el)
  dlg.addEventListener(
    'close',
    () => {
      if (el.parentElement === dlg) document.body.appendChild(el)
    },
    { once: true },
  )
}

let dialogObserver: MutationObserver | null = null
let waitTimer = 0

// 礼花在弹窗挂载前就被 watch 触发（Vue 渲染顺序不定）：先等 <dialog open> 出现，再挪进去。
function waitForDialog(el: HTMLCanvasElement): void {
  if (dialogObserver) return
  dialogObserver = new MutationObserver(() => {
    const dlg = openDialog()
    if (!dlg) return
    dialogObserver?.disconnect()
    dialogObserver = null
    window.clearTimeout(waitTimer)
    moveIntoDialog(el, dlg)
  })
  dialogObserver.observe(document.body, {
    childList: true,
    subtree: true,
    attributes: true,
    attributeFilter: ['open'],
  })
  waitTimer = window.setTimeout(() => {
    dialogObserver?.disconnect()
    dialogObserver = null
  }, 2000)
}

function attachToTopLayer(el: HTMLCanvasElement): void {
  const dlg = openDialog()
  if (dlg) {
    moveIntoDialog(el, dlg)
    return
  }
  document.body.appendChild(el)
  waitForDialog(el)
}

function ensureCanvas(): void {
  if (canvas) {
    // 画布可能还留在 body（上一次弹窗已关）或挂在上一个弹窗里：新弹窗出现时挪进去
    if (canvas.parentElement !== openDialog()) attachToTopLayer(canvas)
    return
  }
  const el = document.createElement('canvas')
  el.setAttribute('aria-hidden', 'true')
  const s = el.style
  s.position = 'fixed'
  s.inset = '0'
  // 用 100vw / 100vh 而不是 100%：100% 不含滚动条，位图会比视口窄一个滚动条，坐标对不上
  s.width = '100vw'
  s.height = '100vh'
  // 画布只是装饰，绝不能挡住页面点击
  s.pointerEvents = 'none'
  s.zIndex = '60'
  attachToTopLayer(el)
  canvas = el
  ctx = el.getContext('2d')
  window.addEventListener('resize', resize)
  resize()
}

function themeColors(): string[] {
  const s = getComputedStyle(document.documentElement)
  const colors = COLOR_VARS.map((v) => s.getPropertyValue(v).trim()).filter(Boolean)
  // 主题变量缺失时的兜底（正常情况到不了这里）：品牌橙
  return colors.length > 0 ? colors : ['#e8630a']
}

// 从左下（fromRight=false）或右下（fromRight=true）角落喷出一片：
// 给定最高点（上升高度、横向位置），反解初速度——竖直方向是抛体，横向速度按指数衰减，
// 所以横向初速要补偿衰减，才能在到达最高点时恰好落到目标横向位置上。
function launch(fromRight: boolean, vw: number, vh: number, colors: string[]): void {
  const x0 = fromRight ? vw : 0
  const apexFrac = rand(APEX_X_MIN, APEX_X_MAX)
  const apexX = fromRight ? vw * (1 - apexFrac) : vw * apexFrac
  const rise = rand(RISE_MIN, RISE_MAX) * vh
  const tApex = Math.sqrt((2 * rise) / GRAVITY)
  const decayed = 1 - Math.exp(-DRIFT_DECAY * tApex) // 到最高点时已走完的横向路程占比
  const w = rand(SIZE_MIN, SIZE_MAX)
  fragments.push({
    x: x0,
    y: vh,
    vx: ((apexX - x0) * DRIFT_DECAY) / decayed,
    vy: -GRAVITY * tApex,
    fall: rand(FALL_MIN, FALL_MAX),
    w,
    h: w * ASPECT,
    color: colors[Math.floor(Math.random() * colors.length)],
    rotation: rand(-Math.PI, Math.PI),
    spin: rand(-SPIN_MAX, SPIN_MAX),
    flip: rand(-Math.PI, Math.PI),
    flipSpeed: rand(-FLIP_MAX, FLIP_MAX),
    swayAmp: rand(SWAY_AMP_MIN, SWAY_AMP_MAX),
    swaySpeed: rand(2, 5),
    swayPhase: rand(0, Math.PI * 2),
    life: rand(LIFE_MIN, LIFE_MAX),
    age: 0,
  })
}

/** 推进一片碎片并画出来；返回 false 表示已消亡（到期或出屏），调用方移除。 */
function step(p: Fragment, dt: number, vw: number, vh: number, c: CanvasRenderingContext2D): boolean {
  p.age += dt
  if (p.age >= p.life) return false
  p.vy = Math.min(p.vy + GRAVITY * dt, p.fall) // 上升段照常受重力；下落不超过终速
  p.vx *= Math.exp(-DRIFT_DECAY * dt)
  p.swayPhase += p.swaySpeed * dt
  p.x += (p.vx + Math.sin(p.swayPhase) * p.swayAmp) * dt
  p.y += p.vy * dt
  p.rotation += p.spin * dt
  p.flip += p.flipSpeed * dt
  if (p.y > vh + OFFSCREEN_PAD || p.x < -OFFSCREEN_PAD || p.x > vw + OFFSCREEN_PAD) return false

  const scaleIn = Math.min(p.age / SCALE_IN_S, 1)
  const scale = SCALE_START + (1 - SCALE_START) * scaleIn
  // 寿命前 75% 不透明，最后 25% 线性淡出
  const alpha = Math.min(1, (p.life - p.age) / (p.life * FADE_TAIL))
  // 绕水平轴翻滚：碎片时宽时窄，像飘落的纸片
  const squash = Math.max(0.2, Math.abs(Math.cos(p.flip)))
  c.save()
  c.translate(p.x, p.y)
  c.rotate(p.rotation)
  c.scale(scale, scale * squash)
  c.globalAlpha = alpha
  c.fillStyle = p.color
  c.fillRect(-p.w / 2, -p.h / 2, p.w, p.h)
  c.restore()
  return true
}

function tick(now: number): void {
  raf = 0
  const dt = Math.min((now - lastTime) / 1000, 0.05)
  lastTime = now
  const c = ctx
  if (canvas && c) {
    const vw = window.innerWidth
    const vh = window.innerHeight
    c.clearRect(0, 0, canvas.width, canvas.height)
    fragments = fragments.filter((p) => step(p, dt, vw, vh, c))
  }
  if (fragments.length > 0) {
    raf = requestAnimationFrame(tick)
  } else if (canvas && ctx) {
    ctx.clearRect(0, 0, canvas.width, canvas.height) // 清干净留着复用
  }
}

/**
 * 左下、右下两角同时向中上方喷一把彩色碎片，升到半空后飘落覆盖全屏，约 3 秒后自行清理。
 * 不检查系统「减少动态效果」：2026-12-10 用户决定一律播放（家庭设备常关着系统动画，
 * 否则孩子会整段错过礼花）。
 */
export function burstConfetti(): void {
  // 尊重系统「减少动态效果」：只出庆祝卡，不喷礼花
  // if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  ensureCanvas()
  if (!ctx) return
  resize() // 视口可能变了（转屏、窗口缩放、手机地址栏收起）：喷之前对一次画布尺寸
  const vw = window.innerWidth
  const vh = window.innerHeight
  const colors = themeColors()
  for (let i = 0; i < CANNON_COUNT; i++) {
    launch(false, vw, vh, colors)
    launch(true, vw, vh, colors)
  }
  if (raf === 0) {
    lastTime = performance.now()
    raf = requestAnimationFrame(tick)
  }
}
