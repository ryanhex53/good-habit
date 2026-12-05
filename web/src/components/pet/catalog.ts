// 宠物视觉目录：品种 × 毛色调色板、物种文案、性格台词。
// - 品种 / 毛色 / 性格的 key 与后端 internal/pets/catalog.go 逐字一致，名称文案以服务端返回为准，
//   这里只放与形象、台词相关的静态数据。
// - 调色板按 `species:breed` 查表（鸡与鸭的品种 key 都是 yellow）；查不到时兜底为小鸡普通毛色，不抛错。
import type { PetSpeciesKey, PetVariant, PetView } from '../../types'

export interface Palette {
  body: string
  belly: string
  accent: string
  accent2?: string // 第二花色（三花猫）
  earInner: string
  eye?: string // 覆盖默认黑眼珠（布偶蓝眼、英短铜眼、哈士奇蓝眼）
}

// 表值顺序：[body, belly, accent, earInner]，对象里可选 accent2 / eye
type PaletteRow = [string, string, string, string, { accent2?: string; eye?: string }?]

const PALETTE_TABLE: Record<string, Record<PetVariant, PaletteRow>> = {
  'chicken:yellow': {
    common: ['#FFE14D', '#FFF7CC', '#F0B814', '#FF4B4B'],
    rare: ['#F6F4EE', '#FFFFFF', '#DDD6C7', '#FF4B4B'],
    ultra: ['#C28550', '#EAD0B3', '#965F32', '#D93829'],
  },
  'duck:yellow': {
    common: ['#FFE342', '#FFF7CC', '#EDAF10', '#FF8C1A'],
    rare: ['#F7F5EF', '#FFFFFF', '#DFD9CC', '#FF8C1A'],
    ultra: ['#ABA59C', '#DCD8CF', '#827C73', '#E07B24'],
  },
  'cat:orange': {
    common: ['#FF9E3D', '#FFF3DE', '#C85D0E', '#FFB0C0'],
    rare: ['#F9D59E', '#FFF7E8', '#E09E56', '#FFB8C6'],
    ultra: ['#D4782C', '#F2CCA3', '#964B16', '#F2A3B0'],
  },
  'cat:tabby': {
    common: ['#9E7C5C', '#F0E5D8', '#473323', '#D9A79C', { eye: '#68C149' }],
    rare: ['#B8B5B0', '#F3F1ED', '#5F5C58', '#DDBEC4', { eye: '#68C149' }],
    ultra: ['#D49F4A', '#F9EBD0', '#855A1E', '#E8B2A8', { eye: '#68C149' }],
  },
  'cat:ragdoll': {
    common: ['#F4EDE2', '#FFFFFF', '#695346', '#C9B0A6', { eye: '#38BDF8' }],
    rare: ['#EEF0F4', '#FFFFFF', '#76859B', '#C2CAD6', { eye: '#38BDF8' }],
    ultra: ['#F9EFE4', '#FFFFFF', '#E07B39', '#EBB8A4', { eye: '#38BDF8' }],
  },
  'cat:british': {
    common: ['#7E90A4', '#9EB0C2', '#66788C', '#B8A7B4', { eye: '#F59E0B' }],
    rare: ['#CBD0D6', '#F6F7F8', '#9DA4AE', '#D9BEC4', { eye: '#34B38A' }],
    ultra: ['#F0D6B2', '#FBF1E2', '#D4B084', '#EABFB6', { eye: '#F59E0B' }],
  },
  'cat:calico': {
    common: ['#F7F1E7', '#FFFDF9', '#FF8F2B', '#FFB3C1', { accent2: '#3B3330' }],
    rare: ['#8F6A4A', '#DFC8AE', '#3B3330', '#D9A5A0', { accent2: '#FF8F2B' }],
    ultra: ['#DFDCD7', '#F8F6F3', '#7E8DA3', '#E8BEC2', { accent2: '#E3B892' }],
  },
  'dog:shiba': {
    common: ['#E89238', '#FFF5E4', '#CF7925', '#F5C29B'],
    rare: ['#3E3C3C', '#F7F1E7', '#2B292A', '#CF9E94'],
    ultra: ['#F6F1E9', '#FFFFFF', '#DDD2C2', '#F2B8AE'],
  },
  'dog:corgi': {
    common: ['#F29D38', '#FFFFFF', '#D98426', '#FFB5C2'],
    rare: ['#3F3D3D', '#FFFFFF', '#D98426', '#E8A8B4'],
    ultra: ['#CE944C', '#FFF8EE', '#966A32', '#F2B4BE'],
  },
  'dog:golden': {
    common: ['#E09E32', '#F0CB80', '#C4821E', '#E8B282'],
    rare: ['#F4D694', '#FDF4DF', '#D6B064', '#F0C4A8'],
    ultra: ['#CC6E2C', '#F2C99A', '#A34F1A', '#DF9C82'],
  },
  'dog:husky': {
    common: ['#4A5462', '#FFFFFF', '#373F4B', '#D4B8C0', { eye: '#4CC3FF' }],
    rare: ['#949CA8', '#FFFFFF', '#6B7482', '#D4BEC4', { eye: '#4CC3FF' }],
    ultra: ['#F4F2EE', '#FFFFFF', '#DAD6CE', '#ECC2C6', { eye: '#4CC3FF' }],
  },
  'dog:poodle': {
    common: ['#B25628', '#CA703E', '#8E4019', '#B87654'],
    rare: ['#8B919A', '#BDC2C9', '#676D77', '#B5A8AA'],
    ultra: ['#E5C296', '#F7E7CE', '#C49A68', '#E6B8A6'],
  },
}

