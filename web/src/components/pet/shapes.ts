// 宠物形象的造型常量：耳形、条纹、卷毛鼓包、爱心——全部是 viewBox 200×200 里 stage 1 的基准坐标，
// 由 PetSprite.vue 按品种 / 阶段取用并随头 / 身的缩放一起变换。纯数据，不含渲染逻辑。

// 尖耳：外耳 / 内耳各一对（左、右），用同色粗描边 + 圆角连接把三角尖磨圆
export interface EarSet {
  out: [string, string]
  inn: [string, string]
}
export const EARS_CAT: EarSet = {
  out: ['M60 63 L69 24 L95 43 Z', 'M140 63 L131 24 L105 43 Z'],
  inn: ['M68 54 L72 32 L86 44 Z', 'M132 54 L128 32 L114 44 Z'],
}
export const EARS_DOG: EarSet = {
  out: ['M61 62 L70 28 L96 44 Z', 'M139 62 L130 28 L104 44 Z'],
  inn: ['M69 54 L73 35 L87 45 Z', 'M131 54 L127 35 L113 45 Z'],
}
export const EARS_CORGI: EarSet = {
  out: ['M57 62 L66 20 L97 41 Z', 'M143 62 L134 20 L103 41 Z'],
  inn: ['M65 53 L69 28 L87 42 Z', 'M135 53 L131 28 L113 42 Z'],
}

// 额头 / 身侧条纹（只写左半，右侧用镜像变换复用）
export const STRIPES_ORANGE_HEAD = ['M90 46 L91 58', 'M100 44 L100 58', 'M110 46 L109 58']
export const STRIPES_TABBY_HEAD = ['M86 48 L88 60', 'M94 44 L95 60', 'M105 44 L104 60', 'M114 48 L112 60']
export const STRIPES_ORANGE_BODY = ['M64 124 Q74 127 73 137', 'M62 141 Q72 144 71 154']
export const STRIPES_TABBY_BODY = [
  'M66 120 Q76 123 75 132',
  'M62 136 Q73 139 72 148',
  'M65 152 Q75 155 74 163',
]

// 泰迪卷毛鼓包：[cx, cy]，中心落在头圆 / 身椭圆边缘上，被头 / 身盖住一半，露出波状轮廓
export const POODLE_HEAD_BUMPS: [number, number][] = [
  [64.3, 67],
  [75.6, 50.9],
  [93.4, 42.6],
  [113, 44.3],
  [129.1, 55.6],
]
export const POODLE_BODY_BUMPS: [number, number][] = [
  [62.4, 130.4],
  [60, 142],
  [62.4, 153.6],
  [137.6, 130.4],
  [140, 142],
  [137.6, 153.6],
]

// 爱心：三颗从头部两侧与顶上飘起，错开相位；路径以自身中心为原点
export const HEART_PATH =
  'M0 4.5 C-1 1.5 -7 -1.5 -7 -5.5 C-7 -9 -3.5 -10 0 -7 C3.5 -10 7 -9 7 -5.5 C7 -1.5 1 1.5 0 4.5 Z'
export const HEARTS = [
  { x: 52, y: 66, s: 1, d: '0s' },
  { x: 148, y: 58, s: 0.85, d: '.3s' },
  { x: 100, y: 16, s: 0.9, d: '.6s' },
]
