package store

import (
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"good-habit/internal/db"
	"good-habit/internal/pets"
)

// LoadAll 启动时从 DB 重建全部内存态（设计文档 §6.7）：
//  1. active 孩子余额：users.balance 与账单 SUM 对账，不一致以账单为准（WithTx 修复 + 警告日志）；
//  2. 未过期会话（联 users 过滤已停用账号）；
//  3. 逐家庭配置快照（active 积分项/奖品按 sort + 定价；全部成就按 id 升序）；
//  4. 全部宠物挂到孩子账户（ChildAcct.Pets）；
//  5. 全部达成标记挂到孩子账户（ChildAcct.Achievements）。
func (s *Store) LoadAll(dbs *db.DBs) error {
	if err := s.loadChildren(dbs); err != nil {
		return err
	}
	if err := s.loadAchievements(dbs); err != nil {
		return err
	}
	if err := s.loadPets(dbs); err != nil {
		return err
	}
	if err := s.loadSessions(dbs); err != nil {
		return err
	}

	var famIDs []int64
	rows, err := dbs.Read.Query("SELECT id FROM families ORDER BY id")
	if err != nil {
		return fmt.Errorf("查 families: %w", err)
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("scan family id: %w", err)
		}
		famIDs = append(famIDs, id)
	}
	rows.Close()

	for _, fid := range famIDs {
		if err := s.loadFamily(dbs, fid); err != nil {
			return err
		}
	}
	return nil
}

// ReloadFamily 家长 CRUD 后重载单个家庭的配置快照。
func (s *Store) ReloadFamily(dbs *db.DBs, familyID int64) error {
	return s.loadFamily(dbs, familyID)
}

func (s *Store) loadChildren(dbs *db.DBs) error {
	rows, err := dbs.Read.Query(
		"SELECT u.id, u.balance, COALESCE(SUM(l.delta), 0) FROM users u LEFT JOIN ledger l ON l.child_id = u.id WHERE u.role='child' AND u.active=1 GROUP BY u.id, u.balance")
	if err != nil {
		return fmt.Errorf("查孩子余额: %w", err)
	}
	type rowT struct {
		id, stated, sum int64
	}
	var rowsData []rowT
	for rows.Next() {
		var r rowT
		if err := rows.Scan(&r.id, &r.stated, &r.sum); err != nil {
			rows.Close()
			return fmt.Errorf("scan 孩子余额: %w", err)
		}
		rowsData = append(rowsData, r)
	}
	rows.Close()

	for _, r := range rowsData {
		if r.stated != r.sum {
			slog.Warn("启动对账：users.balance 与账单 SUM 不一致，以账单为准修复",
				"child_id", r.id, "stated", r.stated, "ledger_sum", r.sum)
			if err := dbs.WithTx(func(tx *sql.Tx) error {
				_, err := tx.Exec("UPDATE users SET balance=? WHERE id=?", r.sum, r.id)
				return err
			}); err != nil {
				return fmt.Errorf("修复孩子 %d 余额: %w", r.id, err)
			}
		}
		c := s.Child(r.id)
		c.mu.Lock()
		c.Balance = r.sum
		c.mu.Unlock()
	}

	// 恢复待选局指针（规则保证每孩子至多一局）
	prows, err := dbs.Read.Query(
		"SELECT uuid, child_id, created_at + 172800000 FROM draws WHERE state='pending_choice'")
	if err != nil {
		return fmt.Errorf("查待选局: %w", err)
	}
	type pendT struct {
		uuid     string
		childID  int64
		deadline int64
	}
	var pends []pendT
	for prows.Next() {
		var p pendT
		if err := prows.Scan(&p.uuid, &p.childID, &p.deadline); err != nil {
			prows.Close()
			return fmt.Errorf("scan 待选局: %w", err)
		}
		pends = append(pends, p)
	}
	prows.Close()
	for _, p := range pends {
		if v, ok := s.children.Load(p.childID); ok {
			c := v.(*ChildAcct)
			c.mu.Lock()
			c.PendingUUID = p.uuid
			c.PendingDeadline = p.deadline
			c.mu.Unlock()
		}
	}

	// 恢复待发放计数
	urows, err := dbs.Read.Query(
		"SELECT child_id, COUNT(*) FROM draws WHERE state='completed' AND fulfilled_at IS NULL GROUP BY child_id")
	if err != nil {
		return fmt.Errorf("查待发放: %w", err)
	}
	type unfulT struct {
		childID int64
		n       int64
	}
	var unfuls []unfulT
	for urows.Next() {
		var u unfulT
		if err := urows.Scan(&u.childID, &u.n); err != nil {
			urows.Close()
			return fmt.Errorf("scan 待发放: %w", err)
		}
		unfuls = append(unfuls, u)
	}
	urows.Close()
	for _, u := range unfuls {
		if v, ok := s.children.Load(u.childID); ok {
			c := v.(*ChildAcct)
			c.mu.Lock()
			c.Unfulfilled = u.n
			c.mu.Unlock()
		}
	}
	return nil
}

