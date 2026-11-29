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
    common: ['#F9D64A', '#FCE9A0', '#F2B134', '#E8533A'],
    rare: ['#F4F1EA', '#FFFFFF', '#DDD6C7', '#E8533A'],
    ultra: ['#B07A4A', '#D9B48F', '#8F5E33', '#C8402F'],
  },
  'duck:yellow': {
    common: ['#F7D774', '#FBE9B0', '#E9B94A', '#F09A3C'],
    rare: ['#F6F3EC', '#FFFFFF', '#DED8CB', '#F09A3C'],
    ultra: ['#A8A29A', '#D6D1C8', '#857F76', '#C97A2A'],
  },
  'cat:orange': {
    common: ['#F0A04B', '#FBE3C3', '#D9772A', '#F3B7A6'],
    rare: ['#F5CFA0', '#FDF3E3', '#E0B07A', '#F7CFC2'],
    ultra: ['#C8762E', '#EBC49A', '#9E5520', '#E8A58F'],
  },
  'cat:tabby': {
    common: ['#9A8570', '#E6DCCF', '#5E4E3F', '#D9B3A6'],
    rare: ['#B9B6B0', '#F1EFEB', '#6F6C66', '#D9C3BC'],
    ultra: ['#C99A4B', '#F4E4C6', '#8A6526', '#E6B3A0'],
  },
  'cat:ragdoll': {
    common: ['#EFE6DA', '#FAF6F0', '#6B5344', '#C9A9A0', { eye: '#4F8FD6' }],
    rare: ['#ECEEF1', '#F8F9FB', '#7C879A', '#BFC6D2', { eye: '#5B9BE0' }],
    ultra: ['#F6E9DC', '#FCF6EF', '#D8793A', '#E8B49C', { eye: '#4F8FD6' }],
  },
  'cat:british': {
    common: ['#8E9AA8', '#C3CAD3', '#6E7A88', '#D3B8B5', { eye: '#D08A2E' }],
    rare: ['#C9CCD0', '#F5F5F6', '#A2A6AC', '#D9C0BB', { eye: '#5FA88A' }],
    ultra: ['#EBD3B3', '#F8EEDD', '#D1B08A', '#E6BFB2', { eye: '#D08A2E' }],
  },
  'cat:calico': {
    common: ['#F4F0EA', '#FFFFFF', '#E78A3C', '#E9B8B0', { accent2: '#3B3630' }],
    rare: ['#8C6A4A', '#D9C2A8', '#3B3630', '#D2A79B', { accent2: '#D9873C' }],
    ultra: ['#D9D5D0', '#F4F2F0', '#8A8FA3', '#E2C0BA', { accent2: '#D8B59A' }],
  },
  'dog:shiba': {
    common: ['#E39A4E', '#FBF3E6', '#C97A30', '#E9B59A'],
    rare: ['#3E3A37', '#F3EDE3', '#2B2825', '#C99A8A'],
    ultra: ['#F3EEE5', '#FFFFFF', '#DED4C4', '#E7B9AE'],
  },
  'dog:corgi': {
    common: ['#DE8A3E', '#FCF7EF', '#C56F28', '#E8B39B'],
    rare: ['#3E3A37', '#FBF6EE', '#C56F28', '#C99A8A'],
    ultra: ['#C8924E', '#F8F1E6', '#8E6A35', '#E5B79E'],
  },
  'dog:golden': {
    common: ['#E3B15A', '#F6E3B8', '#C8923A', '#E7B797'],
    rare: ['#EFD3A0', '#FBF1DF', '#D6B37A', '#EFC3B0'],
    ultra: ['#C9702F', '#EFCB9E', '#A4541F', '#D99B82'],
  },
  'dog:husky': {
    common: ['#4A4643', '#F7F5F2', '#2F2C29', '#C9ADA5', { eye: '#5FA8E0' }],
    rare: ['#9A9DA2', '#F7F5F2', '#6B6F75', '#D1BBB5', { eye: '#5FA8E0' }],
    ultra: ['#F4F1EC', '#FFFFFF', '#DED9D0', '#E8BFBB', { eye: '#5FA8E0' }],
  },
  'dog:poodle': {
    common: ['#8E5E3A', '#C59A72', '#6E4527', '#B98A6C'],
    rare: ['#8A8D92', '#C9CBCE', '#6A6D72', '#B7A5A2'],
    ultra: ['#E2C19A', '#F5E6D0', '#C09A6C', '#E4B9A8'],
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
