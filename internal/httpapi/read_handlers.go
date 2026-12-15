package httpapi

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"good-habit/internal/pets"
)

type guideItem struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Points int64  `json:"points"`
}

// GET /api/guide（child）：得分指南——只读快照（做什么能得分），只含适用于该孩子的项。
func (s *server) handleGuide(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	items := []guideItem{}
	if fc := s.deps.Store.Family(sess.FamilyID); fc != nil {
		for _, it := range fc.Items {
			if !it.AppliesTo(sess.UserID) {
				continue
			}
			items = append(items, guideItem{ID: it.ID, Title: it.Title, Points: it.Points})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GET /api/wheel（child）：转盘快照 + 余额 + 待选局。
func (s *server) handleWheel(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	fc := s.deps.Store.Family(sess.FamilyID)
	if fc == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"prizes": []any{}, "singleCost": 5, "doubleCost": 7,
			"balance": 0, "pending": nil,
		})
		return
	}

	c := s.deps.Store.Child(sess.UserID)
	c.Lock()
	bal := c.Balance
	pendingUUID := c.PendingUUID
	deadline := c.PendingDeadline
	c.Unlock()

	pending := any(nil)
	if pendingUUID != "" {
		// choices 行可能仍在组提交窗口内：Flush 后重查
		var p0, p1 struct {
			ID    int64
			Name  string
			Emoji string
		}
		q := `SELECT d.prize0_id, p0.name, p0.emoji, COALESCE(d.prize1_id, d.prize0_id), COALESCE(p1.name, p0.name), COALESCE(p1.emoji, p0.emoji)
			FROM draws d
			JOIN prizes p0 ON p0.id = d.prize0_id
			LEFT JOIN prizes p1 ON p1.id = d.prize1_id
			WHERE d.uuid=? AND d.family_id=?`
		err := s.deps.DBs.Read.QueryRow(q, pendingUUID, sess.FamilyID).
			Scan(&p0.ID, &p0.Name, &p0.Emoji, &p1.ID, &p1.Name, &p1.Emoji)
		if errors.Is(err, sql.ErrNoRows) && s.deps.Flush != nil {
			if ferr := s.deps.Flush(); ferr == nil {
				err = s.deps.DBs.Read.QueryRow(q, pendingUUID, sess.FamilyID).
					Scan(&p0.ID, &p0.Name, &p0.Emoji, &p1.ID, &p1.Name, &p1.Emoji)
			}
		}
		if err == nil {
			pending = map[string]any{
				"uuid":     pendingUUID,
				"deadline": deadline,
				"choices": []drawPrize{
					{ID: p0.ID, Name: p0.Name, Emoji: p0.Emoji},
					{ID: p1.ID, Name: p1.Name, Emoji: p1.Emoji},
				},
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			writeInternal(w, r, err, "查待选局失败")
			return
		}
	}

	prizes := []drawPrize{}
	for _, p := range fc.Prizes {
		prizes = append(prizes, drawPrize{ID: p.ID, Name: p.Name, Emoji: p.Emoji})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"prizes":     prizes,
		"singleCost": fc.SingleCost,
		"doubleCost": fc.DoubleCost,
		"balance":    bal,
		"pending":    pending,
	})
}

// overviewPet 是家长总览里每个孩子的一只宠物摘要：
// 只含家长卡要展示的字段，数值取 Derive 推导值。
type overviewPet struct {
	UUID            string `json:"uuid"`
	Name            string `json:"name"`
	Species         string `json:"species"`
	SpeciesName     string `json:"speciesName"`
	Breed           string `json:"breed"`
	Variant         string `json:"variant"`
	VariantName     string `json:"variantName"`
	Rarity          int    `json:"rarity"` // 0 普通 / 1 稀有 / 2 超稀有
	PersonalityName string `json:"personalityName"`
	Stage           int    `json:"stage"`
	StageName       string `json:"stageName"`
	Sick            bool   `json:"sick"`
}

