package httpapi

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"good-habit/internal/auth"
)

// childView 是孩子管理 API 的响应形状。
type childView struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Balance     int64  `json:"balance"`
	Active      bool   `json:"active"`
	HasPassword bool   `json:"hasPassword"`
	DeviceCount int    `json:"deviceCount"`
}

func (s *server) childDeviceCounts(familyID int64) map[int64]int {
	counts := map[int64]int{}
	for _, sess := range s.deps.Store.SessionsForFamily(familyID, time.Now().UnixMilli()) {
		if sess.OwnerUserID == 0 && sess.Role == "child" {
			counts[sess.UserID]++
		}
	}
	return counts
}

// GET /api/children：本家庭全部孩子（含停用，余额读内存）。
func (s *server) handleChildrenList(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	rows, err := s.deps.DBs.Read.Query(
		"SELECT id, username, display_name, active, password_hash != '' FROM users WHERE family_id=? AND role='child' ORDER BY id",
		sess.FamilyID)
	if err != nil {
		writeInternal(w, r, err, "查孩子失败")
		return
	}
	defer rows.Close()
	devCounts := s.childDeviceCounts(sess.FamilyID)
	views := []childView{}
	for rows.Next() {
		var v childView
		var active, hasPw int64
		if err := rows.Scan(&v.ID, &v.Username, &v.DisplayName, &active, &hasPw); err != nil {
			writeInternal(w, r, err, "读孩子失败")
			return
		}
		v.Active = active == 1
		v.HasPassword = hasPw == 1
		v.DeviceCount = devCounts[v.ID]
		v.Balance = s.deps.Store.Child(v.ID).Bal()
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"children": views})
}

func genChildUsername() (string, error) {
	raw := make([]byte, 5)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "kid_" + hex.EncodeToString(raw), nil
}

// POST /api/children：建孩子档案/子账号（支持仅填昵称免密创建，也兼容旧版用户名+密码创建）。
func (s *server) handleChildCreate(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.DisplayName = strings.TrimSpace(body.DisplayName)
	if body.DisplayName == "" || utf8.RuneCountInString(body.DisplayName) > 32 {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_display_name", "请填写 1–32 字孩子昵称")
		return
	}

	rawUser := strings.TrimSpace(body.Username)
	rawPw := body.Password
	var (
		username string
		hash     string
		err      error
	)
	if rawUser == "" && rawPw == "" {
		// 极简模式：自动生成内部唯一用户名，无密码（通过共享切换或设备配对码进入）
		username, err = genChildUsername()
		if err != nil {
			writeInternal(w, r, err, "生成内部标识失败")
			return
		}
	} else {
		// 兼容旧版：若任一字段非空，则两者均需满足原校验规则
		if !auth.ValidUsername(rawUser) {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_username", "用户名需 3-32 位小写字母、数字或下划线")
			return
		}
		if len(rawPw) < 8 {
			writeErr(w, http.StatusUnprocessableEntity, "short_password", "密码至少 8 位")
			return
		}
		username = strings.ToLower(rawUser)
		hash, err = auth.HashPassword(rawPw)
		if err != nil {
			writeInternal(w, r, err, "密码散列失败")
			return
		}
	}

	now := time.Now().UnixMilli()
	var childID int64
	err = s.deps.DBs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			`INSERT INTO users (family_id, role, username, password_hash, display_name, created_at)
			 VALUES (?,?,?,?,?,?)`,
			sess.FamilyID, "child", username, hash, body.DisplayName, now)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return auth.ErrDuplicateUsername
			}
			return err
		}
		childID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		s.writeAuthErr(w, err)
		return
	}
	s.deps.Store.Child(childID) // 就绪零值账户
	writeJSON(w, http.StatusOK, childView{
		ID: childID, Username: username,
		DisplayName: body.DisplayName, Balance: 0, Active: true,
		HasPassword: hash != "", DeviceCount: 0,
	})
}