const FALLBACK_KEY = 'chicken:yellow'

// palette：按物种 + 品种 + 毛色取调色板；未知 key 回退到小鸡普通毛色。
export function palette(species: PetSpeciesKey, breed: string, variant: PetVariant): Palette {
  const row = (PALETTE_TABLE[`${species}:${breed}`] ?? PALETTE_TABLE[FALLBACK_KEY])[variant] ??
    PALETTE_TABLE[FALLBACK_KEY].common
  const [body, belly, accent, earInner, extra] = row
  return { body, belly, accent, earInner, accent2: extra?.accent2, eye: extra?.eye }
}

export const SPECIES_LABEL: Record<PetSpeciesKey, string> = {
  chicken: '小鸡',
  duck: '小鸭',
  cat: '小猫',
  dog: '小狗',
}

// 物种口癖：开心台词与点击回应的前缀
export const CATCHPHRASE: Record<PetSpeciesKey, string> = {
  chicken: '叽叽',
  duck: '嘎嘎',
  cat: '喵～',
  dog: '汪汪',
}

export const RARITY_NAME = ['普通', '稀有', '超稀有'] as const

// 账单 / 按钮里的宠物动作名（kind = 'pet' 时按 petAction 取）
export const PET_ACTION_LABEL: Record<string, string> = {
  adopt: '领养宠物',
  feed: '投喂',
  bath: '洗澡',
  treat: '治疗',
}

// 性格台词：每种 3 行，供开心状态与点击回应随机抽取
export const PERSONALITY_LINES: Record<string, string[]> = {
  glutton: ['有吃的吗？', '今天吃什么呀', '我还能吃！'],
  lively: ['来玩呀！', '跑一圈！', '接住我！'],
  tidy: ['毛要顺顺的', '刚洗过澡，香香的', '别弄脏我哦'],
  tough: ['我不怕！', '小意思～', '我可结实了'],
  clingy: ['陪我一会儿嘛', '别走呀', '摸摸我'],
  calm: ['慢慢来～', '急什么', '晒晒太阳真好'],
}

function pick(key: string): string {
  const lines = PERSONALITY_LINES[key]
  if (!lines || lines.length === 0) return ''
  return lines[Math.floor(Math.random() * lines.length)]
}

// moodLine：舞台气泡台词，优先级与服务端 mood 一致——生病 > 饿 > 脏 > 开心。
// 注意：开心分支每次调用都重新随机抽一行——调用方应按状态变化（mood / hunger / dirt / sick）记一次
// 并缓存结果，不要直接写进模板绑定（否则每次重渲染都换台词）。
export function moodLine(pet: PetView): string {
  if (pet.sick) return '呜…不舒服，想看医生'
  if (pet.hunger >= 2) return '肚子咕咕叫…'
  if (pet.hunger === 1) return '有点饿了'
  if (pet.dirt >= 2) return '身上黏糊糊的…'
  if (pet.dirt === 1) return '身上痒痒的'
  return CATCHPHRASE[pet.species] + pick(pet.personality)
}

// tapLine：点一下宠物的随机回应——生病时只会哼哼，否则口癖 + 一句性格台词。
// 同样每次调用重新随机：应在点击处理函数里调用一次并赋给 ref，而不是在模板里直接绑定。
export function tapLine(pet: PetView): string {
  if (pet.sick) return '呜…'
  const line = pick(pet.personality)
  return line ? CATCHPHRASE[pet.species] + line : CATCHPHRASE[pet.species]
}
