package ledger

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"good-habit/internal/db"
	"good-habit/internal/pets"
	"good-habit/migrations"
)

func newDB(t *testing.T) *db.DBs {
	t.Helper()
	dbs, err := db.Open(filepath.Join(t.TempDir(), "t.db"), 5)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = dbs.Close() })
	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return dbs
}

// seed 插入最小夹具：family + parent + child + 2 个积分项 + 2 个奖品。
type fixture struct {
	familyID, parentID, childID, itemID, prize0ID, prize1ID int64
}

func seed(t *testing.T, dbs *db.DBs) fixture {
	t.Helper()
	now := int64(1730000000000)
	var f fixture
	err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec("INSERT INTO families (name, created_at) VALUES ('测家', ?)", now)
		if err != nil {
			return err
		}
		if f.familyID, err = res.LastInsertId(); err != nil {
			return err
		}
		for _, u := range []struct {
			role, name string
			uid        *int64
		}{{"parent", "爸", &f.parentID}, {"child", "娃", &f.childID}} {
			res, err = tx.Exec(
				"INSERT INTO users (family_id, role, username, password_hash, display_name, created_at) VALUES (?,?,?,?,?,?)",
				f.familyID, u.role, u.role+"_1", "x", u.name, now)
			if err != nil {
				return err
			}
			if *u.uid, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		for _, it := range []struct {
			title  string
			points int64
			uid    *int64
		}{{"托管课写完作业", 7, &f.itemID}} {
			res, err = tx.Exec(
				"INSERT INTO reward_items (family_id, title, points, created_at) VALUES (?,?,?,?)",
				f.familyID, it.title, it.points, now)
			if err != nil {
				return err
			}
			if *it.uid, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		for _, pz := range []struct {
			name string
			uid  *int64
		}{{"水果糖1颗", &f.prize0ID}, {"巧克力1颗", &f.prize1ID}} {
			res, err = tx.Exec(
				"INSERT INTO prizes (family_id, name, created_at) VALUES (?,?,?)",
				f.familyID, pz.name, now)
			if err != nil {
				return err
			}
			if *pz.uid, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	return f
}

func TestEarnOpApplies(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)
	now := int64(1730000001000)

	op := EarnOp{
		UUID: "u-earn-1", FamilyID: f.familyID, ChildID: f.childID,
		RewardItemID: f.itemID, Delta: 7, BalanceAfter: 7, UserAgent: "ua-earn", CreatedAt: now,
	}
	if err := dbs.WithTx(op.Apply); err != nil {
		t.Fatalf("EarnOp.Apply: %v", err)
	}

	var uuid, kind, ua string
	var delta, bal, refItem, createdAt int64
	var note sql.NullString
	err := dbs.Read.QueryRow(
		"SELECT uuid, kind, delta, balance_after, ref_reward_item_id, note, user_agent, created_at FROM ledger WHERE uuid = ?",
		"u-earn-1",
	).Scan(&uuid, &kind, &delta, &bal, &refItem, &note, &ua, &createdAt)
	if err != nil {
		t.Fatalf("查 ledger: %v", err)
	}
	if uuid != "u-earn-1" || kind != "earn" || delta != 7 || bal != 7 ||
		refItem != f.itemID || note.Valid || ua != "ua-earn" || createdAt != now {
		t.Errorf("ledger 行不符: %+v", op)
	}
	var userBal int64
	if err := dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.childID).Scan(&userBal); err != nil {
		t.Fatalf("查 users: %v", err)
	}
	if userBal != 7 {
		t.Errorf("users.balance = %d, want 7", userBal)
	}

	// 空 UA 直接存空串（不能用 nullString：NOT NULL 列会让整个 op 失败）
	op2 := EarnOp{UUID: "u-earn-2", FamilyID: f.familyID, ChildID: f.childID, RewardItemID: f.itemID, Delta: 1, BalanceAfter: 8, CreatedAt: now}
	if err := dbs.WithTx(op2.Apply); err != nil {
		t.Fatalf("EarnOp.Apply 空 UA: %v", err)
	}
	var ua2 string
	if err := dbs.Read.QueryRow("SELECT user_agent FROM ledger WHERE uuid = 'u-earn-2'").Scan(&ua2); err != nil {
		t.Fatalf("查空 UA 行: %v", err)
	}
	if ua2 != "" {
		t.Errorf("空 UA 行 user_agent = %q, want 空串", ua2)
	}
}

func TestAdjustOpApplies(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)
	now := int64(1730000003000)

	op := AdjustOp{
		UUID: "u-adj-1", FamilyID: f.familyID, ChildID: f.childID,
		Delta: -3, BalanceAfter: -3, Note: "测试", UserAgent: "ua-adj", CreatedAt: now,
	}
	if err := dbs.WithTx(op.Apply); err != nil {
		t.Fatalf("AdjustOp.Apply: %v", err)
	}
	var uuid, kind, ua string
	var note sql.NullString
	var delta, bal, createdAt int64
	err := dbs.Read.QueryRow(
		"SELECT uuid, kind, delta, balance_after, note, user_agent, created_at FROM ledger WHERE uuid = 'u-adj-1'",
	).Scan(&uuid, &kind, &delta, &bal, &note, &ua, &createdAt)
	if err != nil {
		t.Fatalf("查 ledger: %v", err)
	}
	if uuid != "u-adj-1" || kind != "adjust" || delta != -3 || bal != -3 ||
		note.String != "测试" || ua != "ua-adj" || createdAt != now {
		t.Errorf("ledger 行不符: %+v", op)
	}
	var userBal int64
	if err := dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.childID).Scan(&userBal); err != nil {
		t.Fatalf("查 users: %v", err)
	}
	if userBal != -3 {
		t.Errorf("users.balance = %d, want -3", userBal)
	}

	// 空 UA 直接存空串
	op2 := AdjustOp{UUID: "u-adj-2", FamilyID: f.familyID, ChildID: f.childID, Delta: 1, BalanceAfter: -2, Note: "x", CreatedAt: now}
	if err := dbs.WithTx(op2.Apply); err != nil {
		t.Fatalf("AdjustOp.Apply 空 UA: %v", err)
	}
	var ua2 string
	if err := dbs.Read.QueryRow("SELECT user_agent FROM ledger WHERE uuid = 'u-adj-2'").Scan(&ua2); err != nil {
		t.Fatalf("查空 UA 行: %v", err)
	}
	if ua2 != "" {
		t.Errorf("空 UA 行 user_agent = %q, want 空串", ua2)
	}
}

