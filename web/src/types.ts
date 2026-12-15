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

export type LedgerKind = 'earn' | 'draw' | 'adjust' | 'pet' | 'achievement'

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
  actorName: string // 操作人称呼（登记/调整时写入，历史行为空串）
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
  hasPassword: boolean
  deviceCount: number
}

export interface FamilyParent {
  id: number
  username: string
  displayName: string
  createdAt: number
  self: boolean
}

export interface InviteCodeInfo {
  code: string
  expiresAt: number
}

export interface FamilyInfo {
  id: number
  name: string
  hasParentPin: boolean
  hasChildren: boolean
  hasItems: boolean
  hasPrizes: boolean
  hasAchievements: boolean
  parents: FamilyParent[]
  activeInvite: InviteCodeInfo | null
}

export interface SessionInfo {
  id: string
  userId: number
  userName: string
  role: 'parent' | 'child'
  ownerName: string
  actingAs: string
  device: string
  createdAt: number
  lastSeenAt: number
  current: boolean
}

export interface PairCodeResp {
  code: string
  expiresAt: number
}

export interface BootstrapResp {
  importedItems: number
  importedPrizes: number
  importedAchievements: number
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
  pets: OverviewPet[] // 空数组 = 还没领养宠物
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
  pets: PetView[]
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

export interface PetCollection {
  catalog: PetSpeciesEntry[]
}

export interface PetConfig {
  adopt: number
  feed: number
  bath: number
  treat: number
}

export interface OverviewPet {
  uuid: string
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

// ---- 成就（后端 internal/httpapi/achievements_handlers.go 契约）----
export type AchievementConditionType =
  | 'item_count' | 'adult_pets' | 'adopted_pets' | 'total_earn_points'
  | 'collection_adult' | 'collection_adopted'
  | 'species_collection_adult' | 'species_collection_adopted'

export interface AchievementChildProgress {
  childId: number
  achievedAt: number | null
  progress: number
  applicable: boolean
}

export interface AchievementView {
  id: number
  title: string
  conditionType: AchievementConditionType
  conditionValue: number
  refRewardItemId: number | null
  refRewardItemTitle: string | null
  refSpecies: PetSpeciesKey | null
  refSpeciesName: string | null
  rewardPoints: number
  active: boolean
  summary: string
  children: AchievementChildProgress[]
}

export interface SpeciesMeta {
  key: PetSpeciesKey
  name: string
  total: number
}

export interface AchievementsResp {
  achievements: AchievementView[]
  species: SpeciesMeta[]
}

export interface NewAchievement {
  achievementId: number
  title: string
  rewardPoints: number
  achievedAt: number
  /** 达成条件的说明（发奖时的快照，如「累计获得「刷牙」10 次」） */
  summary: string
}

export interface SettleResp {
  newlyAchieved: NewAchievement[]
}

// fmtTime：Unix 毫秒 → "M/D HH:mm"（浏览器本地时区）。
export function fmtTime(ms: number): string {
  const d = new Date(ms)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getMonth() + 1}/${d.getDate()} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
