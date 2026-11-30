// 与后端 JSON 形状一一对应的共享类型（Task 15/16 的响应契约）。
export interface Prize {
  id: number
  name: string
  emoji: string
}

export interface PendingDraw {
  uuid: string
  choices: Prize[]
  deadline: number
}

export interface WheelInfo {
  prizes: Prize[]
  singleCost: number
  doubleCost: number
  balance: number
  pending: PendingDraw | null
}

export interface GuideItem {
  id: number
  title: string
  points: number
}

export type LedgerKind = 'earn' | 'draw' | 'adjust' | 'pet'

export interface LedgerRow {
  id: number
  createdAt: number
  kind: LedgerKind
  delta: number
  balanceAfter: number
  itemTitle: string
  prizeName: string
  mode: string
  note: string
  childName: string // 该行属于哪个孩子（家长端「全部孩子」时显示）
  device: string // 登记时家长设备的短标签（UA 解析），历史行为空串
  petAction: string // 宠物动作 adopt/feed/bath/treat；其余 kind 为空串
}

export interface LedgerPage {
  rows: LedgerRow[]
  nextBefore: number | null
}

// 抽奖响应（Task 15 契约）
export interface DrawEntryInfo {
  delta: number
  balanceAfter: number
  kind: string
}

export interface DrawResp {
  draw: {
    uuid: string
    mode: string
    state: string
    prize?: Prize
    choices?: Prize[]
  }
  entry: DrawEntryInfo
}

export interface ChooseResp {
  draw: {
    uuid: string
    prize: Prize
    state: string
  }
}

// 家长端（Task 11/12/14/16 契约）
export interface ChildView {
  id: number
  username: string
  displayName: string
  balance: number
  active: boolean
}

// 适用范围：'all' = 所有孩子；number[] = 恰好这些孩子，[] = 指定模式但零选中
export type ItemScope = 'all' | number[]

export interface ItemView {
  id: number
  title: string
  points: number
  active: boolean
  sort: number
  // 适用孩子；空数组 = 所有孩子
  childIds: number[]
}

export interface PrizeAdminView {
  id: number
  name: string
  emoji: string
  active: boolean
  sort: number
}

export interface OverviewChild {
  id: number
  displayName: string
  balance: number
  unfulfilled: number
  hasPending: boolean
  pet: OverviewPet | null // null = 还没领养宠物
}

export interface OverviewInfo {
  children: OverviewChild[]
  todayEarns: number
}

export interface DrawListItem {
  uuid: string
  childName: string
  mode: string
  cost: number
  prizeName: string
  state: string
  fulfilledAt: number
  createdAt: number
}

export interface EntryResp {
  entry: {
    delta: number
    balanceAfter: number
    kind: string
    itemTitle?: string
  }
}

// ---- 宠物养成（后端 internal/httpapi/pet_handlers.go 契约）----
// 阈值一律由服务端推导（hunger / dirt / mood / sick），前端只消费不自行计算。
export type PetSpeciesKey = 'chicken' | 'duck' | 'cat' | 'dog'
export type PetVariant = 'common' | 'rare' | 'ultra'
export type PetMood = 'sick' | 'hungry' | 'dirty' | 'happy'
// 成长阶段 0–4 = 幼崽 / 幼年 / 少年 / 青年 / 成年（服务端 StageOf 按 36/72/120/168 分档；前端只透传）
export type PetStageLevel = 0 | 1 | 2 | 3 | 4

export interface PetView {
  uuid: string
  species: PetSpeciesKey
  speciesName: string
  breed: string
  breedName: string
  variant: PetVariant
  variantName: string
  rarity: 0 | 1 | 2
  personality: string
  personalityName: string
  personalityDesc: string
  name: string
  growth: number
  growthMax: number
  stage: PetStageLevel
  stageName: string
  satiety: number
  cleanliness: number
  sick: boolean
  hunger: 0 | 1 | 2 // 0 正常 / 1 警告 / 2 严重
  dirt: 0 | 1 | 2
  mood: PetMood
  adoptedAt: number
}

export interface PetPrices {
  adopt: number
  feed: number
  bath: number
  treat: number
}

export interface PetInfo {
  pet: PetView | null
  balance: number
  prices: PetPrices
}

export interface PetActionResp {
  pet: PetView
  balance: number
  entry: { delta: number; balanceAfter: number; kind: string }
}

export interface PetRenameResp {
  pet: PetView
}

export interface PetReleaseResp {
  pet: null
  balance: number
}

export interface PetVariantEntry {
  key: PetVariant
  name: string
  rarity: 0 | 1 | 2
  discovered: boolean
  bestStage: PetStageLevel
}

export interface PetBreedEntry {
  key: string
  name: string
  variants: PetVariantEntry[]
}

export interface PetSpeciesEntry {
  key: PetSpeciesKey
  name: string
  breeds: PetBreedEntry[]
}

export interface PetAlbumEntry {
  uuid: string
  name: string
  species: PetSpeciesKey
  speciesName: string
  breed: string
  breedName: string
  variant: PetVariant
  variantName: string
  rarity: 0 | 1 | 2
  personality: string
  personalityName: string
  growth: number
  stage: PetStageLevel
  stageName: string
  adoptedAt: number
  releasedAt: number
}

export interface PetCollection {
  catalog: PetSpeciesEntry[]
  album: PetAlbumEntry[]
}

export interface PetConfig {
  adopt: number
  feed: number
  bath: number
  treat: number
}

export interface OverviewPet {
  name: string
  species: PetSpeciesKey
  speciesName: string
  breed: string
  variant: PetVariant
  variantName: string
  rarity: 0 | 1 | 2
  personalityName: string
  stage: PetStageLevel
  stageName: string
  sick: boolean
}

// fmtTime：Unix 毫秒 → "M/D HH:mm"（浏览器本地时区）。
export function fmtTime(ms: number): string {
  const d = new Date(ms)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getMonth() + 1}/${d.getDate()} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
