# 领养宠物成就迁移（0006）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让已经应用过 0005 的库也能用「领养宠物」（`adopted_pets`）：新增迁移 `0006_adopted_pets.sql` 重建 `achievements` 表，把该类型加进 `condition_type` 的 CHECK；0005 恢复成已应用的文本。

**Architecture:** 条件类型的判定、校验、摘要与前端都已在 `5e7035c` / `25b064a` 完成，这次只动数据库层。SQLite 不能改 CHECK，照 0005 重建 ledger 的四步（新表 → `INSERT...SELECT` 显式列清单 → DROP → RENAME）重建 `achievements`，行按原 id 搬运；连接没开 `foreign_keys`，DROP 不会被子表行拦下。迁移器按版本号判断是否已应用、不看内容——所以已应用的 0005 不能回改，只能追加 0006。

**Tech Stack:** Go 1.27（stdlib database/sql）、SQLite（modernc，纯 Go）。

**Spec:** `docs/superpowers/specs/2026-12-09-achievements-design.md`（§6.2 第 5 条、§7、§9、决策 AD、「上手验收后修订（2026-12-11）」#2）

## Global Constraints

- `migrations/0005_achievements.sql` 恢复成提交 `392cd48` 时的文本（`condition_type` 七种类型）；已应用的迁移此后不再回改。新类型只由 `migrations/0006_adopted_pets.sql` 带来。
- 0006 只重建 `achievements` 一张表：列定义与索引 `idx_achievements_family` 和 0005 逐字一致，唯一差别是 `condition_type` 的 CHECK 多一个 `'adopted_pets'`（八种的顺序：`'item_count','adult_pets','adopted_pets','total_earn_points','collection_adult','collection_adopted','species_collection_adult','species_collection_adopted'`）。行按原 id 搬运。
- 不改 Go 业务代码（handler 已支持 `adopted_pets`）、不改迁移器 `internal/db/migrate.go`、不重建 `achievement_state` 或 `ledger`。
- 迁移数变为 6（`schema_migrations` 行数 6）。已知限制、不提供修复：`schema_migrations` 里已经记录版本 6 的库（2026-12-10 中间版本的 0006）会跳过新的 0006。
- 工作树里有用户自己的未提交改动（`web/vite.config.ts`，以及未跟踪的 `.agents/`、`skills-lock.json`）：不要改动或还原它们，提交时只 `git add` 本任务列出的文件。
- Go 工具链必须用 `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe`（PATH 上的 go 是 1.20，太旧）。

## Review Focus

- 停在 0005 的库，已有成就行、达成记录、引用成就的 🏆 账单行：升级后逐列不变、id 不变、引用仍指向同一行 → Task 1 Step 2。
- 升级前 0005 不接受 `adopted_pets`；升级后可写、自增从旧的最大 id 续接、非法类型仍被拒 → Task 1 Step 2。
- 重建不留下临时表 `achievements_new`，索引 `idx_achievements_family` 必须重建 → Task 1 Step 2。
- 全新库：0005 建表后 0006 立刻再重建一次，结果相同；重复启动幂等 → Task 1 Step 2 的迁移数断言 + Step 5 的 httpapi / app 测试（都用全新库）。
- `achievement_state` 与 `ledger` 的表定义按名字引用 `achievements`，DROP 时不能被子表行拦下（连接没开 `foreign_keys`）→ Task 1 Step 2 铺了子表行即钉住。
- 记录过版本 6 的库会跳过 0006：文档已写明，验收时在演示库副本上确认 → Task 2。

---

### Task 1: 新增迁移 0006、0005 恢复原样、迁移测试

**Files:**
- Modify: `migrations/0005_achievements.sql:9-11`
- Create: `migrations/0006_adopted_pets.sql`
- Test: `internal/db/migrate_test.go`

**Interfaces:**
- Consumes: `(*DBs).Migrate(fsys fs.FS)`——按文件名序执行、按版本号跳过已应用，每个迁移在 `WithTx` 的单个事务里执行；测试用 `fstest.MapFS` 装一部分迁移文件来模拟停在旧版本的库。
- Produces: 版本 6 的迁移。全新库与停在 0005 的库升级后，`achievements.condition_type` 都接受 `adopted_pets`。

- [ ] **Step 1: 0005 恢复成已应用的文本**

`migrations/0005_achievements.sql` 的 `condition_type` CHECK 改回下面三行（与提交 `392cd48` 逐字一致，文件其余内容不动）：

```sql
  condition_type TEXT NOT NULL CHECK (condition_type IN
    ('item_count','adult_pets','total_earn_points','collection_adult','collection_adopted',
     'species_collection_adult','species_collection_adopted')),
```

- [ ] **Step 2: 写失败的迁移测试**

a. `internal/db/migrate_test.go` 里五处迁移数断言从 5 改成 6——`TestMigrateIdempotent`、`TestMigrateFromV1`、`TestMigrateFromV2AddsUserAgent`、`TestMigrateFromV3PreservesLedger`、`TestMigrateFromV4PreservesLedger` 各一处：`n != 5` → `n != 6`，`want 5` → `want 6`。