// PATCH /api/children/{id}：改名/重置密码/停用（软删除）。
func (s *server) handleChildUpdate(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	childID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "孩子 ID 不合法")
		return
	}
	var body struct {
		DisplayName   *string `json:"displayName"`
		Password      string  `json:"password"`
		ClearPassword bool    `json:"clearPassword"`
		Active        *bool   `json:"active"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.DisplayName != nil && (strings.TrimSpace(*body.DisplayName) == "" || utf8.RuneCountInString(strings.TrimSpace(*body.DisplayName)) > 32) {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_display_name", "昵称需为 1–32 字")
		return
	}
	if body.Password != "" && len(body.Password) < 8 {
		writeErr(w, http.StatusUnprocessableEntity, "short_password", "密码至少 8 位")
		return
	}

	// 归属校验（跨家庭一律 404）
	var uname, disp string
	var active int64
	err = s.deps.DBs.Read.QueryRow(
		"SELECT username, display_name, active FROM users WHERE id=? AND family_id=? AND role='child'",
		childID, sess.FamilyID,
	).Scan(&uname, &disp, &active)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not_found", "孩子不存在")
		return
	}
	if err != nil {
		writeInternal(w, r, err, "查孩子失败")
		return
	}

	var newHash *string
	if body.Password != "" {
		h, err := auth.HashPassword(body.Password)
		if err != nil {
			writeInternal(w, r, err, "密码散列失败")
			return
		}
		newHash = &h
	}
	deactivate := body.Active != nil && !*body.Active

	err = s.deps.DBs.WithTx(func(tx *sql.Tx) error {
		if body.DisplayName != nil {
			if _, err := tx.Exec("UPDATE users SET display_name=? WHERE id=?", strings.TrimSpace(*body.DisplayName), childID); err != nil {
				return err
			}
		}
		if newHash != nil {
			if _, err := tx.Exec("UPDATE users SET password_hash=? WHERE id=?", *newHash, childID); err != nil {
				return err
			}
			// 重置密码即踢下线（与停用同一安全语义）
			if _, err := tx.Exec("DELETE FROM sessions WHERE user_id=?", childID); err != nil {
				return err
			}
		} else if body.ClearPassword {
			if _, err := tx.Exec("UPDATE users SET password_hash='' WHERE id=?", childID); err != nil {
				return err
			}
		}
		if body.Active != nil {
			v := int64(1)
			if !*body.Active {
				v = 0
			}
			if _, err := tx.Exec("UPDATE users SET active=? WHERE id=?", v, childID); err != nil {
				return err
			}
			if deactivate {
				// 停用即踢下线：清 DB 会话（内存态随后清）
				if _, err := tx.Exec("DELETE FROM sessions WHERE user_id=?", childID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		writeInternal(w, r, err, "更新孩子失败")
		return
	}
	if deactivate {
		s.deps.Store.DeleteSessionsForUser(childID)
	}
	if newHash != nil {
		s.deps.Store.DeleteSessionsForUser(childID)
	}
	if body.Active != nil && *body.Active {
		// 恢复启用：停用期间无任何写入（孩子无会话、earn 校验 active=1），
		// DB 即权威——从 DB 水化热状态，防止重启后懒创建的零值账户覆盖真实余额。
		s.hydrateChild(childID)
	}

	// 回读构造响应（写后读，同步事务已提交）
	var v childView
	var act, hasPw int64
	err = s.deps.DBs.Read.QueryRow(
		"SELECT id, username, display_name, active, password_hash != '' FROM users WHERE id=?", childID,
	).Scan(&v.ID, &v.Username, &v.DisplayName, &act, &hasPw)
	if err != nil {
		writeInternal(w, r, err, "回读孩子失败")
		return
	}
	v.Active = act == 1
	v.HasPassword = hasPw == 1
	v.DeviceCount = s.childDeviceCounts(sess.FamilyID)[v.ID]
	v.Balance = s.deps.Store.Child(childID).Bal()
	writeJSON(w, http.StatusOK, v)
}

// POST /api/children/{id}/pair-code：为孩子生成 6 位一次性独立设备配对码。
func (s *server) handleChildPairCode(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	childID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "孩子 ID 不合法")
		return
	}
	var one int64
	err = s.deps.DBs.Read.QueryRow(
		"SELECT 1 FROM users WHERE id=? AND family_id=? AND role='child' AND active=1",
		childID, sess.FamilyID,
	).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "not_found", "孩子不存在或已停用")
		return
	}
	if err != nil {
		writeInternal(w, r, err, "查孩子失败")
		return
	}
	code, expiresAt, err := s.deps.Auth.CreateChildPairCode(sess.FamilyID, childID)
	if err != nil {
		writeInternal(w, r, err, "生成配对码失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "expiresAt": expiresAt})
}

// hydrateChild 从 DB 重建孩子的内存热状态（余额/待选局/待发放数/当前宠物/成就标记）。
// 使用场景：恢复启用（停用期间无任何写入，DB 为唯一权威）。
func (s *server) hydrateChild(childID int64) {
	var bal int64
	if err := s.deps.DBs.Read.QueryRow(
		"SELECT balance FROM users WHERE id=?", childID).Scan(&bal); err != nil {
		slog.Error("水化孩子余额失败", "err", err, "child_id", childID)
	}
	var unful int64
	if err := s.deps.DBs.Read.QueryRow(
		"SELECT COUNT(*) FROM draws WHERE child_id=? AND state='completed' AND fulfilled_at IS NULL",
		childID).Scan(&unful); err != nil {
		slog.Error("水化待发放数失败", "err", err, "child_id", childID)
	}
	var pendUUID string
	var pendDeadline sql.NullInt64
	_ = s.deps.DBs.Read.QueryRow(
		"SELECT uuid, created_at + 172800000 FROM draws WHERE child_id=? AND state='pending_choice' LIMIT 1",
		childID).Scan(&pendUUID, &pendDeadline)

	c := s.deps.Store.Child(childID)
	c.Lock()
	c.Balance = bal
	c.Unfulfilled = unful
	c.PendingUUID = pendUUID
	c.PendingDeadline = 0
	if pendDeadline.Valid {
		c.PendingDeadline = pendDeadline.Int64
	}
	c.Unlock()

	// 水化全部宠物：LoadPets 自己加孩子锁，必须在解锁后调用；失败只记日志，不阻塞恢复启用。
	if err := s.deps.Store.LoadPets(s.deps.DBs, childID); err != nil {
		slog.Error("水化宠物状态失败", "err", err, "child_id", childID)
	}

	// 水化成就标记：同样方式；失败只记日志，不阻塞恢复启用。
	if err := s.deps.Store.LoadAchievements(s.deps.DBs, childID); err != nil {
		slog.Error("水化成就标记失败", "err", err, "child_id", childID)
	}
}
