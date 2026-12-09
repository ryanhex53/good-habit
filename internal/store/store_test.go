package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"good-habit/internal/db"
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

type tf struct {
	aFam, bFam, cFam                int64
	aParent, aChild, bChild, cChild int64
}

func seed(t *testing.T, dbs *db.DBs) tf {
	t.Helper()
	now := time.Now().UnixMilli()
	var f tf
	err := dbs.WithTx(func(tx *sql.Tx) error {
		mkFamily := func(name string, single, dbl int64) (int64, error) {
			res, err := tx.Exec(
				"INSERT INTO families (name, single_draw_cost, double_draw_cost, created_at) VALUES (?,?,?,?)",
				name, single, dbl, now)
			if err != nil {
				return 0, err
			}
			return res.LastInsertId()
		}
		mkUser := func(fid int64, role, uname, disp string, balance int64) (int64, error) {
			res, err := tx.Exec(
				"INSERT INTO users (family_id, role, username, password_hash, display_name, balance, created_at) VALUES (?,?,?,?,?,?,?)",
				fid, role, uname, "h", disp, balance, now)
			if err != nil {
				return 0, err
			}
			return res.LastInsertId()
		}
		var err error
		if f.aFam, err = mkFamily("A家", 6, 9); err != nil {
			return err
		}
		if f.bFam, err = mkFamily("B家", 5, 7); err != nil {
			return err
		}
		if f.cFam, err = mkFamily("C家", 5, 7); err != nil {
			return err
		}
		if f.aParent, err = mkUser(f.aFam, "parent", "pa_1", "爸", 0); err != nil {
			return err
		}
		if f.aChild, err = mkUser(f.aFam, "child", "kid_a", "娃A", 0); err != nil {
			return err
		}
		if f.bChild, err = mkUser(f.bFam, "child", "kid_b", "娃B", 0); err != nil {
			return err
		}
		// C 家孩子：users.balance 故意写错（100），账单 SUM 只有 90
		if f.cChild, err = mkUser(f.cFam, "child", "kid_c", "娃C", 100); err != nil {
			return err
		}
		for _, l := range []struct {
			fid, cid, delta, after int64
		}{
			{f.aFam, f.aChild, 5, 5}, {f.aFam, f.aChild, 5, 10},
			{f.bFam, f.bChild, 3, 3},
			{f.cFam, f.cChild, 90, 90},
		} {
			if _, err := tx.Exec(
				"INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, created_at) VALUES (?,?,?,?,?,'earn',?)",
				fmt.Sprintf("u-%d-%d", l.fid, l.after), l.fid, l.cid, l.delta, l.after, now); err != nil {
				return err
			}
		}
		// 会话：一条有效、一条已过期
		if _, err := tx.Exec(
			"INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?,?,?,?)",
			"hash-valid", f.aParent, now+3600000, now); err != nil {
			return err
		}
		if _, err := tx.Exec(
			"INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?,?,?,?)",
			"hash-expired", f.aChild, now-1000, now); err != nil {
			return err
		}
		// A 家积分项：2 活 + 1 停用（sort 故意逆序，验证按 sort 输出）
		for _, it := range []struct {
			title  string
			points int64
			active int64
			sort   int64
		}{{"X1", 7, 1, 2}, {"X2", 5, 1, 1}, {"X3", 10, 0, 0}} {
			res, err := tx.Exec(
				"INSERT INTO reward_items (family_id, title, points, active, sort, created_at) VALUES (?,?,?,?,?,?)",
				f.aFam, it.title, it.points, it.active, it.sort, now)
			if err != nil {
				return err
			}
			// X2 只给娃A；其余不写关联行 = 所有孩子
			if it.title == "X2" {
				id, _ := res.LastInsertId()
				if _, err := tx.Exec("INSERT INTO reward_item_children (reward_item_id, child_id) VALUES (?,?)", id, f.aChild); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(
			"INSERT INTO reward_items (family_id, title, points, created_at) VALUES (?,?,?,?)",
			f.bFam, "B项", 4, now); err != nil {
			return err
		}
		// A 家奖品：2 活 + 1 停用
		for _, pz := range []struct {
			name   string
			active int64
		}{{"PA", 1}, {"PB", 1}, {"PC", 0}} {
			if _, err := tx.Exec(
				"INSERT INTO prizes (family_id, name, active, created_at) VALUES (?,?,?,?)",
				f.aFam, pz.name, pz.active, now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(
			"INSERT INTO prizes (family_id, name, created_at) VALUES (?,?,?)",
			f.bFam, "PB奖", now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	return f
}

func TestLoadAllRebuild(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)

	s := New()
	if err := s.LoadAll(dbs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}

	if got := s.Child(f.aChild).Balance; got != 10 {
		t.Errorf("A 孩子余额 = %d, want 10", got)
	}
	if got := s.Child(f.bChild).Balance; got != 3 {
		t.Errorf("B 孩子余额 = %d, want 3", got)
	}

	sess, ok := s.GetSession("hash-valid")
	if !ok {
		t.Fatal("有效会话应加载")
	}
	if sess.UserID != f.aParent || sess.FamilyID != f.aFam || sess.Role != "parent" {
		t.Errorf("会话内容不符: %+v", sess)
	}
	if _, ok := s.GetSession("hash-expired"); ok {
		t.Error("过期会话不应加载")
	}

	fc := s.Family(f.aFam)
	if fc == nil {
		t.Fatal("A 家配置应已加载")
	}
	if len(fc.Items) != 2 {
		t.Fatalf("A 家 active 积分项 = %d, want 2", len(fc.Items))
	}
	if fc.Items[0].Title != "X2" || fc.Items[1].Title != "X1" {
		t.Errorf("积分项应按 sort 排序: %q %q", fc.Items[0].Title, fc.Items[1].Title)
	}
	if fc.Items[1].Points != 7 {
		t.Errorf("X1 分值 = %d, want 7", fc.Items[1].Points)
	}
	if len(fc.Prizes) != 2 {
		t.Errorf("A 家 active 奖品 = %d, want 2", len(fc.Prizes))
	}
	if fc.SingleCost != 6 || fc.DoubleCost != 9 {
		t.Errorf("A 家定价 = %d/%d, want 6/9", fc.SingleCost, fc.DoubleCost)
	}

	fb := s.Family(f.bFam)
	if fb == nil || len(fb.Items) != 1 || len(fb.Prizes) != 1 {
		t.Errorf("B 家配置不符: %+v", fb)
	}

	if len(fc.Items[0].ChildIDs) != 1 || fc.Items[0].ChildIDs[0] != f.aChild {
		t.Errorf("X2 的 ChildIDs = %v, want [%d]", fc.Items[0].ChildIDs, f.aChild)
	}
	if len(fc.Items[1].ChildIDs) != 0 {
		t.Errorf("X1 应为所有孩子（ChildIDs 为空）: %v", fc.Items[1].ChildIDs)
	}
}

func TestRewardItemAppliesTo(t *testing.T) {
	all := RewardItem{ID: 1}
	if !all.AppliesTo(42) || !all.AppliesTo(7) {
		t.Error("未指定孩子应对所有人生效")
	}
	scoped := RewardItem{ID: 2, ChildIDs: []int64{7, 9}}
	if !scoped.AppliesTo(7) || !scoped.AppliesTo(9) {
		t.Error("指定孩子应生效")
	}
	if scoped.AppliesTo(8) {
		t.Error("未指定的孩子不应生效")
	}
}

func TestLoadAllRepairsBalance(t *testing.T) {
	dbs := newDB(t)
	f := seed(t, dbs)

	s := New()
	if err := s.LoadAll(dbs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}

	if got := s.Child(f.cChild).Balance; got != 90 {
		t.Errorf("C 孩子内存余额 = %d, want 90（账单 SUM 为准）", got)
	}
	var dbBal int64
	if err := dbs.Read.QueryRow("SELECT balance FROM users WHERE id=?", f.cChild).Scan(&dbBal); err != nil {
		t.Fatalf("查 DB: %v", err)
	}
	if dbBal != 90 {
		t.Errorf("DB users.balance = %d, want 90（应已修复）", dbBal)
	}
}

func TestDayCounter(t *testing.T) {
	s := New()
	s.BumpEarnsToday(1, "2026-11-25")
	s.BumpEarnsToday(1, "2026-11-25")
	s.BumpEarnsToday(1, "2026-11-25")
	s.BumpEarnsToday(2, "2026-11-25")

	if got := s.EarnsToday(1, "2026-11-25"); got != 3 {
		t.Errorf("家庭1 今日 = %d, want 3", got)
	}
	if got := s.EarnsToday(2, "2026-11-25"); got != 1 {
		t.Errorf("家庭2 今日 = %d, want 1", got)
	}
	if got := s.EarnsToday(1, "2026-11-26"); got != 0 {
		t.Errorf("家庭1 次日 = %d, want 0", got)
	}
}

func TestSessionMap(t *testing.T) {
	s := New()
	sess := Session{TokenHash: "h", UserID: 7, FamilyID: 3, Role: "child", ExpiresAt: 99}
	s.PutSession(sess)

	got, ok := s.GetSession("h")
	if !ok || got.UserID != 7 || got.Role != "child" {
		t.Errorf("GetSession 不符: %+v ok=%v", got, ok)
	}

	s.DeleteSession("h")
	if _, ok := s.GetSession("h"); ok {
		t.Error("删除后不应存在")
	}
}

// seedPetFam 建一个带显式宠物定价的家庭：家长 + 两个 active 孩子。
func seedPetFam(t *testing.T, dbs *db.DBs) (fam, child, child2 int64) {
	t.Helper()
	now := time.Now().UnixMilli()
	err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			"INSERT INTO families (name, single_draw_cost, double_draw_cost, pet_adopt_cost, pet_feed_cost, pet_bath_cost, pet_treat_cost, created_at) VALUES (?,?,?,?,?,?,?,?)",
			"P家", 6, 9, 11, 2, 1, 4, now)
		if err != nil {
			return err
		}
		if fam, err = res.LastInsertId(); err != nil {
			return err
		}
		mkUser := func(role, uname, disp string) (int64, error) {
			res, err := tx.Exec(
				"INSERT INTO users (family_id, role, username, password_hash, display_name, balance, active, created_at) VALUES (?,?,?,?,?,0,1,?)",
				fam, role, uname, "h", disp, now)
			if err != nil {
				return 0, err
			}
			return res.LastInsertId()
		}
		if _, err = mkUser("parent", "pk_pa", "宠爸"); err != nil {
			return err
		}
		if child, err = mkUser("child", "pk_a", "宠娃A"); err != nil {
			return err
		}
		child2, err = mkUser("child", "pk_b", "宠娃B")
		return err
	})
	if err != nil {
		t.Fatalf("seedPetFam: %v", err)
	}
	return fam, child, child2
}

// insPet 插入一只宠物（sick=0）。
func insPet(t *testing.T, dbs *db.DBs, fam, child int64, uuid string, growth, satiety, clean, anchor, adopted int64) {
	t.Helper()
	now := time.Now().UnixMilli()
	err := dbs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(
			`INSERT INTO pets (uuid, family_id, child_id, species, breed, variant, personality, name, growth, satiety, cleanliness, sick, anchor_at, adopted_at, created_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,0,?,?,?)`,
			uuid, fam, child, "cat", "orange", "common", "calm", "咪咪",
			growth, satiety, clean, anchor, adopted, now)
		return err
	})
	if err != nil {
		t.Fatalf("insPet %s: %v", uuid, err)
	}
}

func TestLoadAllPetsAndPrices(t *testing.T) {
	dbs := newDB(t)
	fam, child, child2 := seedPetFam(t, dbs)
	now := time.Now().UnixMilli()
	insPet(t, dbs, fam, child, "cur-1", 5, 77, 66, now-300, now-6000)
	insPet(t, dbs, fam, child, "cur-2", 12, 88, 99, now-100, now-2000)

	s := New()
	if err := s.LoadAll(dbs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}

	c := s.Child(child)
	if len(c.Pets) != 2 {
		t.Fatalf("child 宠物数 = %d, want 2", len(c.Pets))
	}
	if c.Pets[0].UUID != "cur-1" || c.Pets[1].UUID != "cur-2" {
		t.Errorf("宠物顺序 = %q/%q, want cur-1/cur-2", c.Pets[0].UUID, c.Pets[1].UUID)
	}
	if c.Pets[0].Satiety != 77 || c.Pets[0].Cleanliness != 66 || c.Pets[0].Growth != 5 {
		t.Errorf("Pet[0] 数值 = %d/%d/%d, want 77/66/5", c.Pets[0].Satiety, c.Pets[0].Cleanliness, c.Pets[0].Growth)
	}
	if c.Pets[0].AnchorAt != now-300 || c.Pets[0].AdoptedAt != now-6000 {
		t.Errorf("Pet[0] 时间 = %d/%d, want %d/%d", c.Pets[0].AnchorAt, c.Pets[0].AdoptedAt, now-300, now-6000)
	}
	if len(s.Child(child2).Pets) != 0 {
		t.Errorf("child2 无宠物，Pets 数 = %d, want 0", len(s.Child(child2).Pets))
	}

	fc := s.Family(fam)
	if fc == nil {
		t.Fatal("家庭配置应已加载")
	}
	if fc.PetAdoptCost != 11 || fc.PetFeedCost != 2 || fc.PetBathCost != 1 || fc.PetTreatCost != 4 {
		t.Errorf("宠物定价 = %d/%d/%d/%d, want 11/2/1/4",
			fc.PetAdoptCost, fc.PetFeedCost, fc.PetBathCost, fc.PetTreatCost)
	}
}

func TestLoadPetsHydrate(t *testing.T) {
	dbs := newDB(t)
	fam, child, _ := seedPetFam(t, dbs)
	now := time.Now().UnixMilli()

	s := New()
	if err := s.LoadAll(dbs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(s.Child(child).Pets) != 0 {
		t.Fatal("初始应无宠物")
	}

	insPet(t, dbs, fam, child, "cur-1", 2, 90, 85, now-100, now-5000)
	insPet(t, dbs, fam, child, "cur-2", 8, 70, 60, now-50, now-3000)
	if err := s.LoadPets(dbs, child); err != nil {
		t.Fatalf("LoadPets: %v", err)
	}
	list := s.Child(child).Pets
	if len(list) != 2 || list[0].UUID != "cur-1" || list[1].UUID != "cur-2" {
		t.Fatalf("LoadPets 后 Pets = %+v, want [cur-1 cur-2]", list)
	}
	if list[0].Satiety != 90 || list[0].Cleanliness != 85 || list[0].Growth != 2 {
		t.Errorf("Pet[0] 数值 = %d/%d/%d, want 90/85/2", list[0].Satiety, list[0].Cleanliness, list[0].Growth)
	}
}

// insAchievement 插一个成就（adult_pets / N=3 / 奖励 20），返回 id。
func insAchievement(t *testing.T, dbs *db.DBs, fam int64, title string, active int64) int64 {
	t.Helper()
	var id int64
	err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(
			"INSERT INTO achievements (family_id, title, condition_type, condition_value, reward_points, active, created_at) VALUES (?,?,?,?,?,?,?)",
			fam, title, "adult_pets", 3, 20, active, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		t.Fatalf("insAchievement %s: %v", title, err)
	}
	return id
}

func TestLoadAllAchievements(t *testing.T) {
	dbs := newDB(t)
	fam, child, child2 := seedPetFam(t, dbs)
	on := insAchievement(t, dbs, fam, "养大第一只", 1)
	insAchievement(t, dbs, fam, "已停用的成就", 0)
	doneAt := time.Now().UnixMilli()
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO achievement_state (achievement_id, child_id, achieved_at) VALUES (?,?,?)", on, child, doneAt)
		return err
	}); err != nil {
		t.Fatalf("铺达成标记: %v", err)
	}

	s := New()
	if err := s.LoadAll(dbs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	fc := s.Family(fam)
	if fc == nil || len(fc.Achievements) != 2 {
		t.Fatalf("家庭成就快照 = %+v, want 2 个（含停用）", fc)
	}
	a := fc.Achievements[0]
	if a.ID != on || a.Title != "养大第一只" || a.ConditionType != "adult_pets" ||
		a.ConditionValue != 3 || a.RewardPoints != 20 || !a.Active {
		t.Errorf("成就快照不符: %+v", a)
	}
	if fc.Achievements[1].Active {
		t.Errorf("停用成就应为 Active=false: %+v", fc.Achievements[1])
	}
	done, _ := s.Child(child).AchievementSnapshot()
	if len(done) != 1 || done[on] != doneAt {
		t.Errorf("child 达成标记 = %v, want {%d: %d}", done, on, doneAt)
	}
	done2, _ := s.Child(child2).AchievementSnapshot()
	if done2 == nil || len(done2) != 0 {
		t.Errorf("child2 不应有达成标记（且 map 非 nil）: %v", done2)
	}
}

func TestLoadAchievementsHydrate(t *testing.T) {
	dbs := newDB(t)
	fam, child, _ := seedPetFam(t, dbs)
	on := insAchievement(t, dbs, fam, "养大第一只", 1)
	s := New()
	if err := s.LoadAll(dbs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec("INSERT INTO achievement_state (achievement_id, child_id, achieved_at) VALUES (?,?,?)", on, child, int64(123))
		return err
	}); err != nil {
		t.Fatalf("铺达成标记: %v", err)
	}
	if err := s.LoadAchievements(dbs, child); err != nil {
		t.Fatalf("LoadAchievements: %v", err)
	}
	done, _ := s.Child(child).AchievementSnapshot()
	if len(done) != 1 || done[on] != 123 {
		t.Errorf("LoadAchievements 后标记 = %v, want {%d: 123}", done, on)
	}
}
