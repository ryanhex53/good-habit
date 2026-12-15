// Package store 是热路径内存态（设计文档 §6.4）：
// 孩子余额（按孩子细粒度锁）、家庭配置快照（原子指针整体替换）、
// 会话、每家庭"今日得分"计数——全部驻留 Go 进程内存，读路径不穿透磁盘。
package store

import (
	"strings"
	"sync"
	"sync/atomic"

	"good-habit/internal/pets"
)

// RewardItem 是内存快照里的积分项（active-only）。ChildIDs 为空 = 对所有孩子生效。
type RewardItem struct {
	ID       int64
	Title    string
	Points   int64
	ChildIDs []int64
}

// AppliesTo 报告该项能否记给 childID：未指定孩子（ChildIDs 为空）对所有孩子生效。
func (it RewardItem) AppliesTo(childID int64) bool {
	if len(it.ChildIDs) == 0 {
		return true
	}
	for _, id := range it.ChildIDs {
		if id == childID {
			return true
		}
	}
	return false
}

// Prize 是内存快照里的转盘奖品（active-only）。
type Prize struct {
	ID    int64
	Name  string
	Emoji string
}

// Achievement 是内存快照里的成就（含停用，供管理列表展示）。
// RefRewardItemTitle 来自 LEFT JOIN reward_items——积分项软删后仍带出原标题。
type Achievement struct {
	ID                 int64
	Title              string
	ConditionType      string
	ConditionValue     int64
	RefRewardItemID    int64
	RefRewardItemTitle string
	RefSpecies         string
	RewardPoints       int64
	Active             bool
}

// FamilyConfig 是一个家庭的完整热配置副本：读无锁、写整体替换。
type FamilyConfig struct {
	FamilyID     int64
	Name         string
	HasParentPIN bool
	Items        []RewardItem
	Prizes       []Prize
	Achievements []Achievement // 本家庭全部成就（含停用），按 id 升序
	SingleCost   int64
	DoubleCost   int64
	// 宠物定价（家长可调，各 1–999）
	PetAdoptCost, PetFeedCost, PetBathCost, PetTreatCost int64
}

// Session 是内存会话。TokenHash 是持久身份（DB 主键）；
// Token 仅在 auth 建会话时随返回值带给 handler 写 cookie，不入库、不驻留。
// UserID/Role 始终表示当前生效身份与角色；共享设备切入孩子模式时 OwnerUserID 记录所属家长。
type Session struct {
	TokenHash   string
	UserID      int64
	FamilyID    int64
	Role        string // "parent" | "child"
	ExpiresAt   int64
	OwnerUserID int64  // >0 表示共享设备降权孩子模式
	UserAgent   string
	CreatedAt   int64
	LastSeenAt  int64
	Token       string // 传递用：仅 establishSession 返回时非空
}

// ChildAcct 是一个孩子账户的热状态。Balance/PendingUUID/Unfulfilled
// 的"检查+变更+入队"必须在 mu 内原子完成（由 httpapi 层遵守）。
type ChildAcct struct {
	mu              sync.Mutex
	Balance         int64           // 内存权威余额，可能领先 DB 一个提交窗口
	PendingUUID     string          // 双抽待选局（至多一局；空 = 无）
	PendingDeadline int64           // 48h 超时（Unix 毫秒）
	Unfulfilled     int64           // 已中奖待发放数（家长总览用）
	Pets            []pets.State    // 孩子的全部宠物（按领养顺序）；在 mu 内读写
	Achievements    map[int64]int64 // 成就ID → 达成时间（Unix 毫秒）；nil / 0 = 未达成；在 mu 内读写
}

// Lock 拿到孩子互斥锁；热路径写余额/待选态的唯一入口。
func (c *ChildAcct) Lock() { c.mu.Lock() }

// Unlock 释放孩子互斥锁。
func (c *ChildAcct) Unlock() { c.mu.Unlock() }

// Bal 加锁读余额（展示/列表路径用）。
func (c *ChildAcct) Bal() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Balance
}

// Stats 加锁读全部热状态（测试与家长总览用）。
func (c *ChildAcct) Stats() (balance int64, pendingUUID string, unfulfilled int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Balance, c.PendingUUID, c.Unfulfilled
}

// AchievementSnapshot 加锁拷贝达成标记与宠物列表（结算 / 进度计算的只读输入）。
// 返回的 map 恒非 nil；调用方不得持孩子锁后调用。
func (c *ChildAcct) AchievementSnapshot() (map[int64]int64, []pets.State) {
	c.mu.Lock()
	defer c.mu.Unlock()
	done := make(map[int64]int64, len(c.Achievements))
	for id, at := range c.Achievements {
		done[id] = at
	}
	petsList := make([]pets.State, len(c.Pets))
	copy(petsList, c.Pets)
	return done, petsList
}