func TestDrawOps(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)
	now := int64(1730000002000)
	zero := 0

	// 单抽：立即 completed，picked=0
	single := DrawOp{
		UUID: "u-draw-1", FamilyID: f.familyID, ChildID: f.childID,
		Mode: "single", Cost: 5, Prize0ID: f.prize0ID,
		State: "completed", Picked: &zero,
		Delta: -5, BalanceAfter: 95, CreatedAt: now,
	}
	if err := dbs.WithTx(single.Apply); err != nil {
		t.Fatalf("single Apply: %v", err)
	}

	var drawID int64
	var picked sql.NullInt64
	var prize1, fulfilled sql.NullInt64
	var state, mode string
	err := dbs.Read.QueryRow(
		"SELECT id, mode, prize1_id, picked, state, fulfilled_at FROM draws WHERE uuid='u-draw-1'",
	).Scan(&drawID, &mode, &prize1, &picked, &state, &fulfilled)
	if err != nil {
		t.Fatalf("查 draws: %v", err)
	}
	if mode != "single" || state != "completed" || prize1.Valid || !picked.Valid || picked.Int64 != 0 || fulfilled.Valid {
		t.Errorf("single draws 行不符: mode=%s state=%s prize1=%v picked=%v fulfilled=%v", mode, state, prize1, picked, fulfilled)
	}

	var refDraw, delta, bal int64
	var kind string
	err = dbs.Read.QueryRow(
		"SELECT kind, delta, balance_after, ref_draw_id FROM ledger WHERE uuid='u-draw-1'",
	).Scan(&kind, &delta, &bal, &refDraw)
	if err != nil {
		t.Fatalf("查 ledger: %v", err)
	}
	if kind != "draw" || delta != -5 || bal != 95 || refDraw != drawID {
		t.Errorf("single ledger 行不符: kind=%s delta=%d bal=%d refDraw=%d(want %d)", kind, delta, bal, refDraw, drawID)
	}
	var userBal int64
	dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.childID).Scan(&userBal)
	if userBal != 95 {
		t.Errorf("users.balance = %d, want 95", userBal)
	}

	// 双抽：pending_choice，picked IS NULL，两个奖品都记录
	dbl := DrawOp{
		UUID: "u-draw-2", FamilyID: f.familyID, ChildID: f.childID,
		Mode: "double", Cost: 7, Prize0ID: f.prize0ID, Prize1ID: f.prize1ID,
		State: "pending_choice", Picked: nil,
		Delta: -7, BalanceAfter: 88, CreatedAt: now,
	}
	if err := dbs.WithTx(dbl.Apply); err != nil {
		t.Fatalf("double Apply: %v", err)
	}
	err = dbs.Read.QueryRow(
		"SELECT prize1_id, picked, state FROM draws WHERE uuid='u-draw-2'",
	).Scan(&prize1, &picked, &state)
	if err != nil {
		t.Fatalf("查 double draws: %v", err)
	}
	if !prize1.Valid || prize1.Int64 != f.prize1ID || picked.Valid || state != "pending_choice" {
		t.Errorf("double draws 行不符: prize1=%v picked=%v state=%s", prize1, picked, state)
	}
	dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.childID).Scan(&userBal)
	if userBal != 88 {
		t.Errorf("users.balance = %d, want 88", userBal)
	}
}