b. 在 `TestMigrateFromV4PreservesLedger` 之后新增：

```go
// TestMigrateFromV5PreservesAchievements：停在 0005 的库（成就已建、有的已达成、账单里有引用成就的 🏆 行）
// 升级到 0006 时 achievements 整表重建——旧行逐列不变、id 不变（achievement_state 与 ledger.ref_achievement_id
// 靠 id 关联），自增从旧的最大 id 续接；「领养宠物」从此可写，非法类型仍被拒，临时表不残留。
func TestMigrateFromV5PreservesAchievements(t *testing.T) {
	dbs := open(t)
	old := fstest.MapFS{}
	for _, name := range []string{
		"0001_init.sql", "0002_reward_item_children.sql", "0003_ledger_user_agent.sql", "0004_pets.sql",
		"0005_achievements.sql",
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
		_, err = tx.Exec(`INSERT INTO achievements (family_id, title, condition_type, condition_value, ref_species, reward_points, active, created_at)
			VALUES (?, '成年', 'adult_pets', 1, NULL, 5, 1, ?),
			       (?, '鸡格', 'collection_adopted', 2, 'chicken', 3, 0, ?),
			       (?, '多物种', 'species_collection_adult', 1, NULL, 7, 1, ?)`, fid, now, fid, now, fid, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO achievement_state (achievement_id, child_id, achieved_at) VALUES (1, ?, ?)`, cid, now)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, ref_achievement_id, note, created_at)
			VALUES ('old-ach', ?, ?, 5, 5, 'achievement', 1, '达成成就「成年」', ?)`, fid, cid, now)
		return err
	}); err != nil {
		t.Fatalf("铺旧行: %v", err)
	}
	// 升级前：0005 的 CHECK 还不认「领养宠物」
	err := dbs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO achievements (family_id, title, condition_type, condition_value, reward_points, created_at)
			VALUES (?, 'x', 'adopted_pets', 1, 1, ?)`, fid, now)
		return err
	})
	if err == nil {
		t.Fatalf("0005 不应接受 adopted_pets")
	}

	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("升级到 0006: %v", err)
	}
	var n int64
	dbs.Read.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n)
	if n != 6 {
		t.Errorf("schema_migrations 行数 = %d, want 6", n)
	}

	type achRow struct {
		id, value, reward, active, createdAt int64
		title, ctype, species                string
	}
	rows, err := dbs.Read.Query(`SELECT id, title, condition_type, condition_value, ref_species, reward_points, active, created_at
		FROM achievements ORDER BY id`)
	if err != nil {
		t.Fatalf("读 achievements: %v", err)
	}
	var got []achRow
	for rows.Next() {
		var r achRow
		var species sql.NullString
		if err := rows.Scan(&r.id, &r.title, &r.ctype, &r.value, &species, &r.reward, &r.active, &r.createdAt); err != nil {
			t.Fatalf("扫 achievements: %v", err)
		}
		r.species = species.String
		got = append(got, r)
	}
	rows.Close()
	want := []achRow{
		{1, 1, 5, 1, now, "成年", "adult_pets", ""},
		{2, 2, 3, 0, now, "鸡格", "collection_adopted", "chicken"},
		{3, 1, 7, 1, now, "多物种", "species_collection_adult", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("achievements 行数 = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 行 = %+v, want %+v", i+1, got[i], want[i])
		}
	}

	var stateChild, stateAt int64
	if err := dbs.Read.QueryRow(`SELECT child_id, achieved_at FROM achievement_state WHERE achievement_id = 1`).
		Scan(&stateChild, &stateAt); err != nil {
		t.Fatalf("读 achievement_state: %v", err)
	}
	if stateChild != cid || stateAt != now {
		t.Errorf("achievement_state 被改写: %d %d, want %d %d", stateChild, stateAt, cid, now)
	}
	var refAch sql.NullInt64
	if err := dbs.Read.QueryRow(`SELECT ref_achievement_id FROM ledger WHERE uuid = 'old-ach'`).Scan(&refAch); err != nil {
		t.Fatalf("读 ledger: %v", err)
	}
	if !refAch.Valid || refAch.Int64 != 1 {
		t.Errorf("ledger.ref_achievement_id = %v, want 1", refAch)
	}

	var newID int64
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO achievements (family_id, title, condition_type, condition_value, reward_points, created_at)
			VALUES (?, '铲屎官', 'adopted_pets', 3, 9, ?)`, fid, now)
		if err != nil {
			return err
		}
		newID, err = res.LastInsertId()
		return err
	}); err != nil {
		t.Fatalf("插入 adopted_pets 行: %v", err)
	}
	if newID != 4 {
		t.Errorf("新行 id = %d, want 4（自增应从旧行最大值续接）", newID)
	}
	if err := dbs.WithTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO achievements (family_id, title, condition_type, condition_value, reward_points, created_at)
			VALUES (?, 'x', 'bogus', 1, 1, ?)`, fid, now)
		return err
	}); err == nil {
		t.Errorf("非法条件类型应被 CHECK 拒绝")
	}

	var idx string
	if err := dbs.Read.QueryRow(`SELECT name FROM sqlite_master WHERE type='index' AND name='idx_achievements_family'`).
		Scan(&idx); err != nil {
		t.Errorf("idx_achievements_family 应已重建: %v", err)
	}
	var leftover int64
	dbs.Read.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='achievements_new'`).Scan(&leftover)
	if leftover != 0 {
		t.Errorf("临时表 achievements_new 应已改名，残留 %d 个", leftover)
	}
}
```

