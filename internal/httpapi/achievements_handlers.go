package httpapi

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"good-habit/internal/db"
	"good-habit/internal/ledger"
	"good-habit/internal/pets"
	"good-habit/internal/store"
)

// achievementService 承载成就的读库、组提交入队与写后读屏障。
type achievementService struct {
	store   *store.Store
	dbs     *db.DBs
	enqueue func(ledger.Op)
	flush   func() error
}

func newAchievementService(deps Deps) *achievementService {
	return &achievementService{
		store:   deps.Store,
		dbs:     deps.DBs,
		enqueue: deps.Enqueue,
		flush:   deps.Flush,
	}
}

// childProgress 是成就视图里单个孩子的进度行。
type childProgress struct {
	ChildID    int64  `json:"childId"`
	AchievedAt *int64 `json:"achievedAt"` // nil = 未达成
	Progress   int64  `json:"progress"`   // min(当前值, N)
	Applicable bool   `json:"applicable"` // false = 该孩子记不了这项积分项（界面显示「不适用」）
}

// achievementView 是家长端成就管理视图（JSON 字段名逐字 camelCase，设计文档 §6.6）。
type achievementView struct {
	ID                 int64           `json:"id"`
	Title              string          `json:"title"`
	ConditionType      string          `json:"conditionType"`
	ConditionValue     int64           `json:"conditionValue"`
	RefRewardItemID    *int64          `json:"refRewardItemId"` // 仅 item_count，其余 null
	RefRewardItemTitle *string         `json:"refRewardItemTitle"`
	RefSpecies         *string         `json:"refSpecies"` // 仅 collection_*，其余 null
	RefSpeciesName     *string         `json:"refSpeciesName"`
	RewardPoints       int64           `json:"rewardPoints"`
	Active             bool            `json:"active"`
	Summary            string          `json:"summary"`
	Children           []childProgress `json:"children"`
}

// summaryOf 条件摘要文案（管理页卡片展示；「全部」分支按物种图鉴格数判定）。
func summaryOf(a store.Achievement) string {
	switch a.ConditionType {
	case "item_count":
		return fmt.Sprintf("累计获得「%s」%d 次", a.RefRewardItemTitle, a.ConditionValue)
	case "adult_pets":
		return fmt.Sprintf("养到成年 %d 只", a.ConditionValue)
	case "total_earn_points":
		return fmt.Sprintf("累计得分 %d 分", a.ConditionValue)
	case "collection_adult", "collection_adopted":
		sp, _ := pets.SpeciesByKey(a.RefSpecies)
		total := int64(pets.SpeciesTotal(a.RefSpecies))
		if total > 0 && a.ConditionValue == total {
			if a.ConditionType == "collection_adult" {
				return fmt.Sprintf("把%s的全部 %d 种都养到成年", sp.Name, total)
			}
			return fmt.Sprintf("集齐%s的全部 %d 种", sp.Name, total)
		}
		if a.ConditionType == "collection_adult" {
			return fmt.Sprintf("集齐%s的 %d 种（养到成年）", sp.Name, a.ConditionValue)
		}
		return fmt.Sprintf("集齐%s的 %d 种（领养到即算）", sp.Name, a.ConditionValue)
	}
	return ""
}

// achievementViewOf 家庭快照里的成就 → 视图（Children 本任务恒为空数组，Task 6 换真实进度）。
func achievementViewOf(a store.Achievement) achievementView {
	v := achievementView{
		ID:             a.ID,
		Title:          a.Title,
		ConditionType:  a.ConditionType,
		ConditionValue: a.ConditionValue,
		RewardPoints:   a.RewardPoints,
		Active:         a.Active,
		Summary:        summaryOf(a),
		Children:       []childProgress{},
	}
	if a.RefRewardItemID != 0 {
		id := a.RefRewardItemID
		title := a.RefRewardItemTitle
		v.RefRewardItemID = &id
		v.RefRewardItemTitle = &title
	}
	if a.RefSpecies != "" {
		species := a.RefSpecies
		v.RefSpecies = &species
		name := ""
		if sp, ok := pets.SpeciesByKey(a.RefSpecies); ok {
			name = sp.Name
		}
		v.RefSpeciesName = &name
	}
	return v
}

// validAchievementTitle 名称校验：trim 后 1–30 个 rune 且不含控制字符（emoji 按码点计 1）。
func validAchievementTitle(s string) (string, bool) {
	title := strings.TrimSpace(s)
	n := utf8.RuneCountInString(title)
	if n < 1 || n > 30 {
		return title, false
	}
	for _, r := range title {
		if unicode.IsControl(r) {
			return title, false
		}
	}
	return title, true
}