// Store 聚合全部内存热状态。
type Store struct {
	children  sync.Map // map[int64]*ChildAcct
	sessions  sync.Map // map[string]Session
	families  atomic.Pointer[map[int64]*FamilyConfig]
	todayMu   sync.Mutex
	todayCnts map[int64]map[string]int64 // familyID → dayKey → 得分笔数
}

// New 建空 Store；启动时用 LoadAll 从 DB 重建。
func New() *Store {
	s := &Store{todayCnts: map[int64]map[string]int64{}}
	s.families.Store(&map[int64]*FamilyConfig{})
	return s
}

// Child 懒创建/取回孩子账户。
func (s *Store) Child(id int64) *ChildAcct {
	v, _ := s.children.LoadOrStore(id, &ChildAcct{})
	return v.(*ChildAcct)
}

// Family 取家庭配置快照；未加载返回 nil。
func (s *Store) Family(familyID int64) *FamilyConfig {
	m := *s.families.Load()
	return m[familyID]
}

// SetFamily 整体替换一份家庭配置快照（copy-on-write）。
func (s *Store) SetFamily(fc *FamilyConfig) {
	for {
		oldPtr := s.families.Load()
		next := make(map[int64]*FamilyConfig, len(*oldPtr)+1)
		for k, v := range *oldPtr {
			next[k] = v
		}
		next[fc.FamilyID] = fc
		if s.families.CompareAndSwap(oldPtr, &next) {
			return
		}
	}
}

// PutSession 写入内存会话。
func (s *Store) PutSession(sess Session) { s.sessions.Store(sess.TokenHash, sess) }

// GetSession 查内存会话。
func (s *Store) GetSession(tokenHash string) (Session, bool) {
	v, ok := s.sessions.Load(tokenHash)
	if !ok {
		return Session{}, false
	}
	return v.(Session), true
}

// DeleteSession 删除内存会话。
func (s *Store) DeleteSession(tokenHash string) { s.sessions.Delete(tokenHash) }

// DeleteSessionsForUser 删除某用户的全部内存会话（停用账号时调用）。
// 若某共享设备正处于该孩子模式下，也一并清理，防止孩子端停用后发生越权。
func (s *Store) DeleteSessionsForUser(userID int64) {
	s.sessions.Range(func(k, v any) bool {
		if sess, ok := v.(Session); ok && sess.UserID == userID {
			s.sessions.Delete(k)
		}
		return true
	})
}

// DeleteSessionsForOwner 删除属于该持有者（本人或共享设备降权态）的全部会话。
func (s *Store) DeleteSessionsForOwner(ownerUserID int64) {
	s.sessions.Range(func(k, v any) bool {
		if sess, ok := v.(Session); ok && (sess.UserID == ownerUserID || sess.OwnerUserID == ownerUserID) {
			s.sessions.Delete(k)
		}
		return true
	})
}

// DeleteOtherSessionsForOwner 踢出除当前令牌外属于该持有者的其他全部设备会话。
func (s *Store) DeleteOtherSessionsForOwner(ownerUserID int64, keepTokenHash string) {
	s.sessions.Range(func(k, v any) bool {
		if sess, ok := v.(Session); ok &&
			(sess.UserID == ownerUserID || sess.OwnerUserID == ownerUserID) &&
			sess.TokenHash != keepTokenHash {
			s.sessions.Delete(k)
		}
		return true
	})
}

// SessionsForFamily 返回本家庭未过期的全部活跃内存会话。
func (s *Store) SessionsForFamily(familyID int64, nowMs int64) []Session {
	var list []Session
	s.sessions.Range(func(_, v any) bool {
		if sess, ok := v.(Session); ok && sess.FamilyID == familyID && sess.ExpiresAt > nowMs {
			list = append(list, sess)
		}
		return true
	})
	return list
}

// DeleteSessionByPrefix 校验 16 位哈希前缀并归属本家庭后删除内存会话，返回完整 TokenHash。
func (s *Store) DeleteSessionByPrefix(familyID int64, idPrefix string) (string, bool) {
	if len(idPrefix) != 16 {
		return "", false
	}
	var matched string
	s.sessions.Range(func(k, v any) bool {
		if sess, ok := v.(Session); ok && sess.FamilyID == familyID && strings.HasPrefix(sess.TokenHash, idPrefix) {
			matched = sess.TokenHash
			s.sessions.Delete(k)
			return false
		}
		return true
	})
	return matched, matched != ""
}

// BumpEarnsToday 给家庭当日得分笔数 +1。
func (s *Store) BumpEarnsToday(familyID int64, dayKey string) {
	s.todayMu.Lock()
	defer s.todayMu.Unlock()
	days, ok := s.todayCnts[familyID]
	if !ok {
		days = map[string]int64{}
		s.todayCnts[familyID] = days
	}
	days[dayKey]++
}

// EarnsToday 读家庭当日得分笔数（无记录为 0）。
func (s *Store) EarnsToday(familyID int64, dayKey string) int64 {
	s.todayMu.Lock()
	defer s.todayMu.Unlock()
	return s.todayCnts[familyID][dayKey]
}
