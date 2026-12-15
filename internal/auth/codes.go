package auth

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"
)

const (
	// ChildPairCodeTTL 是孩子独立设备配对码有效期（5 分钟）。
	ChildPairCodeTTL = 5 * time.Minute
	// ParentInviteCodeTTL 是多家长家庭邀请码有效期（24 小时）。
	ParentInviteCodeTTL = 24 * time.Hour

	// inviteAlphabet 去掉易混淆字符 0/O/1/I/L。
	inviteAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
)

type childPairEntry struct {
	familyID  int64
	childID   int64
	expiresAt int64
}

type parentInviteEntry struct {
	code      string
	familyID  int64
	createdBy int64
	expiresAt int64
}

func (a *Service) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *Service) initCodesLocked() {
	if a.pairCodes == nil {
		a.pairCodes = map[string]childPairEntry{}
	}
	if a.inviteCodes == nil {
		a.inviteCodes = map[string]parentInviteEntry{}
	}
}

func (a *Service) pruneCodesLocked(nowMs int64) {
	for k, v := range a.pairCodes {
		if v.expiresAt <= nowMs {
			delete(a.pairCodes, k)
		}
	}
	for k, v := range a.inviteCodes {
		if v.expiresAt <= nowMs {
			delete(a.inviteCodes, k)
		}
	}
}

func normalizeCode(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}

func randomDigits(n int) (string, error) {
	b := make([]byte, n)
	max := big.NewInt(10)
	for i := range b {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("rand digits: %w", err)
		}
		b[i] = byte('0' + v.Int64())
	}
	return string(b), nil
}

func randomInviteCode(n int) (string, error) {
	b := make([]byte, n)
	max := big.NewInt(int64(len(inviteAlphabet)))
	for i := range b {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("rand invite: %w", err)
		}
		b[i] = inviteAlphabet[v.Int64()]
	}
	return string(b), nil
}

// CreateChildPairCode 为指定孩子生成 6 位一次性设备配对码，自动顶掉该孩子未使用的旧码。
func (a *Service) CreateChildPairCode(familyID, childID int64) (code string, expiresAt int64, err error) {
	a.codeMu.Lock()
	defer a.codeMu.Unlock()
	a.initCodesLocked()

	nowMs := a.now().UnixMilli()
	a.pruneCodesLocked(nowMs)
	for k, v := range a.pairCodes {
		if v.childID == childID {
			delete(a.pairCodes, k)
		}
	}

	for range 16 {
		c, err := randomDigits(6)
		if err != nil {
			return "", 0, err
		}
		if _, exists := a.pairCodes[c]; !exists {
			exp := nowMs + ChildPairCodeTTL.Milliseconds()
			a.pairCodes[c] = childPairEntry{familyID: familyID, childID: childID, expiresAt: exp}
			return c, exp, nil
		}
	}
	return "", 0, fmt.Errorf("生成配对码冲突")
}

// ConsumeChildPairCode 原子校验并消费 6 位孩子设备配对码。
func (a *Service) ConsumeChildPairCode(rawCode string) (familyID, childID int64, ok bool) {
	code := normalizeCode(rawCode)
	if len(code) != 6 {
		return 0, 0, false
	}
	a.codeMu.Lock()
	defer a.codeMu.Unlock()
	a.initCodesLocked()

	nowMs := a.now().UnixMilli()
	a.pruneCodesLocked(nowMs)
	entry, exists := a.pairCodes[code]
	if !exists || entry.expiresAt <= nowMs {
		return 0, 0, false
	}
	delete(a.pairCodes, code)
	return entry.familyID, entry.childID, true
}

// CreateParentInviteCode 为家庭生成 8 位一次性家长邀请码（每家庭同时至多一个活跃码）。
func (a *Service) CreateParentInviteCode(familyID, createdBy int64) (code string, expiresAt int64, err error) {
	a.codeMu.Lock()
	defer a.codeMu.Unlock()
	a.initCodesLocked()

	nowMs := a.now().UnixMilli()
	a.pruneCodesLocked(nowMs)
	for k, v := range a.inviteCodes {
		if v.familyID == familyID {
			delete(a.inviteCodes, k)
		}
	}

	for range 16 {
		c, err := randomInviteCode(8)
		if err != nil {
			return "", 0, err
		}
		if _, exists := a.inviteCodes[c]; !exists {
			exp := nowMs + ParentInviteCodeTTL.Milliseconds()
			a.inviteCodes[c] = parentInviteEntry{
				code:      c,
				familyID:  familyID,
				createdBy: createdBy,
				expiresAt: exp,
			}
			return c, exp, nil
		}
	}
	return "", 0, fmt.Errorf("生成邀请码冲突")
}

// GetParentInviteForFamily 读取该家庭当前有效邀请码。
func (a *Service) GetParentInviteForFamily(familyID int64) (code string, expiresAt int64, ok bool) {
	a.codeMu.Lock()
	defer a.codeMu.Unlock()
	a.initCodesLocked()

	nowMs := a.now().UnixMilli()
	a.pruneCodesLocked(nowMs)
	for _, v := range a.inviteCodes {
		if v.familyID == familyID && v.expiresAt > nowMs {
			return v.code, v.expiresAt, true
		}
	}
	return "", 0, false
}

// PeekParentInviteCode 只读校验邀请码并返回家庭 ID（不消费）。
func (a *Service) PeekParentInviteCode(rawCode string) (familyID int64, ok bool) {
	code := normalizeCode(rawCode)
	if len(code) != 8 {
		return 0, false
	}
	a.codeMu.Lock()
	defer a.codeMu.Unlock()
	a.initCodesLocked()

	nowMs := a.now().UnixMilli()
	a.pruneCodesLocked(nowMs)
	entry, exists := a.inviteCodes[code]
	if !exists || entry.expiresAt <= nowMs {
		return 0, false
	}
	return entry.familyID, true
}

func (a *Service) takeParentInviteEntry(rawCode string) (parentInviteEntry, bool) {
	code := normalizeCode(rawCode)
	if len(code) != 8 {
		return parentInviteEntry{}, false
	}
	a.codeMu.Lock()
	defer a.codeMu.Unlock()
	a.initCodesLocked()

	nowMs := a.now().UnixMilli()
	a.pruneCodesLocked(nowMs)
	entry, exists := a.inviteCodes[code]
	if !exists || entry.expiresAt <= nowMs {
		return parentInviteEntry{}, false
	}
	delete(a.inviteCodes, code)
	return entry, true
}

func (a *Service) restoreParentInviteEntry(entry parentInviteEntry) {
	if entry.code == "" || entry.expiresAt <= a.now().UnixMilli() {
		return
	}
	a.codeMu.Lock()
	defer a.codeMu.Unlock()
	a.initCodesLocked()
	// 仅在该家庭没有产生新邀请码时恢复
	for _, v := range a.inviteCodes {
		if v.familyID == entry.familyID {
			return
		}
	}
	a.inviteCodes[entry.code] = entry
}

// RevokeParentInviteForFamily 撤销该家庭当前活跃的邀请码。
func (a *Service) RevokeParentInviteForFamily(familyID int64) {
	a.codeMu.Lock()
	defer a.codeMu.Unlock()
	a.initCodesLocked()
	for k, v := range a.inviteCodes {
		if v.familyID == familyID {
			delete(a.inviteCodes, k)
		}
	}
}
