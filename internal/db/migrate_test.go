package db

import (
	"database/sql"
	"testing"
	"testing/fstest"

	"good-habit/migrations"
)

func TestMigrateFresh(t *testing.T) {
	dbs := open(t)
	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	for _, table := range []string{
		"families", "users", "reward_items", "reward_item_children", "prizes",
		"draws", "pets", "achievements", "achievement_state", "ledger", "sessions", "schema_migrations",
	} {
		var name string
		err := dbs.Read.QueryRow(
			"SELECT name FROM sqlite_master WHERE type='table' AND name=?", table,
		).Scan(&name)
		if err != nil {
			t.Fatalf("表 %s 应已创建: %v", table, err)
		}
	}
}

func TestMigrateIdempotent(t *testing.T) {
	dbs := open(t)
	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("第一次 Migrate: %v", err)
	}
	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("第二次 Migrate 应幂等: %v", err)
	}
	var n int64
	if err := dbs.Read.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n); err != nil {
		t.Fatalf("查 schema_migrations: %v", err)
	}
	if n != 6 {
		t.Errorf("schema_migrations 行数 = %d, want 6", n)
	}
}

// TestMigrateFromV1：线上库停在 0001 时，升级必须原地补上后续迁移。
func TestMigrateFromV1(t *testing.T) {
	dbs := open(t)
	v1, err := migrations.FS.ReadFile("0001_init.sql")
	if err != nil {
		t.Fatalf("读 0001: %v", err)
	}
	if err := dbs.Migrate(fstest.MapFS{"0001_init.sql": &fstest.MapFile{Data: v1}}); err != nil {
		t.Fatalf("迁到 0001: %v", err)
	}
	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("升级到最新: %v", err)
	}
	var n int64
	dbs.Read.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n)
	if n != 6 {
		t.Errorf("schema_migrations 行数 = %d, want 6", n)
	}
	var name string
	if err := dbs.Read.QueryRow(
		"SELECT name FROM sqlite_master WHERE type='table' AND name='reward_item_children'",
	).Scan(&name); err != nil {
		t.Errorf("reward_item_children 应已创建: %v", err)
	}
}

// TestMigrateFromV2AddsUserAgent：线上库停在 0002 时，升级必须原地给 ledger 补上 user_agent 列
// （仓库里首个 ALTER TABLE ... ADD COLUMN），历史行读出空串。
func TestMigrateFromV2AddsUserAgent(t *testing.T) {
	dbs := open(t)
	old := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_reward_item_children.sql"} {
		b, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatalf("读 %s: %v", name, err)
		}
		old[name] = &fstest.MapFile{Data: b}
	}
	if err := dbs.Migrate(old); err != nil {
		t.Fatalf("迁到 0002: %v", err)
	}
	// 按 0002 的旧列清单铺一行账单（没有 user_agent）
	now := int64(1730000000000)
	err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO families (name, created_at) VALUES ('老家', ?)`, now)
		if err != nil {
			return err
		}
		fid, _ := res.LastInsertId()
		res, err = tx.Exec(`INSERT INTO users (family_id, role, username, password_hash, display_name, created_at)
			VALUES (?, 'child', 'oldkid', 'x', '老娃', ?)`, fid, now)
		if err != nil {
			return err
		}
		cid, _ := res.LastInsertId()
		_, err = tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, created_at)
			VALUES ('old-1', ?, ?, 5, 5, 'earn', ?)`, fid, cid, now)
		return err
	})
	if err != nil {
		t.Fatalf("铺旧行: %v", err)
	}

	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("升级到最新: %v", err)
	}
	var n int64
	dbs.Read.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n)
	if n != 6 {
		t.Errorf("schema_migrations 行数 = %d, want 6", n)
	}
	var typ string
	var notnull int
	var dflt sql.NullString
	err = dbs.Read.QueryRow(
		"SELECT type, [notnull], dflt_value FROM pragma_table_info('ledger') WHERE name = 'user_agent'",
	).Scan(&typ, &notnull, &dflt)
	if err != nil {
		t.Fatalf("user_agent 列应已存在: %v", err)
	}
	if typ != "TEXT" || notnull != 1 || dflt.String != "''" {
		t.Errorf("user_agent 定义 = type=%s notnull=%d dflt=%q, want TEXT / 1 / ''", typ, notnull, dflt.String)
	}
	var ua string
	if err := dbs.Read.QueryRow("SELECT user_agent FROM ledger WHERE uuid = 'old-1'").Scan(&ua); err != nil {
		t.Fatalf("读旧行 user_agent: %v", err)
	}
	if ua != "" {
		t.Errorf("旧行 user_agent = %q, want 空串", ua)
	}
}

