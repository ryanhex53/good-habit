// Package auth 提供注册/登录/登出与密码、令牌、失败锁定（设计文档 §10）。
// 会话常驻内存（store），经异步组提交落盘，进程重启不掉登录态。
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"good-habit/internal/db"
	"good-habit/internal/ledger"
	"good-habit/internal/store"
)

// SessionTTL 是会话有效期（30 天滑动）。
const SessionTTL = 30 * 24 * time.Hour

const maxLoginFails = 5

var (
	ErrDuplicateUsername = errors.New("duplicate_username")
	ErrBadCredentials    = errors.New("bad_credentials")
	ErrLocked            = errors.New("account_locked")
	ErrInactive          = errors.New("account_inactive")
	ErrValidation        = errors.New("invalid_input")
	ErrBadPIN            = errors.New("bad_pin")
	ErrPINRequired       = errors.New("pin_required")
	ErrPINLocked         = errors.New("pin_locked")
	ErrInvalidCode       = errors.New("invalid_code")
	ErrWrongPassword     = errors.New("wrong_password")
	ErrCannotSwitch      = errors.New("cannot_switch")
)

var (
	usernameRe = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)
	pinRe      = regexp.MustCompile(`^[0-9]{4,6}$`)
)

// ValidUsername 判断用户名（小写化后）是否合法，供 handler 层细分错误码。
func ValidUsername(u string) bool {
	return usernameRe.MatchString(strings.ToLower(strings.TrimSpace(u)))
}

// ValidPIN 判断家长 PIN 码是否为 4–6 位纯数字。
func ValidPIN(pin string) bool {
	return pinRe.MatchString(pin)
}

// Service 承载注册/登录/登出与设备配对/切换。LockWindow 为失败锁定时长（测试可注入）。
type Service struct {
	DBs     *db.DBs
	Store   *store.Store
	Enqueue func(ledger.Op)

	LockWindow time.Duration
	Now        func() time.Time

	lockMu  sync.Mutex
	fails   map[string]int   // key → 连续失败次数
	lockedU map[string]int64 // key → 锁定截止（Unix 毫秒）

	codeMu      sync.Mutex
	pairCodes   map[string]childPairEntry
	inviteCodes map[string]parentInviteEntry
}

// hashPassword 用 bcrypt cost 10 散列。
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), 10)
	if err != nil {
		return "", fmt.Errorf("bcrypt: %w", err)
	}
	return string(b), nil
}

// CheckPassword 校验密码。
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// NewToken 生成 32 字节随机令牌：token 给客户端（base64url 43 字符），
// tokenHash = sha256(token) hex 入库/内存。
func NewToken() (token, tokenHash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("rand: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:]), nil
}

func (a *Service) lockWindow() time.Duration {
	if a.LockWindow <= 0 {
		return 10 * time.Minute
	}
	return a.LockWindow
}

func (a *Service) initLock() {
	a.lockMu.Lock()
	defer a.lockMu.Unlock()
	if a.fails == nil {
		a.fails = map[string]int{}
	}
	if a.lockedU == nil {
		a.lockedU = map[string]int64{}
	}
}

// Register 注册家长账号：建 family + parent 用户，并建立会话。
func (a *Service) Register(username, password, familyName string) (store.Session, error) {
	return a.RegisterWithOptions(username, password, familyName, "", "")
}

// RegisterWithOptions 注册新家庭家长账号，支持指定个人称呼与客户端 User-Agent。
func (a *Service) RegisterWithOptions(username, password, familyName, displayName, userAgent string) (store.Session, error) {
	uname := strings.ToLower(strings.TrimSpace(username))
	if !usernameRe.MatchString(uname) {
		return store.Session{}, ErrValidation
	}
	if len(password) < 8 {
		return store.Session{}, ErrValidation
	}
	familyName = strings.TrimSpace(familyName)
	if familyName == "" {
		familyName = "我们家"
	}
	disp := strings.TrimSpace(displayName)
	if disp == "" {
		disp = uname
	}

	hash, err := HashPassword(password)
	if err != nil {
		return store.Session{}, err
	}
	now := a.now().UnixMilli()

	var userID, familyID int64
	err = a.DBs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			"INSERT INTO families (name, created_at) VALUES (?,?)", familyName, now)
		if err != nil {
			return fmt.Errorf("insert family: %w", err)
		}
		if familyID, err = res.LastInsertId(); err != nil {
			return err
		}
		res, err = tx.Exec(
			`INSERT INTO users (family_id, role, username, password_hash, display_name, created_at)
			 VALUES (?,?,?,?,?,?)`,
			familyID, "parent", uname, hash, disp, now)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return ErrDuplicateUsername
			}
			return fmt.Errorf("insert user: %w", err)
		}
		userID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return store.Session{}, err
	}
	// 新家庭立即从 DB 建立内存快照（各项定价取列默认值），热路径立刻可用
	if err := a.Store.ReloadFamily(a.DBs, familyID); err != nil {
		slog.Error("注册后加载家庭快照失败，退回内置默认", "err", err, "family_id", familyID)
		a.Store.SetFamily(&store.FamilyConfig{FamilyID: familyID, Name: familyName, SingleCost: 5, DoubleCost: 7,
			PetAdoptCost: 30, PetFeedCost: 3, PetBathCost: 2, PetTreatCost: 5})
	}
	return a.establishSession(userID, familyID, "parent", 0, userAgent)
}

