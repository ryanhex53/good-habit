package httpapi

import (
	"database/sql"
	"fmt"
	"log/slog"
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
	case "adopted_pets":
		return fmt.Sprintf("领养 %d 只", a.ConditionValue)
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
	case "species_collection_adult", "species_collection_adopted":
		total := int64(len(pets.Catalog()))
		if a.ConditionValue == total {
			if a.ConditionType == "species_collection_adult" {
				return fmt.Sprintf("集齐全部 %d 个物种的图鉴（养到成年）", total)
			}
			return fmt.Sprintf("集齐全部 %d 个物种的图鉴（领养到即算）", total)
		}
		if a.ConditionType == "species_collection_adult" {
			return fmt.Sprintf("集齐任意 %d 个物种的图鉴（养到成年）", a.ConditionValue)
		}
		return fmt.Sprintf("集齐任意 %d 个物种的图鉴（领养到即算）", a.ConditionValue)
	}
	return ""
}

// achievementViewOf 家庭快照里的成就 → 视图静态字段（每孩子进度由 viewOf 补齐）。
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

// metric 孩子在成就条件下的当前值：次数 / 得分查读连接池，宠物类用 pets 推导。
func (s *achievementService) metric(a store.Achievement, childID int64, list []pets.State, now int64) (int64, error) {
	switch a.ConditionType {
	case "item_count":
		var n int64
		if err := s.dbs.Read.QueryRow(
			"SELECT COUNT(*) FROM ledger WHERE child_id=? AND kind='earn' AND ref_reward_item_id=?", childID, a.RefRewardItemID,
		).Scan(&n); err != nil {
			return 0, err
		}
		return n, nil
	case "total_earn_points":
		var sum int64
		if err := s.dbs.Read.QueryRow(
			"SELECT COALESCE(SUM(delta),0) FROM ledger WHERE child_id=? AND kind='earn'", childID,
		).Scan(&sum); err != nil {
			return 0, err
		}
		return sum, nil
	case "adult_pets":
		return int64(pets.AdultCount(list, now)), nil
	case "adopted_pets":
		return int64(len(list)), nil
	case "collection_adult":
		return int64(pets.CollectedCount(list, a.RefSpecies, true, now)), nil
	case "collection_adopted":
		return int64(pets.CollectedCount(list, a.RefSpecies, false, now)), nil
	case "species_collection_adult":
		return int64(pets.FullyCollectedSpecies(list, true, now)), nil
	case "species_collection_adopted":
		return int64(pets.FullyCollectedSpecies(list, false, now)), nil
	}
	return 0, fmt.Errorf("未知条件类型 %q", a.ConditionType)
}

// appliesTo 报告 item_count 成就的目标积分项是否适用于该孩子；积分项已不在快照（停用）时按适用。
func (s *achievementService) appliesTo(fam *store.FamilyConfig, a store.Achievement, childID int64) bool {
	if a.ConditionType != "item_count" {
		return true
	}
	for i := range fam.Items {
		if fam.Items[i].ID == a.RefRewardItemID {
			return fam.Items[i].AppliesTo(childID)
		}
	}
	return true
}