// loadAchievements 启动时把全部达成标记挂到已存在的孩子账户（先查全量、再逐账户加锁挂载）；
// 没有标记行的孩子也赋空 map（非 nil）。
func (s *Store) loadAchievements(dbs *db.DBs) error {
	rows, err := dbs.Read.Query("SELECT child_id, achievement_id, achieved_at FROM achievement_state")
	if err != nil {
		return fmt.Errorf("查达成标记: %w", err)
	}
	grouped := map[int64]map[int64]int64{}
	for rows.Next() {
		var childID, achID, at int64
		if err := rows.Scan(&childID, &achID, &at); err != nil {
			rows.Close()
			return fmt.Errorf("scan 达成标记: %w", err)
		}
		if grouped[childID] == nil {
			grouped[childID] = map[int64]int64{}
		}
		grouped[childID][achID] = at
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("遍历达成标记: %w", err)
	}
	s.children.Range(func(k, v any) bool {
		cid := k.(int64)
		c := v.(*ChildAcct)
		m := grouped[cid]
		if m == nil {
			m = map[int64]int64{}
		}
		c.mu.Lock()
		c.Achievements = m
		c.mu.Unlock()
		return true
	})
	return nil
}

// LoadAchievements 从 DB 重建单个孩子的达成标记。
// 恢复启用后调用；自己加孩子锁，不得在持锁状态下调用。
func (s *Store) LoadAchievements(dbs *db.DBs, childID int64) error {
	rows, err := dbs.Read.Query(
		"SELECT achievement_id, achieved_at FROM achievement_state WHERE child_id=?", childID)
	if err != nil {
		return fmt.Errorf("查孩子 %d 达成标记: %w", childID, err)
	}
	done := map[int64]int64{}
	for rows.Next() {
		var achID, at int64
		if err := rows.Scan(&achID, &at); err != nil {
			rows.Close()
			return fmt.Errorf("scan 孩子 %d 达成标记: %w", childID, err)
		}
		done[achID] = at
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("遍历孩子 %d 达成标记: %w", childID, err)
	}
	c := s.Child(childID)
	c.mu.Lock()
	c.Achievements = done
	c.mu.Unlock()
	return nil
}