// RegisterWithInvite 使用家庭邀请码注册另一位家长并加入既有家庭。
func (a *Service) RegisterWithInvite(inviteCode, username, password, displayName, userAgent string) (store.Session, error) {
	uname := strings.ToLower(strings.TrimSpace(username))
	if !usernameRe.MatchString(uname) {
		return store.Session{}, ErrValidation
	}
	if len(password) < 8 {
		return store.Session{}, ErrValidation
	}
	disp := strings.TrimSpace(displayName)
	if disp == "" {
		disp = uname
	}

	entry, ok := a.takeParentInviteEntry(inviteCode)
	if !ok {
		return store.Session{}, ErrInvalidCode
	}

	hash, err := HashPassword(password)
	if err != nil {
		a.restoreParentInviteEntry(entry)
		return store.Session{}, err
	}
	now := a.now().UnixMilli()

	var userID int64
	err = a.DBs.WithTx(func(tx *sql.Tx) error {
		var one int64
		if err := tx.QueryRow("SELECT 1 FROM families WHERE id=?", entry.familyID).Scan(&one); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrInvalidCode
			}
			return err
		}
		res, err := tx.Exec(
			`INSERT INTO users (family_id, role, username, password_hash, display_name, created_at)
			 VALUES (?,?,?,?,?,?)`,
			entry.familyID, "parent", uname, hash, disp, now)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return ErrDuplicateUsername
			}
			return fmt.Errorf("insert invited parent: %w", err)
		}
		userID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		// 用户名冲突或临时 DB 错误时恢复邀请码，避免用户重填被白白消耗
		if !errors.Is(err, ErrInvalidCode) {
			a.restoreParentInviteEntry(entry)
		}
		return store.Session{}, err
	}
	return a.establishSession(userID, entry.familyID, "parent", 0, userAgent)
}

// Login 校验用户名密码；同账号连续失败 5 次锁定一个 LockWindow。
func (a *Service) Login(username, password string) (store.Session, error) {
	return a.LoginWithUA(username, password, "")
}

// LoginWithUA 校验用户名密码并记录登录设备 User-Agent。
func (a *Service) LoginWithUA(username, password, userAgent string) (store.Session, error) {
	uname := strings.ToLower(strings.TrimSpace(username))
	if uname == "" || password == "" {
		return store.Session{}, ErrValidation
	}
	a.initLock()

	a.lockMu.Lock()
	if until, locked := a.lockedU[uname]; locked {
		if a.now().UnixMilli() < until {
			a.lockMu.Unlock()
			return store.Session{}, ErrLocked
		}
		delete(a.lockedU, uname)
		delete(a.fails, uname)
	}
	a.lockMu.Unlock()

	var (
		userID, familyID   int64
		role, passwordHash string
		active             int64
	)
	err := a.DBs.Read.QueryRow(
		"SELECT id, family_id, role, password_hash, active FROM users WHERE username=?", uname,
	).Scan(&userID, &familyID, &role, &passwordHash, &active)
	if errors.Is(err, sql.ErrNoRows) {
		// 不区分"不存在"，避免用户名探测
		a.noteFail(uname)
		return store.Session{}, ErrBadCredentials
	}
	if err != nil {
		return store.Session{}, fmt.Errorf("查用户: %w", err)
	}
	if active == 0 {
		// 停用账号：明确告知（孩子知道自己是被停用的），不计失败次数
		return store.Session{}, ErrInactive
	}
	// 无密码孩子档案禁止通过密码接口登录
	if passwordHash == "" || !CheckPassword(passwordHash, password) {
		a.noteFail(uname)
		return store.Session{}, ErrBadCredentials
	}

	a.lockMu.Lock()
	delete(a.fails, uname)
	delete(a.lockedU, uname)
	a.lockMu.Unlock()

	return a.establishSession(userID, familyID, role, 0, userAgent)
}