func TestSessionOps(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)
	now := int64(1730000003000)

	up := SessionUpsertOp{TokenHash: "hash-1", UserID: f.parentID, ExpiresAt: now + 86400000, CreatedAt: now}
	if err := dbs.WithTx(up.Apply); err != nil {
		t.Fatalf("SessionUpsertOp: %v", err)
	}
	var n int64
	dbs.Read.QueryRow("SELECT COUNT(*) FROM sessions WHERE token_hash='hash-1'").Scan(&n)
	if n != 1 {
		t.Fatalf("sessions 行数 = %d, want 1", n)
	}

	del := SessionDeleteOp{TokenHash: "hash-1"}
	if err := dbs.WithTx(del.Apply); err != nil {
		t.Fatalf("SessionDeleteOp: %v", err)
	}
	dbs.Read.QueryRow("SELECT COUNT(*) FROM sessions WHERE token_hash='hash-1'").Scan(&n)
	if n != 0 {
		t.Fatalf("删除后 sessions 行数 = %d, want 0", n)
	}
}

func TestLedgerChain(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)
	now := int64(1730000004000)

	first := EarnOp{UUID: "u-c-1", FamilyID: f.familyID, ChildID: f.childID,
		RewardItemID: f.itemID, Delta: 5, BalanceAfter: 5, CreatedAt: now}
	second := EarnOp{UUID: "u-c-2", FamilyID: f.familyID, ChildID: f.childID,
		RewardItemID: f.itemID, Delta: 5, BalanceAfter: 10, CreatedAt: now + 1}
	if err := dbs.WithTx(first.Apply); err != nil {
		t.Fatalf("first: %v", err)
	}
	if err := dbs.WithTx(second.Apply); err != nil {
		t.Fatalf("second: %v", err)
	}

	rows, err := dbs.Read.Query(
		"SELECT delta, balance_after FROM ledger WHERE child_id=? ORDER BY id", f.childID)
	if err != nil {
		t.Fatalf("查链: %v", err)
	}
	defer rows.Close()
	want := [][2]int64{{5, 5}, {5, 10}}
	i := 0
	for rows.Next() {
		var d, b int64
		if err := rows.Scan(&d, &b); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if i >= len(want) {
			t.Fatalf("行数超预期")
		}
		if d != want[i][0] || b != want[i][1] {
			t.Errorf("第 %d 行 (delta=%d, bal=%d), want %v", i, d, b, want[i])
		}
		i++
	}
	if i != len(want) {
		t.Errorf("行数 = %d, want %d", i, len(want))
	}
}