// viewOf 把快照里的成就转成 API 视图（含每个启用中孩子的进度）。
// 进度：启用中的孩子各取一次 AchievementSnapshot()（加锁拷贝，可在孩子锁外调用）；
// AchievedAt 读内存标记；Applicable=false 仅当目标积分项仍在快照且不适用该孩子且进度为 0。
func (s *achievementService) viewOf(fam *store.FamilyConfig, a store.Achievement, now int64) (achievementView, error) {
	v := achievementViewOf(a)
	rows, err := s.dbs.Read.Query(
		"SELECT id FROM users WHERE family_id=? AND role='child' AND active=1 ORDER BY id", fam.FamilyID)
	if err != nil {
		return v, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return v, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return v, err
	}
	children := make([]childProgress, 0, len(ids))
	for _, childID := range ids {
		done, list := s.store.Child(childID).AchievementSnapshot()
		cur, err := s.metric(a, childID, list, now)
		if err != nil {
			return v, err
		}
		progress := min(cur, a.ConditionValue)
		row := childProgress{
			ChildID:  childID,
			Progress: progress,
			// Applicable=false 仅当目标积分项仍不适用该孩子且进度为 0；有历史（进度非 0）一律视为适用
			Applicable: s.appliesTo(fam, a, childID) || progress != 0,
		}
		if at := done[a.ID]; at != 0 {
			row.AchievedAt = &at
		}
		children = append(children, row)
	}
	v.Children = children
	return v, nil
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

// isConditionType 是否八种条件类型之一（标识符逐字，设计文档 §7）。
func isConditionType(t string) bool {
	switch t {
	case "item_count", "adult_pets", "adopted_pets", "total_earn_points", "collection_adult", "collection_adopted",
		"species_collection_adult", "species_collection_adopted":
		return true
	}
	return false
}

// isCollectionType 是否图鉴收集类。
func isCollectionType(t string) bool {
	return t == "collection_adult" || t == "collection_adopted"
}

// isSpeciesCollectionType 是否跨物种「集齐 N 个物种」类。
func isSpeciesCollectionType(t string) bool {
	return t == "species_collection_adult" || t == "species_collection_adopted"
}

// award 一次新达成的奖励。Summary 是达成条件的说明（发奖时的快照），庆祝弹窗用。
type award struct {
	AchievementID int64  `json:"achievementId"`
	Title         string `json:"title"`
	RewardPoints  int64  `json:"rewardPoints"`
	AchievedAt    int64  `json:"achievedAt"`
	Summary       string `json:"summary"`
}

// settle 结算一个孩子：对每个启用中且未达成的成就算当前值，达标即发奖（一次性）。
// 顺序：Flush → 加锁拷贝 → 解锁算 metric → 有待发项则查 DB 标记对账 → 加锁发奖入队 → 解锁 → Flush。
// 内存漏载而 DB 已有标记：只补内存、不发奖。成功路径返回的切片恒非 nil；出错时返回 err。
func (s *achievementService) settle(familyID, childID int64, now int64) ([]award, error) {
	// 先 Flush：让 COUNT/SUM 读到最近入账；Flush 出错不改变结算结果，只记日志
	if s.flush != nil {
		if err := s.flush(); err != nil {
			slog.Warn("结算前 Flush 失败", "err", err)
		}
	}
	fam := s.store.Family(familyID)
	if fam == nil {
		return []award{}, nil
	}
	acct := s.store.Child(childID)
	done, list := acct.AchievementSnapshot()
	pending := []store.Achievement{}
	for i := range fam.Achievements {
		a := fam.Achievements[i]
		if !a.Active || done[a.ID] != 0 {
			continue
		}
		cur, err := s.metric(a, childID, list, now)
		if err != nil {
			return nil, err
		}
		if cur >= a.ConditionValue {
			pending = append(pending, a)
		}
	}
	if len(pending) == 0 {
		return []award{}, nil
	}
	// 发奖前与 DB 标记对账（防线②）：内存漏载而 DB 已有标记时只回填内存、不发奖
	dbDone := map[int64]int64{}
	rows, err := s.dbs.Read.Query(
		"SELECT achievement_id, achieved_at FROM achievement_state WHERE child_id=?", childID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, at int64
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return nil, err
		}
		dbDone[id] = at
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}

	awards := []award{}
	acct.Lock()
	for _, a := range pending {
		if acct.Achievements[a.ID] != 0 { // 防线①：锁内核对内存标记（并发双发）
			continue
		}
		if acct.Achievements == nil {
			acct.Achievements = make(map[int64]int64)
		}
		if t, ok := dbDone[a.ID]; ok { // DB 已记、内存漏载：只补内存，不发奖
			acct.Achievements[a.ID] = t
			continue
		}
		// 防线③由 AchievementOp 落盘兜底：achievement_state 主键冲突 → 整笔回滚
		acct.Balance += a.RewardPoints
		acct.Achievements[a.ID] = now
		s.enqueue(ledger.AchievementOp{
			UUID:          ledger.NewUUID(),
			FamilyID:      familyID,
			ChildID:       childID,
			AchievementID: a.ID,
			Delta:         a.RewardPoints,
			BalanceAfter:  acct.Balance,
			Note:          "达成成就「" + a.Title + "」",
			CreatedAt:     now,
		})
		awards = append(awards, award{
			AchievementID: a.ID, Title: a.Title, RewardPoints: a.RewardPoints, AchievedAt: now,
			Summary: summaryOf(a),
		})
	}
	acct.Unlock()
	// 响应前落盘：随后的账单 / 余额读取能看到新行
	if s.flush != nil {
		if err := s.flush(); err != nil {
			slog.Warn("结算后 Flush 失败", "err", err)
		}
	}
	return awards, nil
}