// TestMigrateFromV3PreservesLedger：线上库停在 0003 时，重建 ledger 不得丢行——
// 旧行 id/uuid/kind/金额/备注/UA 原样、pet_action 补默认空串、自增 id 从旧最大值继续递增。
func TestMigrateFromV3PreservesLedger(t *testing.T) {
	dbs := open(t)
	old := fstest.MapFS{}
	for _, name := range []string{
		"0001_init.sql", "0002_reward_item_children.sql", "0003_ledger_user_agent.sql",
	} {
		b, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatalf("读 %s: %v", name, err)
		}
		old[name] = &fstest.MapFile{Data: b}
	}
	if err := dbs.Migrate(old); err != nil {
		t.Fatalf("迁到 0003: %v", err)
	}
	// 按 0003 列清单铺 family、child 与三行账单（余额链 5 → 3 → 7；UA 一空一有）
	now := int64(1730000000000)
	var fid, cid int64
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO families (name, created_at) VALUES ('老家', ?)`, now)
		if err != nil {
			return err
		}
		fid, _ = res.LastInsertId()
		res, err = tx.Exec(`INSERT INTO users (family_id, role, username, password_hash, display_name, created_at)
			VALUES (?, 'child', 'oldkid', 'x', '老娃', ?)`, fid, now)
		if err != nil {
			return err
		}
		cid, _ = res.LastInsertId()
		_, err = tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, note, user_agent, created_at)
			VALUES ('old-1', ?, ?, 5, 5, 'earn', NULL, '', ?)`, fid, cid, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, note, user_agent, created_at)
			VALUES ('old-2', ?, ?, -2, 3, 'adjust', '备注', 'ua-x', ?)`, fid, cid, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, note, user_agent, created_at)
			VALUES ('old-3', ?, ?, 4, 7, 'earn', NULL, '', ?)`, fid, cid, now)
		return err
	}); err != nil {
		t.Fatalf("铺旧行: %v", err)
	}

	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("升级到最新: %v", err)
	}
	var n int64
	if err := dbs.Read.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n); err != nil {
		t.Fatalf("查 schema_migrations: %v", err)
	}
	if n != 6 {
		t.Errorf("schema_migrations 行数 = %d, want 6", n)
	}

	// 旧行逐列核对：迁移只重建表，不改写历史
	type row struct {
		id     int64
		uuid   string
		kind   string
		delta  int64
		bal    int64
		note   sql.NullString
		ua     string
		petAct string
	}
	want := []row{
		{1, "old-1", "earn", 5, 5, sql.NullString{}, "", ""},
		{2, "old-2", "adjust", -2, 3, sql.NullString{String: "备注", Valid: true}, "ua-x", ""},
		{3, "old-3", "earn", 4, 7, sql.NullString{}, "", ""},
	}
	for _, w := range want {
		var got row
		err := dbs.Read.QueryRow(`SELECT id, uuid, kind, delta, balance_after, note, user_agent, pet_action
			FROM ledger WHERE uuid = ?`, w.uuid).
			Scan(&got.id, &got.uuid, &got.kind, &got.delta, &got.bal, &got.note, &got.ua, &got.petAct)
		if err != nil {
			t.Errorf("读 %s: %v", w.uuid, err)
			continue
		}
		if got != w {
			t.Errorf("旧行 %s = %+v, want %+v（重建不得改写历史行）", w.uuid, got, w)
		}
	}

	var typ string
	var notnull int
	var dflt sql.NullString
	err := dbs.Read.QueryRow(
		"SELECT type, [notnull], dflt_value FROM pragma_table_info('ledger') WHERE name = 'pet_action'",
	).Scan(&typ, &notnull, &dflt)
	if err != nil {
		t.Fatalf("pet_action 列应已存在: %v", err)
	}
	if typ != "TEXT" || notnull != 1 || dflt.String != "''" {
		t.Errorf("pet_action 定义 = type=%s notnull=%d dflt=%q, want TEXT / 1 / ''", typ, notnull, dflt.String)
	}

	// kind='pet' 可写，自增 id 从旧最大值 3 继续递增到 4
	var newID int64
	err = dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, pet_action, note, user_agent, created_at)
			VALUES ('new-1', ?, ?, -3, 4, 'pet', 'feed', '小白', 'kid-ua', ?)`, fid, cid, now)
		if err != nil {
			return err
		}
		newID, err = res.LastInsertId()
		return err
	})
	if err != nil {
		t.Fatalf("插入 kind='pet' 行: %v", err)
	}
	if newID != 4 {
		t.Errorf("新行 id = %d, want 4（自增应从旧行最大值继续递增）", newID)
	}

	// kind 不在 CHECK 清单内必须被拒
	err = dbs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, created_at)
			VALUES ('bad-1', ?, ?, 1, 1, 'bogus', ?)`, fid, cid, now)
		return err
	})
	if err == nil {
		t.Errorf("kind='bogus' 应被 CHECK 拒绝")
	}
}