// EstablishChildSession 为已通过配对码校验的独立孩子设备签发纯孩子会话（不可切回家长端）。
func (a *Service) EstablishChildSession(childID, familyID int64, userAgent string) (store.Session, error) {
	return a.establishSession(childID, familyID, "child", 0, userAgent)
}

// EnterKidMode 将当前家长会话降权切入指定孩子的共享设备视角。
func (a *Service) EnterKidMode(sess store.Session, childID int64) (store.Session, error) {
	if sess.Role != "parent" {
		return store.Session{}, ErrCannotSwitch
	}
	var one int64
	err := a.DBs.Read.QueryRow(
		"SELECT 1 FROM users WHERE id=? AND family_id=? AND role='child' AND active=1",
		childID, sess.FamilyID,
	).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Session{}, ErrValidation
	}
	if err != nil {
		return store.Session{}, fmt.Errorf("查孩子: %w", err)
	}

	now := a.now().UnixMilli()
	next := sess
	next.UserID = childID
	next.Role = "child"
	next.OwnerUserID = sess.UserID
	next.LastSeenAt = now
	if next.CreatedAt == 0 {
		next.CreatedAt = now
	}
	a.Store.PutSession(next)
	a.Enqueue(ledger.SessionUpsertOp{
		TokenHash:   next.TokenHash,
		UserID:      next.UserID,
		ExpiresAt:   next.ExpiresAt,
		CreatedAt:   next.CreatedAt,
		OwnerUserID: next.OwnerUserID,
		UserAgent:   next.UserAgent,
		LastSeenAt:  next.LastSeenAt,
	})
	return next, nil
}

// ExitKidMode 从共享设备孩子模式返回家长端（targetChildID=0）或切换至另一孩子（targetChildID>0）。
func (a *Service) ExitKidMode(sess store.Session, pin, password string, targetChildID int64) (store.Session, error) {
	if sess.OwnerUserID <= 0 {
		return store.Session{}, ErrCannotSwitch
	}
	a.initLock()
	pinKey := fmt.Sprintf("pin:%d", sess.FamilyID)

	a.lockMu.Lock()
	if until, locked := a.lockedU[pinKey]; locked {
		if a.now().UnixMilli() < until {
			a.lockMu.Unlock()
			return store.Session{}, ErrPINLocked
		}
		delete(a.lockedU, pinKey)
		delete(a.fails, pinKey)
	}
	a.lockMu.Unlock()

	var pinHash string
	if err := a.DBs.Read.QueryRow(
		"SELECT parent_pin_hash FROM families WHERE id=?", sess.FamilyID,
	).Scan(&pinHash); err != nil {
		return store.Session{}, fmt.Errorf("查家庭 PIN: %w", err)
	}

	var ownerPwHash string
	var ownerActive int64
	if err := a.DBs.Read.QueryRow(
		"SELECT password_hash, active FROM users WHERE id=?", sess.OwnerUserID,
	).Scan(&ownerPwHash, &ownerActive); err != nil {
		return store.Session{}, fmt.Errorf("查家长状态: %w", err)
	}
	if ownerActive == 0 {
		return store.Session{}, ErrInactive
	}

	if pinHash != "" {
		if pin == "" && password == "" {
			return store.Session{}, ErrPINRequired
		}
		ok := false
		if password != "" {
			ok = ownerPwHash != "" && CheckPassword(ownerPwHash, password)
		} else {
			ok = CheckPassword(pinHash, pin)
		}
		if !ok {
			a.noteFail(pinKey)
			return store.Session{}, ErrBadPIN
		}
		a.lockMu.Lock()
		delete(a.fails, pinKey)
		delete(a.lockedU, pinKey)
		a.lockMu.Unlock()
	}

	now := a.now().UnixMilli()
	next := sess
	next.LastSeenAt = now
	if next.CreatedAt == 0 {
		next.CreatedAt = now
	}
	if targetChildID > 0 {
		var one int64
		err := a.DBs.Read.QueryRow(
			"SELECT 1 FROM users WHERE id=? AND family_id=? AND role='child' AND active=1",
			targetChildID, sess.FamilyID,
		).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return store.Session{}, ErrValidation
		}
		if err != nil {
			return store.Session{}, fmt.Errorf("查目标孩子: %w", err)
		}
		next.UserID = targetChildID
		next.Role = "child"
	} else {
		next.UserID = sess.OwnerUserID
		next.Role = "parent"
		next.OwnerUserID = 0
	}

	a.Store.PutSession(next)
	a.Enqueue(ledger.SessionUpsertOp{
		TokenHash:   next.TokenHash,
		UserID:      next.UserID,
		ExpiresAt:   next.ExpiresAt,
		CreatedAt:   next.CreatedAt,
		OwnerUserID: next.OwnerUserID,
		UserAgent:   next.UserAgent,
		LastSeenAt:  next.LastSeenAt,
	})
	return next, nil
}

