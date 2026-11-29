package httpapi

import (
	"database/sql"
	"net/http"
)

// GET /api/pet-config：读家庭宠物定价（DB 读，注册后即可用；默认 30/3/2/5 来自迁移默认值）。
func (s *server) handlePetConfigGet(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var adopt, feed, bath, treat int64
	err := s.deps.DBs.Read.QueryRow(
		"SELECT pet_adopt_cost, pet_feed_cost, pet_bath_cost, pet_treat_cost FROM families WHERE id=?", sess.FamilyID,
	).Scan(&adopt, &feed, &bath, &treat)
	if err != nil {
		writeInternal(w, r, err, "查宠物定价失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"adopt": adopt, "feed": feed, "bath": bath, "treat": treat})
}

// PUT /api/pet-config：改宠物定价，各 1–999（四项互不约束，与转盘定价的单双约束不同）；
// 成功后 reloadFamily，孩子端随家庭快照整体替换生效。
func (s *server) handlePetConfigPut(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		Adopt int64 `json:"adopt"`
		Feed  int64 `json:"feed"`
		Bath  int64 `json:"bath"`
		Treat int64 `json:"treat"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Adopt < 1 || body.Adopt > 999 ||
		body.Feed < 1 || body.Feed > 999 ||
		body.Bath < 1 || body.Bath > 999 ||
		body.Treat < 1 || body.Treat > 999 {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_cost",
			"每项价格需在 1–999 之间")
		return
	}
	err := s.deps.DBs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(
			"UPDATE families SET pet_adopt_cost=?, pet_feed_cost=?, pet_bath_cost=?, pet_treat_cost=? WHERE id=?",
			body.Adopt, body.Feed, body.Bath, body.Treat, sess.FamilyID)
		return err
	})
	if err != nil {
		writeInternal(w, r, err, "更新宠物定价失败")
		return
	}
	s.reloadFamily(w, r, sess.FamilyID)
	writeJSON(w, http.StatusOK, map[string]any{"adopt": body.Adopt, "feed": body.Feed, "bath": body.Bath, "treat": body.Treat})
}