// loadPets 启动时把全部宠物挂到已存在的孩子账户（按领养序）。
func (s *Store) loadPets(dbs *db.DBs) error {
	rows, err := dbs.Read.Query(
		"SELECT uuid, child_id, species, breed, variant, personality, name, growth, satiety, cleanliness, sick, anchor_at, adopted_at FROM pets ORDER BY id")
	if err != nil {
		return fmt.Errorf("查宠物: %w", err)
	}
	grouped := map[int64][]pets.State{}
	for rows.Next() {
		var st pets.State
		var childID, sick int64
		if err := rows.Scan(&st.UUID, &childID, &st.Species, &st.Breed, &st.Variant, &st.Personality, &st.Name,
			&st.Growth, &st.Satiety, &st.Cleanliness, &sick, &st.AnchorAt, &st.AdoptedAt); err != nil {
			rows.Close()
			return fmt.Errorf("scan 宠物: %w", err)
		}
		st.Sick = sick == 1
		grouped[childID] = append(grouped[childID], st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("遍历宠物: %w", err)
	}
	s.children.Range(func(k, v any) bool {
		cid := k.(int64)
		c := v.(*ChildAcct)
		c.mu.Lock()
		c.Pets = grouped[cid]
		c.mu.Unlock()
		return true
	})
	return nil
}

// LoadPets 从 DB 重建单个孩子的全部宠物列表（按领养序）。
// 恢复启用后调用；自己加孩子锁，不得在持锁状态下调用。
func (s *Store) LoadPets(dbs *db.DBs, childID int64) error {
	rows, err := dbs.Read.Query(
		"SELECT uuid, species, breed, variant, personality, name, growth, satiety, cleanliness, sick, anchor_at, adopted_at FROM pets WHERE child_id=? ORDER BY id",
		childID,
	)
	if err != nil {
		return fmt.Errorf("查孩子 %d 宠物: %w", childID, err)
	}
	var list []pets.State
	for rows.Next() {
		var st pets.State
		var sick int64
		if err := rows.Scan(&st.UUID, &st.Species, &st.Breed, &st.Variant, &st.Personality, &st.Name,
			&st.Growth, &st.Satiety, &st.Cleanliness, &sick, &st.AnchorAt, &st.AdoptedAt); err != nil {
			rows.Close()
			return fmt.Errorf("scan 孩子 %d 宠物: %w", childID, err)
		}
		st.Sick = sick == 1
		list = append(list, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("遍历孩子 %d 宠物: %w", childID, err)
	}
	c := s.Child(childID)
	c.mu.Lock()
	c.Pets = list
	c.mu.Unlock()
	return nil
}

func (s *Store) loadSessions(dbs *db.DBs) error {
	now := time.Now().UnixMilli()
	rows, err := dbs.Read.Query(
		`SELECT s.token_hash, s.user_id, u.family_id, u.role, s.expires_at,
		        s.owner_user_id, s.user_agent, s.created_at, s.last_seen_at
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 LEFT JOIN users ou ON ou.id = s.owner_user_id
		 WHERE s.expires_at > ? AND u.active = 1
		   AND (s.owner_user_id = 0 OR ou.active = 1)`, now)
	if err != nil {
		return fmt.Errorf("查会话: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var sess Session
		if err := rows.Scan(&sess.TokenHash, &sess.UserID, &sess.FamilyID, &sess.Role, &sess.ExpiresAt,
			&sess.OwnerUserID, &sess.UserAgent, &sess.CreatedAt, &sess.LastSeenAt); err != nil {
			return fmt.Errorf("scan 会话: %w", err)
		}
		if sess.LastSeenAt == 0 {
			sess.LastSeenAt = sess.CreatedAt
		}
		s.PutSession(sess)
	}
	return rows.Err()
}

func (s *Store) loadFamily(dbs *db.DBs, familyID int64) error {
	fc := &FamilyConfig{FamilyID: familyID}
	var hasPIN int64
	if err := dbs.Read.QueryRow(
		`SELECT name, parent_pin_hash != '', single_draw_cost, double_draw_cost,
		        pet_adopt_cost, pet_feed_cost, pet_bath_cost, pet_treat_cost
		 FROM families WHERE id=?`, familyID,
	).Scan(&fc.Name, &hasPIN, &fc.SingleCost, &fc.DoubleCost, &fc.PetAdoptCost, &fc.PetFeedCost, &fc.PetBathCost, &fc.PetTreatCost); err != nil {
		return fmt.Errorf("查家庭 %d 定价: %w", familyID, err)
	}
	fc.HasParentPIN = hasPIN == 1

	rows, err := dbs.Read.Query(
		"SELECT id, title, points FROM reward_items WHERE family_id=? AND active=1 ORDER BY sort, id", familyID)
	if err != nil {
		return fmt.Errorf("查家庭 %d 积分项: %w", familyID, err)
	}
	for rows.Next() {
		var it RewardItem
		if err := rows.Scan(&it.ID, &it.Title, &it.Points); err != nil {
			rows.Close()
			return fmt.Errorf("scan 积分项: %w", err)
		}
		fc.Items = append(fc.Items, it)
	}
	rows.Close()

	// 积分项适用孩子（0002）：无关联行 = 对所有孩子生效；有行 = 恰好这些孩子。
	// 按 reward_item_id, child_id 排序，保证每个 ChildIDs 内 child_id 升序。
	rows, err = dbs.Read.Query(
		`SELECT ric.reward_item_id, ric.child_id
		 FROM reward_item_children ric
		 JOIN reward_items ri ON ri.id = ric.reward_item_id
		 WHERE ri.family_id=? AND ri.active=1
		 ORDER BY ric.reward_item_id, ric.child_id`, familyID)
	if err != nil {
		return fmt.Errorf("查家庭 %d 积分项适用孩子: %w", familyID, err)
	}
	childMap := map[int64][]int64{}
	for rows.Next() {
		var itemID, childID int64
		if err := rows.Scan(&itemID, &childID); err != nil {
			rows.Close()
			return fmt.Errorf("scan 积分项适用孩子: %w", err)
		}
		childMap[itemID] = append(childMap[itemID], childID)
	}
	rows.Close()
	for i := range fc.Items {
		fc.Items[i].ChildIDs = childMap[fc.Items[i].ID]
	}

	rows, err = dbs.Read.Query(
		"SELECT id, name, emoji FROM prizes WHERE family_id=? AND active=1 ORDER BY sort, id", familyID)
	if err != nil {
		return fmt.Errorf("查家庭 %d 奖品: %w", familyID, err)
	}
	for rows.Next() {
		var p Prize
		if err := rows.Scan(&p.ID, &p.Name, &p.Emoji); err != nil {
			rows.Close()
			return fmt.Errorf("scan 奖品: %w", err)
		}
		fc.Prizes = append(fc.Prizes, p)
	}
	rows.Close()

	// 成就快照：全部成就（含停用）按 id 升序；LEFT JOIN 带出积分项标题（软删后仍有标题）。
	rows, err = dbs.Read.Query(
		`SELECT a.id, a.title, a.condition_type, a.condition_value, COALESCE(a.ref_reward_item_id, 0),
	        COALESCE(ri.title, ''), COALESCE(a.ref_species, ''), a.reward_points, a.active
	   FROM achievements a LEFT JOIN reward_items ri ON ri.id = a.ref_reward_item_id
	  WHERE a.family_id = ? ORDER BY a.id`, familyID)
	if err != nil {
		return fmt.Errorf("查家庭 %d 成就: %w", familyID, err)
	}
	for rows.Next() {
		var a Achievement
		var active int64
		if err := rows.Scan(&a.ID, &a.Title, &a.ConditionType, &a.ConditionValue, &a.RefRewardItemID,
			&a.RefRewardItemTitle, &a.RefSpecies, &a.RewardPoints, &active); err != nil {
			rows.Close()
			return fmt.Errorf("scan 成就: %w", err)
		}
		a.Active = active == 1
		fc.Achievements = append(fc.Achievements, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("遍历家庭 %d 成就: %w", familyID, err)
	}

	s.SetFamily(fc)
	return nil
}