// POST /api/achievements/settle：孩子结算自己，返回本次新达成的奖励（成功时恒非 nil，无新达成时为空数组）。
func (s *server) handleAchievementSettle(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	awards, err := s.achv.settle(sess.FamilyID, sess.UserID, time.Now().UnixMilli())
	if err != nil {
		writeInternal(w, r, err, "结算成就失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"newlyAchieved": awards})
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
	// N：基础四类 1..1,000,000；收集两类 1..该物种图鉴格数；跨物种两类 1..物种数
	maxN := int64(1000000)
	if isCollectionType(body.ConditionType) {
		maxN = int64(pets.SpeciesTotal(body.RefSpecies))
	} else if isSpeciesCollectionType(body.ConditionType) {
		maxN = int64(len(pets.Catalog()))
	}
	if body.ConditionValue < 1 || body.ConditionValue > maxN {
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
		// N 上限随（不可改的）条件类型而定：基础四类 1..1,000,000；收集两类 1..该物种图鉴格数；跨物种两类 1..物种数
		maxN := int64(1000000)
		if isCollectionType(cur.ConditionType) {
			maxN = int64(pets.SpeciesTotal(cur.RefSpecies))
		} else if isSpeciesCollectionType(cur.ConditionType) {
			maxN = int64(len(pets.Catalog()))
		}
		if *body.ConditionValue < 1 || *body.ConditionValue > maxN {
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

// writeAchievementView 从家庭快照按 id 回读并输出视图（含每孩子进度）。
func (s *server) writeAchievementView(w http.ResponseWriter, r *http.Request, familyID, id int64) {
	fc := s.deps.Store.Family(familyID)
	if fc == nil {
		writeInternal(w, r, fmt.Errorf("家庭 %d 快照未加载", familyID), "家庭快照未加载")
		return
	}
	for i := range fc.Achievements {
		if fc.Achievements[i].ID == id {
			v, err := s.achv.viewOf(fc, fc.Achievements[i], time.Now().UnixMilli())
			if err != nil {
				writeInternal(w, r, err, "算成就进度失败")
				return
			}
			writeJSON(w, http.StatusOK, v)
			return
		}
	}
	writeInternal(w, r, fmt.Errorf("成就 %d 不在家庭 %d 快照中", id, familyID), "回读成就失败")
}

// speciesMeta 图鉴物种清单行（管理页物种进度条与收集条件用）。
type speciesMeta struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Total int    `json:"total"`
}

// GET /api/achievements：家庭全部成就（含停用）各孩子进度 + 物种图鉴清单。
func (s *server) handleAchievementsList(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	fc := s.deps.Store.Family(sess.FamilyID)
	if fc == nil {
		writeInternal(w, r, fmt.Errorf("家庭 %d 快照未加载", sess.FamilyID), "家庭快照未加载")
		return
	}
	now := time.Now().UnixMilli()
	views := make([]achievementView, 0, len(fc.Achievements))
	for i := range fc.Achievements {
		v, err := s.achv.viewOf(fc, fc.Achievements[i], now)
		if err != nil {
			writeInternal(w, r, err, "算成就进度失败")
			return
		}
		views = append(views, v)
	}
	species := make([]speciesMeta, 0, len(pets.Catalog()))
	for _, sp := range pets.Catalog() {
		species = append(species, speciesMeta{Key: sp.Key, Name: sp.Name, Total: pets.SpeciesTotal(sp.Key)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"achievements": views, "species": species})
}
