package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"good-habit/internal/auth"
	"good-habit/internal/store"
)

// POST /api/auth/register：注册家长账号并建立会话（支持受邀加入既有家庭）。
func (s *server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.authLimiter.Allow(s.clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "尝试太频繁，稍后再试")
		return
	}
	var body struct {
		Username        string `json:"username"`
		Password        string `json:"password"`
		FamilyNameSnake string `json:"family_name"`
		FamilyNameCamel string `json:"familyName"`
		DisplayNameS    string `json:"display_name"`
		DisplayNameC    string `json:"displayName"`
		InviteCodeS     string `json:"invite_code"`
		InviteCodeC     string `json:"inviteCode"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !auth.ValidUsername(body.Username) {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_username",
			"用户名需 3-32 位小写字母、数字或下划线")
		return
	}
	if len(body.Password) < 8 {
		writeErr(w, http.StatusUnprocessableEntity, "short_password", "密码至少 8 位")
		return
	}

	familyName := body.FamilyNameCamel
	if strings.TrimSpace(familyName) == "" {
		familyName = body.FamilyNameSnake
	}
	displayName := body.DisplayNameC
	if strings.TrimSpace(displayName) == "" {
		displayName = body.DisplayNameS
	}
	inviteCode := strings.TrimSpace(body.InviteCodeC)
	if inviteCode == "" {
		inviteCode = strings.TrimSpace(body.InviteCodeS)
	}

	ua := requestUserAgent(r)
	var (
		sess store.Session
		err  error
	)
	if inviteCode != "" {
		sess, err = s.deps.Auth.RegisterWithInvite(inviteCode, body.Username, body.Password, displayName, ua)
	} else {
		sess, err = s.deps.Auth.RegisterWithOptions(body.Username, body.Password, familyName, displayName, ua)
	}
	if err != nil {
		s.writeAuthErr(w, err)
		return
	}
	s.finishLogin(w, sess)
}

// POST /api/auth/login：登录（家长与老密码孩子账号统一入口）。
func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.authLimiter.Allow(s.clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "尝试太频繁，稍后再试")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	sess, err := s.deps.Auth.LoginWithUA(body.Username, body.Password, requestUserAgent(r))
	if err != nil {
		s.writeAuthErr(w, err)
		return
	}
	s.finishLogin(w, sess)
}

// POST /api/auth/pair-child：孩子独立设备用 6 位配对码免密加入。
func (s *server) handlePairChild(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.authLimiter.Allow(ip) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "尝试太频繁，稍后再试")
		return
	}
	if s.deps.Auth.CheckPairLock(ip) {
		writeErr(w, http.StatusConflict, "pair_locked", "配对码试错次数太多，请 10 分钟后再试")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	familyID, childID, ok := s.deps.Auth.ConsumeChildPairCode(body.Code)
	if !ok {
		s.deps.Auth.NotePairFail(ip)
		writeErr(w, http.StatusUnauthorized, "invalid_code", "配对码无效或已过期")
		return
	}
	var one int64
	err := s.deps.DBs.Read.QueryRow(
		"SELECT 1 FROM users WHERE id=? AND family_id=? AND role='child' AND active=1",
		childID, familyID,
	).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		s.deps.Auth.NotePairFail(ip)
		writeErr(w, http.StatusUnauthorized, "invalid_code", "孩子账号已停用或不存在")
		return
	}
	if err != nil {
		writeInternal(w, r, err, "校验孩子失败")
		return
	}
	s.deps.Auth.ClearPairFail(ip)
	sess, err := s.deps.Auth.EstablishChildSession(childID, familyID, requestUserAgent(r))
	if err != nil {
		writeInternal(w, r, err, "建立孩子会话失败")
		return
	}
	s.finishLogin(w, sess)
}

// GET /api/auth/invite-info?code=...：公开只读预览受邀家庭名（不消费邀请码）。
func (s *server) handleInviteInfo(w http.ResponseWriter, r *http.Request) {
	if !s.authLimiter.Allow(s.clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "尝试太频繁，稍后再试")
		return
	}
	code := r.URL.Query().Get("code")
	familyID, ok := s.deps.Auth.PeekParentInviteCode(code)
	if !ok {
		writeErr(w, http.StatusNotFound, "invalid_invite", "邀请码无效或已过期")
		return
	}
	famName := s.familyName(familyID)
	if famName == "" {
		writeErr(w, http.StatusNotFound, "invalid_invite", "邀请码无效或已过期")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"familyName": famName})
}

// POST /api/auth/enter-kid：家长在共享设备切入孩子模式（服务端降权会话）。
func (s *server) handleEnterKid(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		ChildID int64 `json:"childId"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	next, err := s.deps.Auth.EnterKidMode(sess, body.ChildID)
	if err != nil {
		s.writeAuthErr(w, err)
		return
	}
	user, ok := s.userPayload(next)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "internal", "切换后查不到孩子")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