// GET /api/overview（parent）：各孩子余额/待发放/待选 + 今日得分笔数（内存直读）。
func (s *server) handleOverview(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	rows, err := s.deps.DBs.Read.Query(
		"SELECT id, display_name FROM users WHERE family_id=? AND role='child' AND active=1 ORDER BY id",
		sess.FamilyID)
	if err != nil {
		writeInternal(w, r, err, "查孩子失败")
		return
	}
	type ovChild struct {
		ID          int64         `json:"id"`
		DisplayName string        `json:"displayName"`
		Balance     int64         `json:"balance"`
		Unfulfilled int64         `json:"unfulfilled"`
		HasPending  bool          `json:"hasPending"`
		Pets        []overviewPet `json:"pets"` // 空切片 = 还没领养宠物
	}
	children := []ovChild{}
	now := time.Now().UnixMilli()
	for rows.Next() {
		var c ovChild
		if err := rows.Scan(&c.ID, &c.DisplayName); err != nil {
			rows.Close()
			writeInternal(w, r, err, "读孩子失败")
			return
		}
		c.Pets = []overviewPet{}
		acct := s.deps.Store.Child(c.ID)
		bal, pending, unful := acct.Stats()
		c.Balance, c.Unfulfilled, c.HasPending = bal, unful, pending != ""
		// 宠物摘要：child.mu 内直读内存态 + 惰性推导（与 GET /api/pet 同语义，不落库）
		acct.Lock()
		for _, st := range acct.Pets {
			d := pets.Derive(st, now)
			sp, _ := pets.SpeciesByKey(st.Species)
			va, _ := pets.VariantByKey(st.Species, st.Breed, st.Variant)
			pa, _ := pets.PersonalityByKey(st.Personality)
			c.Pets = append(c.Pets, overviewPet{
				UUID:            st.UUID,
				Name:            st.Name,
				Species:         st.Species,
				SpeciesName:     sp.Name,
				Breed:           st.Breed,
				Variant:         st.Variant,
				VariantName:     va.Name,
				Rarity:          va.Rarity,
				PersonalityName: pa.Name,
				Stage:           d.Stage,
				StageName:       pets.StageName(d.Stage),
				Sick:            d.Sick,
			})
		}
		acct.Unlock()
		children = append(children, c)
	}
	rows.Close()
	writeJSON(w, http.StatusOK, map[string]any{
		"children":   children,
		"todayEarns": s.deps.Store.EarnsToday(sess.FamilyID, s.dayKey()),
	})
}

type ledgerRow struct {
	ID           int64  `json:"id"`
	CreatedAt    int64  `json:"createdAt"`
	Kind         string `json:"kind"`
	Delta        int64  `json:"delta"`
	BalanceAfter int64  `json:"balanceAfter"`
	ItemTitle    string `json:"itemTitle"`
	PrizeName    string `json:"prizeName"`
	Mode         string `json:"mode"`
	Note         string `json:"note"`
	PetAction    string `json:"petAction"` // 宠物动作 adopt/feed/bath/treat；其余行为空串
	ChildName    string `json:"childName"` // 家长端「全部孩子」视图里标注是哪个孩子
	ActorName    string `json:"actorName"` // 登记/调整操作人称呼（历史行为空串）
	Device       string `json:"device"`    // 由 user_agent 解析出的短设备标签；原始 UA 不出 API
}

// 账单 kind 白名单：?kind= 只允许这些值，其余 422。
var ledgerKinds = map[string]bool{"earn": true, "draw": true, "adjust": true, "pet": true, "achievement": true}

