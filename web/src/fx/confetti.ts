// 手写 canvas 礼花（无第三方依赖）：彩色碎片从给定视口坐标由小变大喷出、再受重力自由落下。
// - 全屏固定画布在模块内懒创建；无粒子时停掉 rAF，画布留着复用。
// - 颜色取主题 CSS 变量的当前计算值：深浅主题各自正确。
// - 标签页切后台时 rAF 会暂停，dt 设了上限，回前台不会把缺的时长一口气走完。

/** 礼花起点的竖直位置（视口高度的比例）：屏幕水平正中、中点再往上一半。 */
export const CONFETTI_ORIGIN_Y_RATIO = 0.25

// 运动规格（设计文档 D11 的数值）
const BURST_COUNT = 70 // 每次喷发的碎片数
const SIZE_MIN = 6 // 碎片边长 6–11px，宽高比约 0.6
const SIZE_MAX = 11
const ASPECT = 0.6
const SPEED_MIN = 420 // 初速度 420–780 px/s
const SPEED_MAX = 780
const FAN_HALF_ANGLE = Math.PI / 3 // 方向：竖直向上 ±60° 的扇形
const SCALE_START = 0.25 // 初始缩放，前 0.35s 放大到 1（「由小变大」）
const SCALE_IN_S = 0.35
const GRAVITY = 900 // px/s²
const SPIN_MAX = (720 * Math.PI) / 180 // 最大自转角速度 ±720°/s
const LIFE_MIN = 1.6 // 寿命 1.6–2.0s
const LIFE_MAX = 2.0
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
  w: number
  h: number
  color: string
  rotation: number // 当前自转角（弧度）
  spin: number // 自转角速度（弧度/秒）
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

// 按 devicePixelRatio 重设画布尺寸；之后绘制一律用 CSS 像素坐标。
function resize(): void {
  if (!canvas || !ctx) return
  const dpr = window.devicePixelRatio || 1
  canvas.width = Math.round(window.innerWidth * dpr)
  canvas.height = Math.round(window.innerHeight * dpr)
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
}

function ensureCanvas(): void {
  if (canvas) return
  const el = document.createElement('canvas')
  el.setAttribute('aria-hidden', 'true')
  const s = el.style
  s.position = 'fixed'
  s.inset = '0'
  s.width = '100%'
  s.height = '100%'
  // 画布只是装饰，绝不能挡住页面点击
  s.pointerEvents = 'none'
  s.zIndex = '60'
  document.body.appendChild(el)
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

/** 推进一片碎片并画出来；返回 false 表示已消亡（到期或出屏），调用方移除。 */
function step(p: Fragment, dt: number, vw: number, vh: number, c: CanvasRenderingContext2D): boolean {
  p.age += dt
  if (p.age >= p.life) return false
  p.vy += GRAVITY * dt
  p.swayPhase += p.swaySpeed * dt
  p.x += (p.vx + Math.sin(p.swayPhase) * p.swayAmp) * dt
  p.y += p.vy * dt
  p.rotation += p.spin * dt
  if (p.y > vh + OFFSCREEN_PAD || p.x < -OFFSCREEN_PAD || p.x > vw + OFFSCREEN_PAD) return false

  const scaleIn = Math.min(p.age / SCALE_IN_S, 1)
  const scale = SCALE_START + (1 - SCALE_START) * scaleIn
  // 寿命前 75% 不透明，最后 25% 线性淡出
  const alpha = Math.min(1, (p.life - p.age) / (p.life * FADE_TAIL))
  c.save()
  c.translate(p.x, p.y)
  c.rotate(p.rotation)
  c.scale(scale, scale)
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

/** 从 (originX, originY)（视口像素）喷一把彩色碎片，约 2 秒后自行清理；系统开了「减少动态效果」时不喷。 */
export function burstConfetti(originX: number, originY: number): void {
  // 尊重系统「减少动态效果」：只出庆祝卡，不喷礼花
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
  ensureCanvas()
  if (!ctx) return
  const colors = themeColors()
  for (let i = 0; i < BURST_COUNT; i++) {
    const w = rand(SIZE_MIN, SIZE_MAX)
    const angle = -Math.PI / 2 + rand(-FAN_HALF_ANGLE, FAN_HALF_ANGLE)
    const speed = rand(SPEED_MIN, SPEED_MAX)
    fragments.push({
      x: originX,
      y: originY,
      vx: Math.cos(angle) * speed,
      vy: Math.sin(angle) * speed,
      w,
      h: w * ASPECT,
      color: colors[Math.floor(Math.random() * colors.length)],
      rotation: rand(-Math.PI, Math.PI),
      spin: rand(-SPIN_MAX, SPIN_MAX),
      swayAmp: rand(18, 40),
      swaySpeed: rand(2, 5),
      swayPhase: rand(0, Math.PI * 2),
      life: rand(LIFE_MIN, LIFE_MAX),
      age: 0,
    })
  }
  if (raf === 0) {
    lastTime = performance.now()
    raf = requestAnimationFrame(tick)
  }
}