// ChangePassword 校验原密码后修改当前家长登录密码，踢出其他设备会话并保留当前会话。
func (a *Service) ChangePassword(sess store.Session, currentPw, newPw string) error {
	if len(newPw) < 8 {
		return ErrValidation
	}
	var currentHash string
	if err := a.DBs.Read.QueryRow(
		"SELECT password_hash FROM users WHERE id=? AND active=1", sess.UserID,
	).Scan(&currentHash); err != nil {
		return fmt.Errorf("查用户密码: %w", err)
	}
	if currentHash == "" || !CheckPassword(currentHash, currentPw) {
		return ErrWrongPassword
	}
	newHash, err := HashPassword(newPw)
	if err != nil {
		return err
	}
	err = a.DBs.WithTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE users SET password_hash=? WHERE id=?", newHash, sess.UserID); err != nil {
			return err
		}
		_, err := tx.Exec(
			"DELETE FROM sessions WHERE (user_id=? OR owner_user_id=?) AND token_hash != ?",
			sess.UserID, sess.UserID, sess.TokenHash,
		)
		return err
	})
	if err != nil {
		return err
	}
	a.Store.DeleteOtherSessionsForOwner(sess.UserID, sess.TokenHash)
	return nil
}

// CheckPairLock 检查该 IP 是否处于配对码失败锁定期间。
func (a *Service) CheckPairLock(ip string) bool {
	a.initLock()
	key := "pair:" + ip
	a.lockMu.Lock()
	defer a.lockMu.Unlock()
	if until, locked := a.lockedU[key]; locked {
		if a.now().UnixMilli() < until {
			return true
		}
		delete(a.lockedU, key)
		delete(a.fails, key)
	}
	return false
}

// NotePairFail 记录一次配对码失败；累计 5 次锁定一个 LockWindow。
func (a *Service) NotePairFail(ip string) {
	a.initLock()
	a.noteFail("pair:" + ip)
}

// ClearPairFail 配对成功后清除该 IP 的失败计数。
func (a *Service) ClearPairFail(ip string) {
	a.initLock()
	key := "pair:" + ip
	a.lockMu.Lock()
	delete(a.fails, key)
	delete(a.lockedU, key)
	a.lockMu.Unlock()
}

// Logout 删除会话（内存 + 异步落盘）。
func (a *Service) Logout(tokenHash string) {
	a.Store.DeleteSession(tokenHash)
	a.Enqueue(ledger.SessionDeleteOp{TokenHash: tokenHash})
}

func (a *Service) establishSession(userID, familyID int64, role string, ownerUserID int64, userAgent string) (store.Session, error) {
	token, tokenHash, err := NewToken()
	if err != nil {
		return store.Session{}, err
	}
	now := a.now().UnixMilli()
	sess := store.Session{
		TokenHash:   tokenHash,
		UserID:      userID,
		FamilyID:    familyID,
		Role:        role,
		ExpiresAt:   now + SessionTTL.Milliseconds(),
		OwnerUserID: ownerUserID,
		UserAgent:   userAgent,
		CreatedAt:   now,
		LastSeenAt:  now,
	}
	a.Store.PutSession(sess)
	a.Enqueue(ledger.SessionUpsertOp{
		TokenHash:   tokenHash,
		UserID:      userID,
		ExpiresAt:   sess.ExpiresAt,
		CreatedAt:   now,
		OwnerUserID: ownerUserID,
		UserAgent:   userAgent,
		LastSeenAt:  now,
	})
	// 会话载荷带 token 本体，供 handler 写 cookie；TokenHash 是持久身份。
	sess.TokenHash = tokenHash
	sess.Token = token
	return sess, nil
}

func (a *Service) noteFail(uname string) {
	a.lockMu.Lock()
	defer a.lockMu.Unlock()
	a.fails[uname]++
	if a.fails[uname] >= maxLoginFails {
		a.lockedU[uname] = a.now().Add(a.lockWindow()).UnixMilli()
		delete(a.fails, uname)
	}
}