// GET /api/ledger：积分账单（child 自动限定自己；parent 可 ?childId= 查全家）。
// 游标分页：?before=<id>&limit=30（≤100），nextBefore 为下一页游标（尾页 null）。
// 可选 ?kind=<earn|draw|adjust|pet|achievement> 只看某一类；行可能滞后一个组提交窗口
// （≤15ms 量级），设计文档 §4.9 已声明。
func (s *server) handleLedger(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFrom(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthenticated", "请先登录")
		return
	}

	kind := ""
	if q := r.URL.Query().Get("kind"); q != "" {
		if !ledgerKinds[q] {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "kind 不合法")
			return
		}
		kind = q
	}

	childID := int64(0)
	if sess.Role == "child" {
		childID = sess.UserID
	} else if q := r.URL.Query().Get("childId"); q != "" {
		v, err := strconv.ParseInt(q, 10, 64)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "childId 不合法")
			return
		}
		childID = v
	}
	before := int64(0)
	if q := r.URL.Query().Get("before"); q != "" {
		v, err := strconv.ParseInt(q, 10, 64)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "before 不合法")
			return
		}
		before = v
	}
	limit := 30
	if q := r.URL.Query().Get("limit"); q != "" {
		v, err := strconv.Atoi(q)
		if err != nil || v < 1 {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "limit 不合法")
			return
		}
		if v > 100 {
			v = 100
		}
		limit = v
	}

	q := `SELECT l.id, l.created_at, l.kind, l.delta, l.balance_after, COALESCE(l.note, ''),
	       COALESCE(l.pet_action, ''), COALESCE(ri.title, ''), COALESCE(d.mode, ''), COALESCE(p.name, ''), COALESCE(u.display_name, ''),
	       COALESCE(au.display_name, ''), l.user_agent
	FROM ledger l
	LEFT JOIN reward_items ri ON ri.id = l.ref_reward_item_id
	LEFT JOIN draws d         ON d.id  = l.ref_draw_id
	LEFT JOIN prizes p        ON p.id = CASE WHEN d.mode='single' THEN d.prize0_id
	                                         WHEN d.picked=1    THEN d.prize1_id
	                                         ELSE d.prize0_id END
	LEFT JOIN users u         ON u.id = l.child_id
	LEFT JOIN users au        ON au.id = l.actor_user_id
	WHERE l.family_id = ? AND (? = 0 OR l.child_id = ?) AND (? = 0 OR l.id < ?) AND (? = '' OR l.kind = ?)
	ORDER BY l.id DESC LIMIT ?`
	rows, err := s.deps.DBs.Read.Query(q, sess.FamilyID, childID, childID, before, before, kind, kind, limit+1)
	if err != nil {
		writeInternal(w, r, err, "查账单失败")
		return
	}
	defer rows.Close()
	list := []ledgerRow{}
	for rows.Next() {
		var v ledgerRow
		var ua string
		if err := rows.Scan(&v.ID, &v.CreatedAt, &v.Kind, &v.Delta, &v.BalanceAfter,
			&v.Note, &v.PetAction, &v.ItemTitle, &v.Mode, &v.PrizeName, &v.ChildName, &v.ActorName, &ua); err != nil {
			writeInternal(w, r, err, "读账单失败")
			return
		}
		v.Device = deviceLabel(ua)
		list = append(list, v)
	}

	nextBefore := any(nil)
	if len(list) > limit {
		list = list[:limit]
		nextBefore = list[len(list)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": list, "nextBefore": nextBefore})
}

// GET /api/draws?state=unfulfilled&childId=（parent）：待发放/全部抽奖列表。
func (s *server) handleDrawsList(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	childID := int64(0)
	if q := r.URL.Query().Get("childId"); q != "" {
		v, err := strconv.ParseInt(q, 10, 64)
		if err != nil {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "childId 不合法")
			return
		}
		childID = v
	}
	unfulfilled := r.URL.Query().Get("state") == "unfulfilled"

	q := `SELECT d.uuid, u.display_name, d.mode, d.cost, d.state,
	          COALESCE(d.fulfilled_at, 0), d.created_at, COALESCE(p.name, '')
	FROM draws d
	JOIN users u ON u.id = d.child_id
	LEFT JOIN prizes p ON p.id = CASE WHEN d.picked=1 THEN d.prize1_id ELSE d.prize0_id END
	WHERE d.family_id = ? AND (? = 0 OR d.child_id = ?)`
	args := []any{sess.FamilyID, childID, childID}
	if unfulfilled {
		q += " AND d.state='completed' AND d.fulfilled_at IS NULL"
	}
	q += " ORDER BY d.id DESC LIMIT 200"

	rows, err := s.deps.DBs.Read.Query(q, args...)
	if err != nil {
		writeInternal(w, r, err, "查抽奖失败")
		return
	}
	defer rows.Close()
	type drawListItem struct {
		UUID        string `json:"uuid"`
		ChildName   string `json:"childName"`
		Mode        string `json:"mode"`
		Cost        int64  `json:"cost"`
		PrizeName   string `json:"prizeName"`
		State       string `json:"state"`
		FulfilledAt int64  `json:"fulfilledAt"`
		CreatedAt   int64  `json:"createdAt"`
	}
	list := []drawListItem{}
	for rows.Next() {
		var v drawListItem
		if err := rows.Scan(&v.UUID, &v.ChildName, &v.Mode, &v.Cost, &v.State,
			&v.FulfilledAt, &v.CreatedAt, &v.PrizeName); err != nil {
			writeInternal(w, r, err, "读抽奖失败")
			return
		}
		list = append(list, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"draws": list})
}