// POST /api/auth/exit-kid：共享设备孩子模式返回家长端，或切换至另一孩子。
func (s *server) handleExitKid(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFrom(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthenticated", "请先登录")
		return
	}
	if sess.OwnerUserID <= 0 {
		writeErr(w, http.StatusForbidden, "cannot_switch", "当前设备无法切换模式")
		return
	}
	if !s.authLimiter.Allow(s.clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "尝试太频繁，稍后再试")
		return
	}
	var body struct {
		Pin      string `json:"pin"`
		Password string `json:"password"`
		ChildID  int64  `json:"childId"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	next, err := s.deps.Auth.ExitKidMode(sess, body.Pin, body.Password, body.ChildID)
	if err != nil {
		s.writeAuthErr(w, err)
		return
	}
	user, ok := s.userPayload(next)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthenticated", "会话已失效")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

// POST /api/auth/change-password：家长修改登录密码（自动踢出其他设备）。
func (s *server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if len(body.NewPassword) < 8 {
		writeErr(w, http.StatusUnprocessableEntity, "short_password", "新密码至少 8 位")
		return
	}
	if err := s.deps.Auth.ChangePassword(sess, body.CurrentPassword, body.NewPassword); err != nil {
		s.writeAuthErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/auth/logout：登出（幂等）。
func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if sess, ok := SessionFrom(r); ok {
		s.deps.Auth.Logout(sess.TokenHash)
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/me：当前用户信息。
func (s *server) handleMe(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFrom(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthenticated", "请先登录")
		return
	}
	user, ok := s.userPayload(sess)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthenticated", "会话已失效")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *server) finishLogin(w http.ResponseWriter, sess store.Session) {
	setSessionCookie(w, sess.Token, s.deps.Cfg.SecureCookie)
	user, ok := s.userPayload(sess)
	if !ok {
		// 会话刚建立，用户行必然存在；防御性兜底
		writeErr(w, http.StatusInternalServerError, "internal", "建会话后查不到用户")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (s *server) familyName(familyID int64) string {
	if fc := s.deps.Store.Family(familyID); fc != nil && fc.Name != "" {
		return fc.Name
	}
	var name string
	if err := s.deps.DBs.Read.QueryRow("SELECT name FROM families WHERE id=?", familyID).Scan(&name); err == nil {
		return name
	}
	return ""
}

func (s *server) hasParentPIN(familyID int64) bool {
	if fc := s.deps.Store.Family(familyID); fc != nil {
		return fc.HasParentPIN
	}
	var has int64
	if err := s.deps.DBs.Read.QueryRow("SELECT parent_pin_hash != '' FROM families WHERE id=?", familyID).Scan(&has); err == nil {
		return has == 1
	}
	return false
}

func (s *server) userPayload(sess store.Session) (map[string]any, bool) {
	var username, display, role string
	var familyID int64
	err := s.deps.DBs.Read.QueryRow(
		"SELECT username, display_name, role, family_id FROM users WHERE id=? AND active=1",
		sess.UserID,
	).Scan(&username, &display, &role, &familyID)
	if err != nil {
		return nil, false
	}

	canReturn := sess.OwnerUserID > 0
	var siblings []map[string]any
	if canReturn {
		rows, err := s.deps.DBs.Read.Query(
			"SELECT id, display_name FROM users WHERE family_id=? AND role='child' AND active=1 ORDER BY id",
			familyID,
		)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var cid int64
				var cname string
				if rows.Scan(&cid, &cname) == nil {
					siblings = append(siblings, map[string]any{"id": cid, "displayName": cname})
				}
			}
		}
	}

	payload := map[string]any{
		"id":                sess.UserID,
		"username":          username,
		"displayName":       display,
		"role":              role,
		"familyId":          familyID,
		"familyName":        s.familyName(familyID),
		"canReturnToParent": canReturn,
		"hasParentPin":      s.hasParentPIN(familyID),
	}
	if siblings != nil {
		payload["siblings"] = siblings
	}
	return payload, true
}

func (s *server) writeAuthErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrDuplicateUsername):
		writeErr(w, http.StatusConflict, "duplicate_username", "用户名已被占用")
	case errors.Is(err, auth.ErrValidation):
		writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "输入不合法")
	case errors.Is(err, auth.ErrBadCredentials):
		writeErr(w, http.StatusUnauthorized, "bad_credentials", "用户名或密码不对")
	case errors.Is(err, auth.ErrLocked):
		writeErr(w, http.StatusConflict, "account_locked", "失败次数太多，请稍后再试")
	case errors.Is(err, auth.ErrInactive):
		writeErr(w, http.StatusConflict, "account_inactive", "账号已停用")
	case errors.Is(err, auth.ErrBadPIN):
		writeErr(w, http.StatusUnauthorized, "bad_pin", "家长 PIN 码不对")
	case errors.Is(err, auth.ErrPINRequired):
		writeErr(w, http.StatusUnprocessableEntity, "pin_required", "请输入家长 PIN 码")
	case errors.Is(err, auth.ErrPINLocked):
		writeErr(w, http.StatusConflict, "pin_locked", "PIN 输错次数太多，请 10 分钟后再试")
	case errors.Is(err, auth.ErrInvalidCode):
		writeErr(w, http.StatusNotFound, "invalid_invite", "邀请码无效或已过期")
	case errors.Is(err, auth.ErrWrongPassword):
		writeErr(w, http.StatusUnauthorized, "wrong_password", "原密码不对")
	case errors.Is(err, auth.ErrCannotSwitch):
		writeErr(w, http.StatusForbidden, "cannot_switch", "当前设备无法切换模式")
	default:
		writeErr(w, http.StatusInternalServerError, "internal", "服务器开小差了")
	}
}