// TestMigrateFromV4PreservesLedger：线上库停在 0004 时，重建 ledger 不得丢行——
// 旧行逐列原样（含 pet_action / user_agent）、ref_achievement_id 为 NULL、自增 id 续接。
func TestMigrateFromV4PreservesLedger(t *testing.T) {
	dbs := open(t)
	old := fstest.MapFS{}
	for _, name := range []string{
		"0001_init.sql", "0002_reward_item_children.sql", "0003_ledger_user_agent.sql", "0004_pets.sql",
	} {
		b, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatalf("读 %s: %v", name, err)
		}
		old[name] = &fstest.MapFile{Data: b}
	}
	if err := dbs.Migrate(old); err != nil {
		t.Fatalf("迁到 0004: %v", err)
	}
	now := int64(1730000000000)
	var fid, cid int64
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO families (name, created_at) VALUES ('老家', ?)`, now)
		if err != nil {
			return err
		}
		fid, _ = res.LastInsertId()
		res, err = tx.Exec(`INSERT INTO users (family_id, role, username, password_hash, display_name, created_at)
			VALUES (?, 'child', 'oldkid', 'x', '老娃', ?)`, fid, now)
		if err != nil {
			return err
		}
		cid, _ = res.LastInsertId()
		_, err = tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, pet_action, note, user_agent, created_at)
			VALUES ('old-1', ?, ?, -3, 7, 'pet', 'feed', '小白', 'ua-x', ?)`, fid, cid, now)
		return err
	}); err != nil {
		t.Fatalf("铺旧行: %v", err)
	}

	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("升级到 0006: %v", err)
	}
	var n int64
	dbs.Read.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n)
	if n != 6 {
		t.Errorf("schema_migrations 行数 = %d, want 6", n)
	}
	var uuid, kind, petAct, note, ua string
	var refAch sql.NullInt64
	var delta, bal int64
	err := dbs.Read.QueryRow(`SELECT uuid, kind, delta, balance_after, pet_action, note, user_agent, ref_achievement_id
		FROM ledger WHERE uuid = 'old-1'`).
		Scan(&uuid, &kind, &delta, &bal, &petAct, &note, &ua, &refAch)
	if err != nil {
		t.Fatalf("读旧行: %v", err)
	}
	if uuid != "old-1" || kind != "pet" || delta != -3 || bal != 7 || petAct != "feed" ||
		note != "小白" || ua != "ua-x" || refAch.Valid {
		t.Errorf("旧行被改写: %s %s %d %d %s %q %q ref=%v", uuid, kind, delta, bal, petAct, note, ua, refAch)
	}
	var newID int64
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, ref_achievement_id, note, created_at)
			VALUES ('new-1', ?, ?, 20, 27, 'achievement', 999, '达成成就「老娃」', ?)`, fid, cid, now)
		if err != nil {
			return err
		}
		newID, err = res.LastInsertId()
		return err
	}); err != nil {
		t.Fatalf("插入 kind='achievement' 行: %v", err)
	}
	if newID != 2 {
		t.Errorf("新行 id = %d, want 2（自增应从旧行最大值续接）", newID)
	}
}

// TestMigrateFromV5PreservesAchievements：线上库停在 0005 时，0006 整表重建不得丢行——
// 五种旧类型各一行逐列原样（id/条件/物种/奖励/启用）、achievement_state 随行保留、
// 新条件类型可写且自增 id 从旧最大值续接。
func TestMigrateFromV5PreservesAchievements(t *testing.T) {
	dbs := open(t)
	old := fstest.MapFS{}
	for _, name := range []string{
		"0001_init.sql", "0002_reward_item_children.sql", "0003_ledger_user_agent.sql",
		"0004_pets.sql", "0005_achievements.sql",
	} {
		b, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatalf("读 %s: %v", name, err)
		}
		old[name] = &fstest.MapFile{Data: b}
	}
	if err := dbs.Migrate(old); err != nil {
		t.Fatalf("迁到 0005: %v", err)
	}

	// 铺 family、child，五种旧条件类型各一行（item_count 的 ref_reward_item_id 留 NULL，
	// CHECK 不强制它非空），active 0/1 混用；一行 achievement_state 指向 id=1。
	now := int64(1730000000000)
	var fid, cid int64
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO families (name, created_at) VALUES ('老家', ?)`, now)
		if err != nil {
			return err
		}
		fid, _ = res.LastInsertId()
		res, err = tx.Exec(`INSERT INTO users (family_id, role, username, password_hash, display_name, created_at)
			VALUES (?, 'child', 'oldkid', 'x', '老娃', ?)`, fid, now)
		if err != nil {
			return err
		}
		cid, _ = res.LastInsertId()
		for _, a := range []struct {
			id     int64
			cond   string
			val    int64
			refSp  any
			reward int64
			active int64
		}{
			{1, "item_count", 10, nil, 5, 1},
			{2, "adult_pets", 3, nil, 4, 1},
			{3, "total_earn_points", 200, nil, 3, 0},
			{4, "collection_adult", 2, "chicken", 2, 1},
			{5, "collection_adopted", 15, "cat", 1, 0},
		} {
			if _, err := tx.Exec(`INSERT INTO achievements
				(id, family_id, title, condition_type, condition_value, ref_reward_item_id, ref_species, reward_points, active, created_at)
				VALUES (?, ?, ?, ?, ?, NULL, ?, ?, ?, ?)`,
				a.id, fid, a.cond, a.cond, a.val, a.refSp, a.reward, a.active, now); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT INTO achievement_state (achievement_id, child_id, achieved_at) VALUES (1, ?, ?)`, cid, now)
		return err
	}); err != nil {
		t.Fatalf("铺旧行: %v", err)
	}

	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("升级到 0006: %v", err)
	}

	// 旧行逐列核对：迁移只重建表，不改写历史
	type achRow struct {
		id     int64
		cond   string
		val    int64
		refSp  sql.NullString
		reward int64
		active int64
	}
	want := []achRow{
		{1, "item_count", 10, sql.NullString{}, 5, 1},
		{2, "adult_pets", 3, sql.NullString{}, 4, 1},
		{3, "total_earn_points", 200, sql.NullString{}, 3, 0},
		{4, "collection_adult", 2, sql.NullString{String: "chicken", Valid: true}, 2, 1},
		{5, "collection_adopted", 15, sql.NullString{String: "cat", Valid: true}, 1, 0},
	}
	rows, err := dbs.Read.Query(`SELECT id, condition_type, condition_value, ref_species, reward_points, active
		FROM achievements ORDER BY id`)
	if err != nil {
		t.Fatalf("查成就: %v", err)
	}
	var got []achRow
	for rows.Next() {
		var r achRow
		if err := rows.Scan(&r.id, &r.cond, &r.val, &r.refSp, &r.reward, &r.active); err != nil {
			rows.Close()
			t.Fatalf("扫成就: %v", err)
		}
		got = append(got, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		t.Fatalf("遍历成就: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("成就行数 = %d, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("成就 %d = %+v, want %+v（重建不得改写历史行）", i, got[i], want[i])
		}
	}

	// 达成标记随行保留
	var stAch, stChild, stAt int64
	if err := dbs.Read.QueryRow(`SELECT achievement_id, child_id, achieved_at FROM achievement_state`).
		Scan(&stAch, &stChild, &stAt); err != nil {
		t.Fatalf("读 achievement_state: %v", err)
	}
	if stAch != 1 || stChild != cid || stAt != now {
		t.Errorf("achievement_state = %d/%d/%d, want 1/%d/%d", stAch, stChild, stAt, cid, now)
	}

	// 新条件类型可写，自增 id 从旧最大值 5 续接为 6
	var newID int64
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO achievements
			(family_id, title, condition_type, condition_value, reward_points, created_at)
			VALUES (?, '多种', 'species_collection_adopted', 4, 1, ?)`, fid, now)
		if err != nil {
			return err
		}
		newID, err = res.LastInsertId()
		return err
	}); err != nil {
		t.Fatalf("插入 species_collection_adopted 行: %v", err)
	}
	if newID != 6 {
		t.Errorf("新行 id = %d, want 6（自增应从旧行最大值续接）", newID)
	}
}