func TestPetOps(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)
	now := int64(1730000005000)
	st := pets.NewState("pet-1", "dog", "shiba", "rare", "lively", "小白", now)

	// 1. adopt：落 pets 行 + kind='pet' 账单行 + 余额
	adopt := PetOp{
		UUID: "u-pet-1", Action: "adopt", FamilyID: f.familyID, ChildID: f.childID,
		Delta: -30, BalanceAfter: 70, UserAgent: "ua-pet", Pet: st, CreatedAt: now,
	}
	if err := dbs.WithTx(adopt.Apply); err != nil {
		t.Fatalf("adopt Apply: %v", err)
	}
	var species, breed, variant, personality, name string
	var growth, satiety, cleanliness, sick, anchorAt, adoptedAt int64
	err := dbs.Read.QueryRow(
		"SELECT species, breed, variant, personality, name, growth, satiety, cleanliness, sick, anchor_at, adopted_at FROM pets WHERE uuid='pet-1'",
	).Scan(&species, &breed, &variant, &personality, &name, &growth, &satiety, &cleanliness, &sick, &anchorAt, &adoptedAt)
	if err != nil {
		t.Fatalf("查 pets: %v", err)
	}
	if species != "dog" || breed != "shiba" || variant != "rare" || personality != "lively" || name != "小白" ||
		growth != 0 || satiety != 80 || cleanliness != 80 || sick != 0 ||
		anchorAt != now || adoptedAt != now {
		t.Errorf("adopt pets 行不符: species=%s breed=%s variant=%s personality=%s name=%s growth=%d satiety=%d clean=%d sick=%d anchor=%d adopted=%d",
			species, breed, variant, personality, name, growth, satiety, cleanliness, sick, anchorAt, adoptedAt)
	}
	var kind, petAction, ua string
	var delta, bal int64
	var note string
	if err := dbs.Read.QueryRow(
		"SELECT kind, pet_action, delta, balance_after, note, user_agent FROM ledger WHERE uuid='u-pet-1'",
	).Scan(&kind, &petAction, &delta, &bal, &note, &ua); err != nil {
		t.Fatalf("查 adopt ledger: %v", err)
	}
	if kind != "pet" || petAction != "adopt" || delta != -30 || bal != 70 || note != "小白" || ua != "ua-pet" {
		t.Errorf("adopt ledger 行不符: kind=%s pet_action=%s delta=%d bal=%d note=%s ua=%s", kind, petAction, delta, bal, note, ua)
	}
	var userBal int64
	if err := dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.childID).Scan(&userBal); err != nil {
		t.Fatalf("查 users: %v", err)
	}
	if userBal != 70 {
		t.Errorf("users.balance = %d, want 70", userBal)
	}

	countLedger := func() int64 {
		t.Helper()
		var n int64
		if err := dbs.Read.QueryRow("SELECT COUNT(*) FROM ledger").Scan(&n); err != nil {
			t.Fatalf("COUNT ledger: %v", err)
		}
		return n
	}

	// 2. feed：UPDATE pets 锚点字段 + 一条 pet 账单行
	feedSt := st
	feedSt.Satiety = 100
	feedSt.Growth = 4
	feedSt.AnchorAt = now + 1
	feed := PetOp{
		UUID: "u-pet-2", Action: "feed", FamilyID: f.familyID, ChildID: f.childID,
		Delta: -3, BalanceAfter: 67, UserAgent: "ua-pet", Pet: feedSt, CreatedAt: now + 1,
	}
	if err := dbs.WithTx(feed.Apply); err != nil {
		t.Fatalf("feed Apply: %v", err)
	}
	if err := dbs.Read.QueryRow(
		"SELECT satiety, growth, anchor_at FROM pets WHERE uuid='pet-1'",
	).Scan(&satiety, &growth, &anchorAt); err != nil {
		t.Fatalf("查 feed pets: %v", err)
	}
	if satiety != 100 || growth != 4 || anchorAt != now+1 {
		t.Errorf("feed 后 pets: satiety=%d growth=%d anchor=%d, want 100/%d/%d", satiety, growth, anchorAt, 4, now+1)
	}
	if err := dbs.Read.QueryRow("SELECT pet_action FROM ledger WHERE uuid='u-pet-2'").Scan(&petAction); err != nil {
		t.Fatalf("查 feed ledger: %v", err)
	}
	if petAction != "feed" {
		t.Errorf("feed ledger pet_action = %q, want feed", petAction)
	}
	if err := dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.childID).Scan(&userBal); err != nil {
		t.Fatalf("查 feed users: %v", err)
	}
	if userBal != 67 {
		t.Errorf("feed 后 users.balance = %d, want 67", userBal)
	}
	// adopt + feed 各一条账单行；后续 rename（Delta 0）不得再增
	afterFeed := countLedger()

	// 3. rename：Delta 0 → 只改 pets.name，不写账单行
	renameSt := feedSt
	renameSt.Name = "大白"
	rename := PetOp{
		UUID: "u-pet-3", Action: "rename", FamilyID: f.familyID, ChildID: f.childID,
		Delta: 0, BalanceAfter: 67, Pet: renameSt, CreatedAt: now + 1,
	}
	if err := dbs.WithTx(rename.Apply); err != nil {
		t.Fatalf("rename Apply: %v", err)
	}
	if err := dbs.Read.QueryRow("SELECT name FROM pets WHERE uuid='pet-1'").Scan(&name); err != nil {
		t.Fatalf("查 rename pets: %v", err)
	}
	if name != "大白" {
		t.Errorf("rename 后 pets.name = %q, want 大白", name)
	}
	if after := countLedger(); after != afterFeed {
		t.Errorf("rename 后 ledger 行数 = %d, want 不变 %d", after, afterFeed)
	}

	// 4. 再领养第二只宠物：同一孩子可同时拥有多只
	st2 := pets.NewState("pet-2", "cat", "orange", "common", "calm", "咪咪", now+2)
	adopt2 := PetOp{
		UUID: "u-pet-4", Action: "adopt", FamilyID: f.familyID, ChildID: f.childID,
		Delta: -30, BalanceAfter: 37, UserAgent: "ua-pet", Pet: st2, CreatedAt: now + 2,
	}
	if err := dbs.WithTx(adopt2.Apply); err != nil {
		t.Fatalf("第二只 adopt Apply: %v", err)
	}
	var petCnt int64
	if err := dbs.Read.QueryRow("SELECT COUNT(*) FROM pets WHERE child_id=?", f.childID).Scan(&petCnt); err != nil {
		t.Fatalf("COUNT pets: %v", err)
	}
	if petCnt != 2 {
		t.Errorf("pets 行数 = %d, want 2", petCnt)
	}
	afterAdopt2 := countLedger()
	if afterAdopt2 != afterFeed+1 {
		t.Errorf("第二只 adopt 后 ledger 行数 = %d, want %d", afterAdopt2, afterFeed+1)
	}

	// 5. 不存在的 uuid：UPDATE 影响 0 行 → 报错、账单与余额均不动
	ghostSt := st
	ghostSt.UUID = "ghost"
	ghost := PetOp{
		UUID: "u-pet-5", Action: "feed", FamilyID: f.familyID, ChildID: f.childID,
		Delta: -3, BalanceAfter: 34, Pet: ghostSt, CreatedAt: now + 3,
	}
	if err := dbs.WithTx(ghost.Apply); err == nil {
		t.Fatalf("ghost Apply 应报错，实际 nil")
	} else if !strings.Contains(err.Error(), "影响 0 行") {
		t.Errorf("ghost 错误文本不含「影响 0 行」: %v", err)
	}
	if after := countLedger(); after != afterAdopt2 {
		t.Errorf("ghost 后 ledger 行数 = %d, want 不变 %d", after, afterAdopt2)
	}
	if err := dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.childID).Scan(&userBal); err != nil {
		t.Fatalf("查 ghost users: %v", err)
	}
	if userBal != 37 {
		t.Errorf("ghost 后 users.balance = %d, want 不变 37", userBal)
	}
}