// isConditionType 是否五种条件类型之一（标识符逐字，设计文档 §7）。
func isConditionType(t string) bool {
	switch t {
	case "item_count", "adult_pets", "total_earn_points", "collection_adult", "collection_adopted":
		return true
	}
	return false
}

// isCollectionType 是否图鉴收集类。
func isCollectionType(t string) bool {
	return t == "collection_adult" || t == "collection_adopted"
}

// POST /api/achievements：创建，返回成就视图。
func (s *server) handleAchievementCreate(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		Title           string `json:"title"`
		ConditionType   string `json:"conditionType"`
		ConditionValue  int64  `json:"conditionValue"`
		RefRewardItemID int64  `json:"refRewardItemId"`
		RefSpecies      string `json:"refSpecies"`
		RewardPoints    int64  `json:"rewardPoints"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	title, ok := validAchievementTitle(body.Title)
	if !ok {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_title", "成就名称需为 1–30 个字，且不含换行等控制字符")
		return
	}
	if body.RewardPoints < 1 || body.RewardPoints > 100000 {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_reward_points", "奖励积分须为 1~100000 的正整数")
		return
	}
	if !isConditionType(body.ConditionType) {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_condition_type", "条件类型不合法")
		return
	}
	// 物种与类型的互斥：收集类必填且在目录内；其余类型不许带
	if isCollectionType(body.ConditionType) {
		if _, ok := pets.SpeciesByKey(body.RefSpecies); !ok {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_species", "请选择目标物种")
			return
		}
	} else if body.RefSpecies != "" {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_species", "该条件类型不带目标物种")
		return
	}
	// N：基础三类 1..1,000,000；收集两类 1..该物种图鉴格数
	max := int64(1000000)
	if isCollectionType(body.ConditionType) {
		max = int64(pets.SpeciesTotal(body.RefSpecies))
	}
	if body.ConditionValue < 1 || body.ConditionValue > max {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_condition_value", "数值超出允许范围")
		return
	}
	// 积分项与类型的互斥：仅 item_count 可带且必带
	if body.ConditionType == "item_count" {
		if body.RefRewardItemID == 0 {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_condition", "该条件需要选择目标积分项")
			return
		}
	} else if body.RefRewardItemID != 0 {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_condition", "该条件类型不带目标积分项")
		return
	}
	// 目标积分项：先归属（跨家庭 404），再启用状态
	if body.RefRewardItemID != 0 {
		if !s.owned(w, r, "reward_items", body.RefRewardItemID, sess.FamilyID) {
			return
		}
		var active int64
		if err := s.deps.DBs.Read.QueryRow(
			"SELECT active FROM reward_items WHERE id=?", body.RefRewardItemID).Scan(&active); err != nil {
			writeInternal(w, r, err, "查积分项失败")
			return
		}
		if active != 1 {
			writeErr(w, http.StatusUnprocessableEntity, "item_inactive", "该积分项已停用")
			return
		}
	}

	var refItem, refSpecies any // 0 / "" 写 NULL
	if body.RefRewardItemID != 0 {
		refItem = body.RefRewardItemID
	}
	if body.RefSpecies != "" {
		refSpecies = body.RefSpecies
	}
	var id int64
	err := s.deps.DBs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			"INSERT INTO achievements (family_id, title, condition_type, condition_value, ref_reward_item_id, ref_species, reward_points, created_at) VALUES (?,?,?,?,?,?,?,?)",
			sess.FamilyID, title, body.ConditionType, body.ConditionValue, refItem, refSpecies, body.RewardPoints, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		writeInternal(w, r, err, "新建成就失败")
		return
	}
	s.reloadFamily(w, r, sess.FamilyID)
	s.writeAchievementView(w, r, sess.FamilyID, id)
}

// PATCH /api/achievements/{id}：名称 / N / 奖励 / active；条件类型、目标积分项、目标物种不可改。
// 请求体字段全部用指针区分"没传"；JSON null 解出 nil，按"没传"处理。
func (s *server) handleAchievementUpdate(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "ID 不合法")
		return
	}
	var body struct {
		Title           *string `json:"title"`
		ConditionType   *string `json:"conditionType"`
		ConditionValue  *int64  `json:"conditionValue"`
		RefRewardItemID *int64  `json:"refRewardItemId"`
		RefSpecies      *string `json:"refSpecies"`
		RewardPoints    *int64  `json:"rewardPoints"`
		Active          *bool   `json:"active"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !s.owned(w, r, "achievements", id, sess.FamilyID) {
		return
	}
	// 现值从读库取（owned 已确认行存在）
	var cur struct {
		ConditionType   string
		RefRewardItemID int64
		RefSpecies      string
	}
	err = s.deps.DBs.Read.QueryRow(
		"SELECT condition_type, COALESCE(ref_reward_item_id,0), COALESCE(ref_species,'') FROM achievements WHERE id=?", id,
	).Scan(&cur.ConditionType, &cur.RefRewardItemID, &cur.RefSpecies)
	if err != nil {
		writeInternal(w, r, err, "读成就失败")
		return
	}
	// 条件三件套不可改：带了且与现值不同才拒；带相同值视为没改
	if (body.ConditionType != nil && *body.ConditionType != cur.ConditionType) ||
		(body.RefRewardItemID != nil && *body.RefRewardItemID != cur.RefRewardItemID) ||
		(body.RefSpecies != nil && *body.RefSpecies != cur.RefSpecies) {
		writeErr(w, http.StatusUnprocessableEntity, "condition_locked", "达成条件创建后不能修改，请新建一个成就")
		return
	}
	if body.Title != nil {
		title, ok := validAchievementTitle(*body.Title)
		if !ok {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_title", "成就名称需为 1–30 个字，且不含换行等控制字符")
			return
		}
		body.Title = &title
	}
	if body.RewardPoints != nil && (*body.RewardPoints < 1 || *body.RewardPoints > 100000) {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_reward_points", "奖励积分须为 1~100000 的正整数")
		return
	}
	if body.ConditionValue != nil {
		// N 上限随（不可改的）条件类型而定：基础三类 1..1,000,000；收集两类 1..该物种图鉴格数
		max := int64(1000000)
		if isCollectionType(cur.ConditionType) {
			max = int64(pets.SpeciesTotal(cur.RefSpecies))
		}
		if *body.ConditionValue < 1 || *body.ConditionValue > max {
			writeErr(w, http.StatusUnprocessableEntity, "invalid_condition_value", "数值超出允许范围")
			return
		}
	}
	err = s.deps.DBs.WithTx(func(tx *sql.Tx) error {
		if body.Title != nil {
			if _, err := tx.Exec("UPDATE achievements SET title=? WHERE id=?", *body.Title, id); err != nil {
				return err
			}
		}
		if body.ConditionValue != nil {
			if _, err := tx.Exec("UPDATE achievements SET condition_value=? WHERE id=?", *body.ConditionValue, id); err != nil {
				return err
			}
		}
		if body.RewardPoints != nil {
			if _, err := tx.Exec("UPDATE achievements SET reward_points=? WHERE id=?", *body.RewardPoints, id); err != nil {
				return err
			}
		}
		if body.Active != nil {
			v := int64(0)
			if *body.Active {
				v = 1
			}
			if _, err := tx.Exec("UPDATE achievements SET active=? WHERE id=?", v, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		writeInternal(w, r, err, "更新成就失败")
		return
	}
	s.reloadFamily(w, r, sess.FamilyID)
	s.writeAchievementView(w, r, sess.FamilyID, id)
}

// DELETE /api/achievements/{id}：软删（active=0）。行保留，已产生的 🏆 账单行不受影响。
func (s *server) handleAchievementDelete(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "ID 不合法")
		return
	}
	if !s.owned(w, r, "achievements", id, sess.FamilyID) {
		return
	}
	err = s.deps.DBs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE achievements SET active=0 WHERE id=?", id)
		return err
	})
	if err != nil {
		writeInternal(w, r, err, "删除成就失败")
		return
	}
	s.reloadFamily(w, r, sess.FamilyID)
	s.writeAchievementView(w, r, sess.FamilyID, id)
}

// writeAchievementView 从家庭快照按 id 回读并输出视图。
func (s *server) writeAchievementView(w http.ResponseWriter, r *http.Request, familyID, id int64) {
	fc := s.deps.Store.Family(familyID)
	if fc == nil {
		writeInternal(w, r, fmt.Errorf("家庭 %d 快照未加载", familyID), "家庭快照未加载")
		return
	}
	for i := range fc.Achievements {
		if fc.Achievements[i].ID == id {
			writeJSON(w, http.StatusOK, achievementViewOf(fc.Achievements[i]))
			return
		}
	}
	writeInternal(w, r, fmt.Errorf("成就 %d 不在家庭 %d 快照中", id, familyID), "回读成就失败")
}
