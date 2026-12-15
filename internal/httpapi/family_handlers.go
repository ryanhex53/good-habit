package httpapi

import (
	"database/sql"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"good-habit/internal/auth"
	"good-habit/internal/ledger"
)

// GET /api/family：家庭资料、PIN 状态、引导状态、家长列表及当前活跃邀请码。
func (s *server) handleFamilyGet(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var name string
	var hasPIN int64
	if err := s.deps.DBs.Read.QueryRow(
		"SELECT name, parent_pin_hash != '' FROM families WHERE id=?", sess.FamilyID,
	).Scan(&name, &hasPIN); err != nil {
		writeInternal(w, r, err, "查家庭信息失败")
		return
	}

	type parentItem struct {
		ID          int64  `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		CreatedAt   int64  `json:"createdAt"`
		Self        bool   `json:"self"`
	}
	parents := []parentItem{}
	rows, err := s.deps.DBs.Read.Query(
		"SELECT id, username, display_name, created_at FROM users WHERE family_id=? AND role='parent' AND active=1 ORDER BY id",
		sess.FamilyID,
	)
	if err != nil {
		writeInternal(w, r, err, "查家长列表失败")
		return
	}
	for rows.Next() {
		var p parentItem
		if err := rows.Scan(&p.ID, &p.Username, &p.DisplayName, &p.CreatedAt); err != nil {
			rows.Close()
			writeInternal(w, r, err, "读家长列表失败")
			return
		}
		p.Self = p.ID == sess.UserID
		parents = append(parents, p)
	}
	rows.Close()

	var hasChildren, hasItems, hasPrizes, hasAchievements bool
	checkExists := func(q string) bool {
		var one int64
		return s.deps.DBs.Read.QueryRow(q, sess.FamilyID).Scan(&one) == nil
	}
	hasChildren = checkExists("SELECT 1 FROM users WHERE family_id=? AND role='child' AND active=1 LIMIT 1")
	hasItems = checkExists("SELECT 1 FROM reward_items WHERE family_id=? LIMIT 1")
	hasPrizes = checkExists("SELECT 1 FROM prizes WHERE family_id=? LIMIT 1")
	hasAchievements = checkExists("SELECT 1 FROM achievements WHERE family_id=? LIMIT 1")

	var activeInvite any = nil
	if code, exp, ok := s.deps.Auth.GetParentInviteForFamily(sess.FamilyID); ok {
		activeInvite = map[string]any{"code": code, "expiresAt": exp}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":              sess.FamilyID,
		"name":            name,
		"hasParentPin":    hasPIN == 1,
		"hasChildren":     hasChildren,
		"hasItems":        hasItems,
		"hasPrizes":       hasPrizes,
		"hasAchievements": hasAchievements,
		"parents":         parents,
		"activeInvite":    activeInvite,
	})
}

// PATCH /api/family：更新家庭名称和/或当前家长称呼。
func (s *server) handleFamilyUpdate(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		Name        *string `json:"name"`
		DisplayName *string `json:"displayName"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	var nextName, nextDisp *string
	if body.Name != nil {
		v := strings.TrimSpace(*body.Name)
		if v == "" || utf8.RuneCountInString(v) > 30 {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "家庭名需为 1–30 个字")
			return
		}
		nextName = &v
	}
	if body.DisplayName != nil {
		v := strings.TrimSpace(*body.DisplayName)
		if v == "" || utf8.RuneCountInString(v) > 20 {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_display_name", "个人称呼需为 1–20 个字")
			return
		}
		nextDisp = &v
	}

	if nextName != nil || nextDisp != nil {
		err := s.deps.DBs.WithTx(func(tx *sql.Tx) error {
			if nextName != nil {
				if _, err := tx.Exec("UPDATE families SET name=? WHERE id=?", *nextName, sess.FamilyID); err != nil {
					return err
				}
			}
			if nextDisp != nil {
				if _, err := tx.Exec("UPDATE users SET display_name=? WHERE id=?", *nextDisp, sess.UserID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			writeInternal(w, r, err, "更新家庭资料失败")
			return
		}
		if nextName != nil {
			s.reloadFamily(w, r, sess.FamilyID)
		}
	}

	var curName, curDisp string
	if err := s.deps.DBs.Read.QueryRow("SELECT name FROM families WHERE id=?", sess.FamilyID).Scan(&curName); err != nil {
		writeInternal(w, r, err, "回读家庭名失败")
		return
	}
	if err := s.deps.DBs.Read.QueryRow("SELECT display_name FROM users WHERE id=?", sess.UserID).Scan(&curDisp); err != nil {
		writeInternal(w, r, err, "回读个人称呼失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": curName, "displayName": curDisp})
}

// PUT /api/family/pin：设置/修改（4–6 位数字）或清除（空串）家长 PIN。
func (s *server) handleFamilyPINPut(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		Pin string `json:"pin"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	pin := strings.TrimSpace(body.Pin)
	var hash string
	if pin != "" {
		if !auth.ValidPIN(pin) {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_pin", "家长 PIN 需为 4–6 位纯数字")
			return
		}
		var err error
		hash, err = auth.HashPassword(pin)
		if err != nil {
			writeInternal(w, r, err, "PIN 散列失败")
			return
		}
	}
	if err := s.deps.DBs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE families SET parent_pin_hash=? WHERE id=?", hash, sess.FamilyID)
		return err
	}); err != nil {
		writeInternal(w, r, err, "保存家长 PIN 失败")
		return
	}
	s.reloadFamily(w, r, sess.FamilyID)
	writeJSON(w, http.StatusOK, map[string]any{"hasParentPin": pin != ""})
}

// POST /api/family/invite-code：生成 24 小时一次性家庭邀请码（邀请另一位家长）。
func (s *server) handleFamilyInviteCreate(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	code, exp, err := s.deps.Auth.CreateParentInviteCode(sess.FamilyID, sess.UserID)
	if err != nil {
		writeInternal(w, r, err, "生成邀请码失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "expiresAt": exp})
}

// DELETE /api/family/invite-code：撤销当前活跃家庭邀请码。
func (s *server) handleFamilyInviteDelete(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	s.deps.Auth.RevokeParentInviteForFamily(sess.FamilyID)
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/sessions：列出本家庭活跃设备会话。
func (s *server) handleSessionsList(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	nowMs := time.Now().UnixMilli()
	list := s.deps.Store.SessionsForFamily(sess.FamilyID, nowMs)

	names := map[int64]string{}
	rows, err := s.deps.DBs.Read.Query("SELECT id, display_name FROM users WHERE family_id=?", sess.FamilyID)
	if err == nil {
		for rows.Next() {
			var id int64
			var disp string
			if rows.Scan(&id, &disp) == nil {
				names[id] = disp
			}
		}
		rows.Close()
	}

	type sessionItem struct {
		ID         string `json:"id"`
		UserID     int64  `json:"userId"`
		UserName   string `json:"userName"`
		Role       string `json:"role"`
		OwnerName  string `json:"ownerName"`
		ActingAs   string `json:"actingAs"`
		Device     string `json:"device"`
		CreatedAt  int64  `json:"createdAt"`
		LastSeenAt int64  `json:"lastSeenAt"`
		Current    bool   `json:"current"`
	}
	items := make([]sessionItem, 0, len(list))
	for _, st := range list {
		prefix := st.TokenHash
		if len(prefix) > 16 {
			prefix = prefix[:16]
		}
		ownerName := ""
		actingAs := ""
		userName := names[st.UserID]
		if st.OwnerUserID > 0 {
			ownerName = names[st.OwnerUserID]
			actingAs = userName
		}
		items = append(items, sessionItem{
			ID:         prefix,
			UserID:     st.UserID,
			UserName:   userName,
			Role:       st.Role,
			OwnerName:  ownerName,
			ActingAs:   actingAs,
			Device:     deviceLabel(st.UserAgent),
			CreatedAt:  st.CreatedAt,
			LastSeenAt: st.LastSeenAt,
			Current:    st.TokenHash == sess.TokenHash,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Current != items[j].Current {
			return items[i].Current
		}
		return items[i].LastSeenAt > items[j].LastSeenAt
	})
	writeJSON(w, http.StatusOK, map[string]any{"sessions": items})
}

// DELETE /api/sessions/{id}：按 16 位哈希前缀下线非当前设备会话。
func (s *server) handleSessionDelete(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	idPrefix := r.PathValue("id")
	if len(idPrefix) != 16 {
		writeErr(w, http.StatusNotFound, "not_found", "设备会话不存在")
		return
	}
	if strings.HasPrefix(sess.TokenHash, idPrefix) {
		writeErr(w, http.StatusUnprocessableEntity, "cannot_revoke_current", "不能在此处下线当前设备，请使用退出登录")
		return
	}
	fullHash, ok := s.deps.Store.DeleteSessionByPrefix(sess.FamilyID, idPrefix)
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found", "设备会话不存在")
		return
	}
	s.deps.Enqueue(ledger.SessionDeleteOp{TokenHash: fullHash})
	w.WriteHeader(http.StatusNoContent)
}