// TestMultiPetsAndPrices：同一孩子可同时领养多只宠物（无唯一约束限制）；
// 四项宠物价格默认 30 / 3 / 2 / 5。
func TestMultiPetsAndPrices(t *testing.T) {
	dbs := open(t)
	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	now := int64(1730000000000)
	var fid, cid int64
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO families (name, created_at) VALUES ('新家', ?)`, now)
		if err != nil {
			return err
		}
		fid, _ = res.LastInsertId()
		res, err = tx.Exec(`INSERT INTO users (family_id, role, username, password_hash, display_name, created_at)
			VALUES (?, 'child', 'petkid', 'x', '宠娃', ?)`, fid, now)
		if err != nil {
			return err
		}
		cid, _ = res.LastInsertId()
		return nil
	}); err != nil {
		t.Fatalf("铺 family/child: %v", err)
	}
	insertPet := func(uuid, species, breed, variant, personality, name string) error {
		return dbs.WithTx(func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO pets (uuid, family_id, child_id, species, breed, variant, personality, name, anchor_at, adopted_at, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				uuid, fid, cid, species, breed, variant, personality, name, now, now, now)
			return err
		})
	}

	if err := insertPet("pet-1", "dog", "shiba", "common", "calm", "小白"); err != nil {
		t.Fatalf("插第一只宠物: %v", err)
	}
	if err := insertPet("pet-2", "duck", "yellow", "rare", "glutton", "小黄"); err != nil {
		t.Fatalf("插第二只宠物应成功: %v", err)
	}
	if err := insertPet("pet-3", "chicken", "yellow", "ultra", "lively", "小黄鸡"); err != nil {
		t.Fatalf("插第三只宠物应成功: %v", err)
	}
	var cnt int64
	if err := dbs.Read.QueryRow("SELECT COUNT(*) FROM pets WHERE child_id = ?", cid).Scan(&cnt); err != nil {
		t.Fatalf("查宠物数: %v", err)
	}
	if cnt != 3 {
		t.Errorf("宠物行数 = %d, want 3", cnt)
	}

	var adopt, feed, bath, treat int64
	if err := dbs.Read.QueryRow(
		"SELECT pet_adopt_cost, pet_feed_cost, pet_bath_cost, pet_treat_cost FROM families",
	).Scan(&adopt, &feed, &bath, &treat); err != nil {
		t.Fatalf("查宠物价格: %v", err)
	}
	if adopt != 30 || feed != 3 || bath != 2 || treat != 5 {
		t.Errorf("宠物默认价 = %d/%d/%d/%d, want 30/3/2/5", adopt, feed, bath, treat)
	}
}