- [ ] **Step 3: 跑测试确认失败**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/db -count=1`
Expected: FAIL——五个旧测试报 `schema_migrations 行数 = 5, want 6`；新测试在迁移数与「插入 adopted_pets 行」处失败（CHECK constraint failed）。

- [ ] **Step 4: 新建迁移 0006**

`migrations/0006_adopted_pets.sql`：

```sql
-- 0006_adopted_pets.sql：成就条件类型加「领养宠物」（adopted_pets，设计文档 2026-12-09-achievements-design.md §6.2、§7）。
-- 0005 已经应用，已应用的迁移不回改；SQLite 又不能改 CHECK，所以 achievements 整表重建：
-- 列与索引和 0005 逐字一致，只有 condition_type 的 CHECK 多一个 'adopted_pets'。
-- id 原样搬运：achievement_state.achievement_id 与 ledger.ref_achievement_id 按名字引用本表，重建后仍指向同一行。
-- 已知限制：2026-12-10 的中间版本有过一个同版本号的 0006（跨物种类型，后并入 0005）；
-- schema_migrations 里已记录版本 6 的库会跳过本迁移（迁移器只按版本号判断），这类库需重建。

CREATE TABLE achievements_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  family_id INTEGER NOT NULL REFERENCES families(id),
  title TEXT NOT NULL,
  condition_type TEXT NOT NULL CHECK (condition_type IN
    ('item_count','adult_pets','adopted_pets','total_earn_points','collection_adult','collection_adopted',
     'species_collection_adult','species_collection_adopted')),
  condition_value INTEGER NOT NULL CHECK (condition_value > 0),
  ref_reward_item_id INTEGER REFERENCES reward_items(id),  -- 仅 item_count
  ref_species TEXT CHECK (ref_species IS NULL OR ref_species IN ('chicken','duck','cat','dog')), -- 仅 collection_*
  reward_points INTEGER NOT NULL CHECK (reward_points > 0),
  active INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL
);
INSERT INTO achievements_new (id, family_id, title, condition_type, condition_value, ref_reward_item_id, ref_species, reward_points, active, created_at)
  SELECT id, family_id, title, condition_type, condition_value, ref_reward_item_id, ref_species, reward_points, active, created_at FROM achievements;
DROP TABLE achievements;
ALTER TABLE achievements_new RENAME TO achievements;
CREATE INDEX idx_achievements_family ON achievements(family_id, active);
```

- [ ] **Step 5: 跑测试确认通过**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/db ./internal/httpapi ./internal/app -count=1`
Expected: PASS（httpapi / app 的测试都从全新库起步，等于顺带验证「0005 建表 → 0006 重建」）

- [ ] **Step 6: 静态检查、格式检查、提交**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe vet ./...`
Expected: 无输出

Run（工作副本可能是 CRLF，`gofmt -l` 会误报，所以用这条）:
```bash
f=internal/db/migrate_test.go
diff <(tr -d '\r' < "$f") <(tr -d '\r' < "$f" | C:/Users/Ryan/sdk/go1.27.4/bin/gofmt.exe) >/dev/null || echo "需要 gofmt: $f"
```
Expected: 无输出（有输出就对那个文件跑 `gofmt -w` 后重跑 Step 5）

Run:
```bash
git add migrations/0005_achievements.sql migrations/0006_adopted_pets.sql internal/db/migrate_test.go
git commit -m "fix(db): 新增 0006 迁移为 achievements 表加领养宠物类型" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: 端到端验收（主 agent 执行，不入实现者任务）

- **全新库**：新二进制 + 全新临时库，`-addr 127.0.0.1:18082 -db <临时目录>/preview.db` → `schema_migrations` 6 行；重跑 `adopted-api.mjs setup`（13 项）。
- **升级路径**：`git archive 392cd48` 导出到临时目录构建旧二进制（0005 七种类型、五个迁移），在 18083 上用全新库铺数据——建家长 / 孩子、若干旧类型成就，给孩子加分并结算，让一部分成就达成（产生 `achievement_state` 与 🏆 账单行）；停旧服务，把库文件复制一份交给新二进制（18082）→ 启动即应用 0006，旧成就与进度逐项不变，新建 `adopted_pets` 成功，孩子再结算不重发奖。
- **已知限制**：把 18080 演示库复制一份（不碰原库、不停演示服务）交给新二进制 → 0006 被跳过，新建 `adopted_pets` 失败（500）。
- 收尾：停掉 18082 / 18083，删除临时目录；不碰 8080 的 nginx、18080 的演示服务与 小明 / 小雨。