func TestAchievementOpApplies(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)
	now := int64(1730000006000)
	var achID int64
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			"INSERT INTO achievements (family_id, title, condition_type, condition_value, reward_points, created_at) VALUES (?,?,?,?,?,?)",
			f.familyID, "托管小达人", "item_count", 10, 20, now)
		if err != nil {
			return err
		}
		achID, err = res.LastInsertId()
		return err
	}); err != nil {
		t.Fatalf("建成就: %v", err)
	}

	op := AchievementOp{
		UUID: "u-ach-1", FamilyID: f.familyID, ChildID: f.childID, AchievementID: achID,
		Delta: 20, BalanceAfter: 20, Note: "达成成就「托管小达人」", CreatedAt: now,
	}
	if err := dbs.WithTx(op.Apply); err != nil {
		t.Fatalf("AchievementOp.Apply: %v", err)
	}
	var achievedAt int64
	if err := dbs.Read.QueryRow(
		"SELECT achieved_at FROM achievement_state WHERE achievement_id=? AND child_id=?", achID, f.childID).
		Scan(&achievedAt); err != nil || achievedAt != now {
		t.Errorf("achievement_state 行 = %d err=%v, want achieved_at %d", achievedAt, err, now)
	}
	var kind, note, ua string
	var delta, bal, refAch int64
	if err := dbs.Read.QueryRow(
		`SELECT kind, delta, balance_after, ref_achievement_id, note, user_agent FROM ledger WHERE uuid='u-ach-1'`).
		Scan(&kind, &delta, &bal, &refAch, &note, &ua); err != nil {
		t.Fatalf("查 ledger: %v", err)
	}
	if kind != "achievement" || delta != 20 || bal != 20 || refAch != achID ||
		note != "达成成就「托管小达人」" || ua != "" {
		t.Errorf("ledger 行不符: %s %d %d ref=%d %q ua=%q", kind, delta, bal, refAch, note, ua)
	}
	var userBal int64
	dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.childID).Scan(&userBal)
	if userBal != 20 {
		t.Errorf("users.balance = %d, want 20", userBal)
	}

	// 同一 (成就, 孩子) 再落一次：主键冲突 → 整笔回滚，不产生第二行
	dup := op
	dup.UUID = "u-ach-2"
	if err := dbs.WithTx(dup.Apply); err == nil {
		t.Fatal("重复发奖的 Apply 应失败")
	}
	var stateN, ledgerN int64
	dbs.Read.QueryRow("SELECT COUNT(*) FROM achievement_state").Scan(&stateN)
	dbs.Read.QueryRow("SELECT COUNT(*) FROM ledger WHERE kind='achievement'").Scan(&ledgerN)
	if stateN != 1 || ledgerN != 1 {
		t.Errorf("重复后行数 state=%d ledger=%d, want 1/1", stateN, ledgerN)
	}
}
