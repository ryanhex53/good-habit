# 成就系统 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 家长可配置成就（5 种达成条件），孩子在打开页面时惰性结算并一次性领奖；奖励进账单（🏆 行，可按「🏆成就」筛选）并逐条播放庆祝（卡片 + 礼花）。同时让领养抽取向未集齐的图鉴格保底。

**Architecture:** 迁移 0005 建 `achievements` / `achievement_state` 并重建 `ledger`（新 kind `achievement` + `ref_achievement_id`）。成就进家庭快照、达成标记进 `ChildAcct`（孩子锁内读写）；发奖走既有组提交算子 `AchievementOp`（标记行、账单行、余额同一事务）。前端在孩子端"先结算后加载"，庆祝队列与礼花挂在应用层；家长端新增「成就」配置页。

**Tech Stack:** Go 1.27（stdlib `net/http` + SQLite，modernc）、Vue 3.5 `<script setup lang="ts">`、Tailwind 4 + daisyUI 5、原生 canvas 2D。验证：`go test ./...`、`npm --prefix web run build`、浏览器手工验收。

**Spec:** `docs/superpowers/specs/2026-12-09-achievements-design.md`（下文"设计文档"；每个任务开工前读它标注的小节）。

## Global Constraints

- 标识符逐字：条件类型 `item_count` / `adult_pets` / `total_earn_points` / `collection_adult` / `collection_adopted`；账单 kind `achievement`；🏆 行 note `达成成就「{标题}」`。
- 锁纪律（设计文档 §6.4、§8.7）：`ChildAcct.Achievements` 与 `Pets` 只在孩子锁内读写；**不得持着孩子锁查库**；结算顺序固定为 加锁拷贝 → 解锁查库 → 再加锁发奖。
- 双发防线三道都要有（设计文档 §8.3）：锁内核对内存标记；发奖前与 DB 标记对账（内存漏载只补内存、不发奖）；`achievement_state` 主键 + `ledger.uuid` 唯一约束。
- 校验与错误码（均 422）：名称 trim 后 1–30 个 rune 且不含控制字符 → `invalid_title`；奖励 1..100000 → `invalid_reward_points`；类型不在清单内 → `invalid_condition_type`；N 非法（基础三类 1..1,000,000，收集两类 1..该物种图鉴格数）→ `invalid_condition_value`；积分项引用与类型不匹配（`item_count` 缺积分项，或非 `item_count` 带了积分项）→ `invalid_condition`；收集类缺物种 / 物种非法，或非收集类带了物种 → `invalid_species`；创建时目标积分项已停用 → `item_inactive`；PATCH 改条件类型 / 目标积分项 / 目标物种 → `condition_locked`。跨家庭一律 404 `not_found`（复用 `owned()`）。校验失败的请求不得半写。
- 账单 `kind` 入参非法 → 422 `invalid_input`（与同 handler 的 childId / before / limit 一致）。
- 前端不新增运行时依赖、不加测试框架。daisyUI 的 `toggle` / `checkbox` / `radio` / `progress` 已被 `web/src/styles/app.css` 的 `exclude` 裁掉——开关用 `btn` + `aria-pressed`，下拉用原生 `<select class="select">`。
- 文案逐字：开关 `🏆成就`；开启态空列表 `还没有达成任何成就`；庆祝卡 `🎉 达成成就「{标题}」+{N} 积分！`；进度后缀 `·待结算`；`不适用`；领养面板说明 `图鉴没集齐时，每次都会开出还没有的品种和毛色`；页面标题与导航项均为 `成就`。
- 金额颜色：🏆 行沿用 `text-success`（不用 `text-warning`）。
- 每个后端任务结束 `go test ./... -timeout 300s` 全绿；每个前端任务结束 `npm --prefix web run build` 退出码 0。
- 提交：`<type>(<scope>): <中文标题>`，正文一句话，末尾一行 `Co-Authored-By: Claude Code <noreply@anthropic.com>`；只 `git add` 本任务列出的文件；不推送、不合并。
- 文中 Go 代码片段用空格缩进，落盘后以 gofmt 为准。

## 本机环境（每个任务都必须遵守）

- 工作目录：工作树 `D:/Ryan/Code/good-habit-pet-preview`（分支 `feat/pet`）；执行时若由 superpowers:using-git-worktrees 另开工作树，以它为准。不要 `cd` 到主检出 `D:/Ryan/Code/good-habit`（它在别的分支上）。
- Go：`C:/Users/Ryan/sdk/go1.27.4/bin/go.exe`（PATH 上的 `go` 是 1.20，太旧）。下文 `go test` / `go build` 均指它，默认在工作树根目录执行。
- `gofmt -l` 在本机全是误报（工作区是 CRLF）：真检查用 `diff <(tr -d '\r' < f.go) <(tr -d '\r' < f.go | C:/Users/Ryan/sdk/go1.27.4/bin/gofmt.exe)`。
- 不要运行 `build.sh` / `build.ps1`、`npm ci`；`web/node_modules` 已就位。`internal/webui/dist` 已被 gitignore，构建产物不入库。
- 8080 是用户自己的 nginx，绝不能占用或结束；浏览器验证一律用 `127.0.0.1:18080` + 临时库。仓库根的 `good-habit.db` 是用户的开发库，不要碰。
- `/api/auth/*` 每 IP 每分钟 10 次，连续 5 次密码错误锁号 10 分钟：测试一律用正确密码（`loginAs`）。
- 未跟踪的 `.agents/`、`skills-lock.json` 是用户自己的文件，不要提交、不要动。

## Review Focus

设计文档隐含、但最容易被真人用户撞到、而没有任务单独为它建流程的五种情况。每一条都已钉到 owning 任务：

1. **目标积分项被软删后**：成就管理列表照常带出积分项名与摘要（不 500），结算照常按历史流水发奖。（Task 6 测试、Task 7 测试）
2. **成就名称里的控制字符与 emoji**：含换行 → 422 `invalid_title`；30 个 emoji 可用，摘要照常。（Task 5 测试）
3. **结算无新达成时 `newlyAchieved` 必须是 `[]` 而不是 `null`**：前端要直接读它的长度。（Task 7 测试）
4. **切换「🏆成就」开关时上一页请求还在途**：列表只含当前筛选的行，不串页。（Task 11、Task 13 的会话号过期丢弃；Task 15 手工验收）
5. **两个物种都集齐后再领养**：允许重复，且仍按 70 / 25 / 5。（Task 9 测试）

---

### Task 1: 迁移 0005（成就表与账单重建）

**Files:**
- Create: `migrations/0005_achievements.sql`
- Test: `internal/db/migrate_test.go`

**Interfaces:**
- Produces: 表 `achievements(id, family_id, title, condition_type, condition_value, ref_reward_item_id, ref_species, reward_points, active, created_at)`，索引 `idx_achievements_family(family_id, active)`。
- Produces: 表 `achievement_state(achievement_id, child_id, achieved_at)`，主键 `(achievement_id, child_id)`，索引 `idx_achievement_state_child(child_id)`。
- Produces: `ledger` 的 kind 清单加入 `achievement`，新列 `ref_achievement_id INTEGER`（旧行为 NULL）；`schema_migrations` 共 5 行。

- [ ] **Step 1: 写失败的迁移测试**（设计文档 §6.2、§7）

  `internal/db/migrate_test.go`：
  - `TestMigrateFresh` 的表名列表加入 `"achievements"`、`"achievement_state"`。
  - 四处硬编码的迁移数 `4` 改成 `5`（`TestMigrateIdempotent`、`TestMigrateFromV1`、`TestMigrateFromV2AddsUserAgent`、`TestMigrateFromV3PreservesLedger`），报错文案里的 `want 4` 一并改。
  - 新增：

  ```go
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
          t.Fatalf("升级到 0005: %v", err)
      }
      var n int64
      dbs.Read.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&n)
      if n != 5 {
          t.Errorf("schema_migrations 行数 = %d, want 5", n)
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
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/db/ -count=1`
  Expected: FAIL——`schema_migrations 行数 = 4, want 5`、`achievements` 表未创建。

- [ ] **Step 3: 写迁移文件**

  `migrations/0005_achievements.sql`（DDL 逐字取设计文档 §7；重建照 `0004_pets.sql:29-49` 的先例）：

  ```sql
  -- 0005_achievements.sql：成就系统（设计文档 2026-12-09-achievements-design.md §6.2、§7）。
  -- SQLite 不能改 CHECK：ledger 整表重建，kind 加 'achievement'、新增 ref_achievement_id 列，
  -- 其余列（含 0003 的 user_agent、0004 的 pet_action）与两个索引原样；INSERT ... SELECT 用显式列清单防错位。

  CREATE TABLE achievements (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    family_id INTEGER NOT NULL REFERENCES families(id),
    title TEXT NOT NULL,
    condition_type TEXT NOT NULL CHECK (condition_type IN
      ('item_count','adult_pets','total_earn_points','collection_adult','collection_adopted')),
    condition_value INTEGER NOT NULL CHECK (condition_value > 0),
    ref_reward_item_id INTEGER REFERENCES reward_items(id),  -- 仅 item_count
    ref_species TEXT CHECK (ref_species IS NULL OR ref_species IN ('chicken','duck','cat','dog')), -- 仅 collection_*
    reward_points INTEGER NOT NULL CHECK (reward_points > 0),
    active INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL
  );
  CREATE INDEX idx_achievements_family ON achievements(family_id, active);

  CREATE TABLE achievement_state (
    achievement_id INTEGER NOT NULL REFERENCES achievements(id),
    child_id INTEGER NOT NULL REFERENCES users(id),
    achieved_at INTEGER NOT NULL,
    PRIMARY KEY (achievement_id, child_id)
  );
  CREATE INDEX idx_achievement_state_child ON achievement_state(child_id);

  CREATE TABLE ledger_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    uuid TEXT NOT NULL UNIQUE,
    family_id INTEGER NOT NULL REFERENCES families(id),
    child_id INTEGER NOT NULL REFERENCES users(id),
    delta INTEGER NOT NULL,                    -- ±
    balance_after INTEGER NOT NULL,            -- 当时余额快照
    kind TEXT NOT NULL CHECK (kind IN ('earn','draw','adjust','pet','achievement')),
    ref_reward_item_id INTEGER REFERENCES reward_items(id),
    ref_draw_id INTEGER REFERENCES draws(id),
    ref_achievement_id INTEGER REFERENCES achievements(id), -- 达成成就发奖时指向成就，其余为 NULL
    pet_action TEXT NOT NULL DEFAULT '',       -- 宠物动作 adopt/feed/bath/treat，其余行为空串
    note TEXT,                                 -- 手动调整原因/备注/达成成就「标题」
    user_agent TEXT NOT NULL DEFAULT '',       -- 0003 追加，原样保留
    created_at INTEGER NOT NULL
  );
  INSERT INTO ledger_new (id, uuid, family_id, child_id, delta, balance_after, kind, ref_reward_item_id, ref_draw_id, pet_action, note, user_agent, created_at)
    SELECT id, uuid, family_id, child_id, delta, balance_after, kind, ref_reward_item_id, ref_draw_id, pet_action, note, user_agent, created_at FROM ledger;
  DROP TABLE ledger;
  ALTER TABLE ledger_new RENAME TO ledger;
  CREATE INDEX idx_ledger_child ON ledger(child_id, id);
  CREATE INDEX idx_ledger_family ON ledger(family_id, id);
  ```

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/db/ -count=1`
  Expected: PASS

- [ ] **Step 5: 全量测试与提交**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./... -timeout 300s` → 全部 ok。

  ```bash
  git add migrations/0005_achievements.sql internal/db/migrate_test.go
  git commit -m "feat(achievements): 0005 迁移——成就表与账单 kind 重建" -m "新建 achievements / achievement_state，ledger 整表重建加入 kind=achievement 与 ref_achievement_id。" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 2: 内存态（成就快照、达成标记、水合）

**Files:**
- Modify: `internal/store/store.go`（`FamilyConfig`、`ChildAcct`）
- Modify: `internal/store/load.go`（`LoadAll`、`loadFamily`，新增 `loadAchievements`、`LoadAchievements`）
- Modify: `internal/httpapi/children_handlers.go:222-257`（`hydrateChild`）
- Test: `internal/store/store_test.go`

**Interfaces:**
- Produces: `store.Achievement{ID int64; Title string; ConditionType string; ConditionValue int64; RefRewardItemID int64; RefRewardItemTitle string; RefSpecies string; RewardPoints int64; Active bool}`。
- Produces: `FamilyConfig.Achievements []Achievement`——本家庭**全部**成就（含停用），按 id 升序；`RefRewardItemTitle` 来自 `LEFT JOIN reward_items`（积分项软删后仍有标题）。家长 CRUD 后 `reloadFamily` 自动一并重载。
- Produces: `ChildAcct.Achievements map[int64]int64`——成就ID → 达成时间（Unix 毫秒）；缺省为 nil / 0 = 未达成；**mu 内读写**。
- Produces: `func (c *ChildAcct) AchievementSnapshot() (map[int64]int64, []pets.State)`——加锁拷贝达成标记与宠物列表（结算 / 进度计算的只读输入；返回的 map 恒非 nil）。
- Produces: `func (s *Store) LoadAchievements(dbs *db.DBs, childID int64) error`——从 `achievement_state` 重建单个孩子的标记（自己加锁；`hydrateChild` 调用）。`LoadAll` 在 `loadChildren` 之后调用非导出的 `loadAchievements(dbs)` 做全量加载，查询失败则 `LoadAll` 失败。

- [ ] **Step 1: 写失败的测试**（设计文档 §6.1）

  `internal/store/store_test.go` 末尾追加：

  ```go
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
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/store/ -count=1`
  Expected: 编译失败（`Achievements` / `AchievementSnapshot` / `LoadAchievements` 未定义）。

- [ ] **Step 3: 实现内存态**

  - `store.go`：按 Interfaces 加 `Achievement` 结构体、`FamilyConfig.Achievements`、`ChildAcct.Achievements`、`AchievementSnapshot`。
  - `load.go` 的 `loadFamily` 在奖品之后加载成就：

    ```sql
    SELECT a.id, a.title, a.condition_type, a.condition_value, COALESCE(a.ref_reward_item_id, 0),
           COALESCE(ri.title, ''), COALESCE(a.ref_species, ''), a.reward_points, a.active
      FROM achievements a LEFT JOIN reward_items ri ON ri.id = a.ref_reward_item_id
     WHERE a.family_id = ? ORDER BY a.id
    ```

  - `LoadAll` 在 `loadChildren` 成功后调用 `s.loadAchievements(dbs)`：`SELECT child_id, achievement_id, achieved_at FROM achievement_state`，按孩子分组，对**已存在**的账户加锁赋值（没有行的孩子赋空 map，照 `loadPets` 的"先查全量、再逐账户加锁挂载"）。`LoadAchievements(dbs, childID)` 是它的单孩子版（`WHERE child_id=?`）。更新 `LoadAll` 的注释清单。
  - `children_handlers.go` 的 `hydrateChild`：在 `LoadPets` 之后同样方式调用 `s.deps.Store.LoadAchievements(s.deps.DBs, childID)`，失败只记日志（`slog.Error("水化成就标记失败", "err", err, "child_id", childID)`）、不阻塞恢复启用。

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/store/ ./internal/httpapi/ -count=1`
  Expected: PASS

- [ ] **Step 5: 提交**

  ```bash
  git add internal/store/store.go internal/store/load.go internal/store/store_test.go internal/httpapi/children_handlers.go
  git commit -m "feat(achievements): 内存态——成就快照、达成标记与两条水合路径" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 3: 账本算子 `AchievementOp`

**Files:**
- Modify: `internal/ledger/ops.go`
- Test: `internal/ledger/ops_test.go`

**Interfaces:**
- Produces:

  ```go
  // AchievementOp：达成成就发奖（kind=achievement）。同一事务内先落 achievement_state 标记行
  // （主键冲突 = 已发过奖，整笔失败回滚），再落 ledger 行（note = "达成成就「标题」"的快照），
  // 最后更新 users.balance。
  type AchievementOp struct {
      UUID          string
      FamilyID      int64
      ChildID       int64
      AchievementID int64
      Delta         int64
      BalanceAfter  int64 // 入队时在 child.mu 内算好的快照
      Note          string
      CreatedAt     int64 // Unix 毫秒
  }

  func (o AchievementOp) Apply(tx *sql.Tx) error
  ```

- Consumes: Task 1 的表与列。写入顺序固定：`achievement_state` → `ledger`（`kind='achievement'`、`ref_achievement_id`、`note`、`user_agent=''`）→ `setBalance`（ops.go:144-154）。

- [ ] **Step 1: 写失败的测试**（设计文档 §6.3）

  `internal/ledger/ops_test.go` 追加：

  ```go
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
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/ledger/ -count=1`
  Expected: 编译失败（`AchievementOp` 未定义）。

- [ ] **Step 3: 实现 `AchievementOp.Apply`**——照 `EarnOp.Apply`（ops.go:74-86）的写法，三步顺序见 Interfaces；错误文案前缀分别为 `achievement 插入 achievement_state` / `achievement 插入 ledger`。`user_agent` 列 NOT NULL，直接传空串（ops.go:75 的注释同理）。

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/ledger/ -count=1`
  Expected: PASS

- [ ] **Step 5: 提交**

  ```bash
  git add internal/ledger/ops.go internal/ledger/ops_test.go
  git commit -m "feat(achievements): AchievementOp——标记行、账单行、余额同事务落盘" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 4: 判定纯函数（成年数、图鉴集齐数）

**Files:**
- Create: `internal/pets/collection.go`
- Test: `internal/pets/collection_test.go`

**Interfaces:**
- Produces:

  ```go
  // AdultCount 此刻已成年（派生阶段 4）的宠物数。
  func AdultCount(pets []State, now int64) int
  // CollectedCount species 下出现过的不同「品种|毛色」格数；adultOnly 时只数至少有一只成年的格。
  func CollectedCount(pets []State, species string, adultOnly bool, now int64) int
  // SpeciesTotal 物种的图鉴格数（品种数 × 每品种毛色数）；未知物种 0。
  func SpeciesTotal(species string) int
  ```

- Consumes: `Derive` / `Stage4`（state.go:60-114,27）。同一个 `metric` 之后被结算与管理页进度共用（设计文档 §6.4 末段）。

- [ ] **Step 1: 写失败的测试**

  `internal/pets/collection_test.go`：

  ```go
  package pets

  import (
      "fmt"
      "testing"
  )

  // petAt 造一只锚点在 A、成长值为 growth 的宠物（性格留空 = 默认档案）。
  func petAt(species, breed, variant string, growth int64) State {
      st := NewState("u-"+species+breed+variant+fmt.Sprint(growth), species, breed, variant, "", "x", A)
      st.Growth = growth
      return st
  }

  func TestAdultCount(t *testing.T) {
      list := []State{
          petAt("cat", "orange", "common", 168),
          petAt("dog", "shiba", "common", 167),
          petAt("chicken", "yellow", "common", 0),
      }
      if got := AdultCount(list, A); got != 1 {
          t.Errorf("AdultCount = %d, want 1（成长 ≥168 才算成年）", got)
      }
      if got := AdultCount(nil, A); got != 0 {
          t.Errorf("AdultCount(nil) = %d, want 0", got)
      }
  }

  func TestCollectedCount(t *testing.T) {
      list := []State{
          petAt("cat", "orange", "common", 0),
          petAt("cat", "orange", "common", 168), // 同一格两只只算一种；有成年的那只，所以这一格算"养到成年"
          petAt("cat", "tabby", "rare", 0),
          petAt("chicken", "yellow", "ultra", 168), // 别的物种不计
      }
      if got := CollectedCount(list, "cat", false, A); got != 2 {
          t.Errorf("领养到即算 = %d, want 2", got)
      }
      if got := CollectedCount(list, "cat", true, A); got != 1 {
          t.Errorf("养到成年 = %d, want 1", got)
      }
      if got := CollectedCount(list, "dog", false, A); got != 0 {
          t.Errorf("没有的物种 = %d, want 0", got)
      }
  }

  func TestSpeciesTotal(t *testing.T) {
      for species, want := range map[string]int{"chicken": 3, "duck": 3, "cat": 15, "dog": 15, "dragon": 0} {
          if got := SpeciesTotal(species); got != want {
              t.Errorf("SpeciesTotal(%s) = %d, want %d", species, got, want)
          }
      }
  }
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/pets/ -count=1`
  Expected: 编译失败（三个函数未定义）。

- [ ] **Step 3: 实现 `collection.go`**——`CollectedCount` 用 `map[string]bool` 按 `Breed + "|" + Variant` 去重，先按 `Species` 过滤；`adultOnly` 时该格至少一只 `Derive(st, now).Stage == 4` 才计入。

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/pets/ -count=1`
  Expected: PASS

- [ ] **Step 5: 提交**

  ```bash
  git add internal/pets/collection.go internal/pets/collection_test.go
  git commit -m "feat(achievements): 成年数与图鉴集齐数的纯函数" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 5: 成就 CRUD 与校验

**Files:**
- Create: `internal/httpapi/achievements_handlers.go`
- Modify: `internal/httpapi/server.go`（路由、`server` 结构、`newServer`）
- Test: `internal/httpapi/achievements_handlers_test.go`（新建；Task 6、Task 7 继续往里加）

**Interfaces:**
- Produces:

  ```go
  // achievementService 承载成就的读库、组提交入队与写后读屏障。
  type achievementService struct {
      store   *store.Store
      dbs     *db.DBs
      enqueue func(ledger.Op)
      flush   func() error
  }

  func newAchievementService(deps Deps) *achievementService
  ```

  `server` 增加字段 `achv *achievementService`，`newServer` 里初始化（照 `pet` / `draw`）。
- Produces: 视图类型（JSON 字段逐字，设计文档 §6.6）：

  ```go
  type childProgress struct {
      ChildID    int64  `json:"childId"`
      AchievedAt *int64 `json:"achievedAt"` // nil = 未达成
      Progress   int64  `json:"progress"`   // min(当前值, N)
      Applicable bool   `json:"applicable"` // false = 该孩子记不了这项积分项（界面显示「不适用」）
  }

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

  // summaryOf 条件摘要文案。
  func summaryOf(a store.Achievement) string
  ```

  本任务里 `Children` 恒为空数组（Task 6 换成真实进度）。`summaryOf` 输出逐字：`item_count` → `累计获得「{积分项名}」{N} 次`；`adult_pets` → `养到成年 {N} 只`；`total_earn_points` → `累计得分 {N} 分`；`collection_adult`：N 等于物种格数时 `把{物种名}的全部 {总数} 种都养到成年`，否则 `集齐{物种名}的 {N} 种（养到成年）`；`collection_adopted`：N 等于总数时 `集齐{物种名}的全部 {总数} 种`，否则 `集齐{物种名}的 {N} 种（领养到即算）`。物种名取 `pets.SpeciesByKey(a.RefSpecies).Name`，格数取 `pets.SpeciesTotal`。
- Produces: handler（角色门在注册处）：

  ```go
  // POST /api/achievements：创建，返回成就视图。
  func (s *server) handleAchievementCreate(w http.ResponseWriter, r *http.Request)
  // PATCH /api/achievements/{id}：名称 / N / 奖励 / active；条件类型、目标积分项、目标物种不可改。
  func (s *server) handleAchievementUpdate(w http.ResponseWriter, r *http.Request)
  // DELETE /api/achievements/{id}：软删 active=0。
  func (s *server) handleAchievementDelete(w http.ResponseWriter, r *http.Request)
  // writeAchievementView 从家庭快照按 id 回读并输出视图。
  func (s *server) writeAchievementView(w http.ResponseWriter, r *http.Request, familyID, id int64)
  ```

  路由（server.go，照积分项那组的位置）：`POST /api/achievements`、`PATCH /api/achievements/{id}`、`DELETE /api/achievements/{id}`，均 `RequireRole("parent", …)`。写操作 = 同步 `DBs.WithTx` → `s.reloadFamily` → `writeAchievementView`（照 `items_handlers.go:90-108`）。PATCH 的请求体字段全部用指针（`*string` / `*int64` / `*bool`）区分"没传"；先 `owned(w, r, "achievements", id, sess.FamilyID)`，再校验，再写库。错误文案：`invalid_title` → `成就名称需为 1–30 个字，且不含换行等控制字符`；`invalid_reward_points` → `奖励积分须为 1~100000 的正整数`；`invalid_condition_value` → `数值超出允许范围`；`condition_locked` → `达成条件创建后不能修改，请新建一个成就`；`item_inactive` → `该积分项已停用`；其余用一句能说清原因的中文。

- [ ] **Step 1: 写失败的测试**（设计文档 §4.1、§6.5）

  `internal/httpapi/achievements_handlers_test.go`（import 随后续任务补齐，当前需要 `maps`、`net/http`、`strings`、`testing`）：

  ```go
  package httpapi

  type achChild struct {
      ChildID    int64  `json:"childId"`
      AchievedAt *int64 `json:"achievedAt"`
      Progress   int64  `json:"progress"`
      Applicable bool   `json:"applicable"`
  }

  type achOne struct {
      ID                 int64      `json:"id"`
      Title              string     `json:"title"`
      ConditionType      string     `json:"conditionType"`
      ConditionValue     int64      `json:"conditionValue"`
      RefRewardItemID    *int64     `json:"refRewardItemId"`
      RefRewardItemTitle *string    `json:"refRewardItemTitle"`
      RefSpecies         *string    `json:"refSpecies"`
      RewardPoints       int64      `json:"rewardPoints"`
      Active             bool       `json:"active"`
      Summary            string     `json:"summary"`
      Children           []achChild `json:"children"`
  }

  // mkAchievement 建一个成就；非 200 直接 Fatal。
  func mkAchievement(t *testing.T, h http.Handler, pc *http.Cookie, body map[string]any) achOne {
      t.Helper()
      rr := doJSON(h, "POST", "/api/achievements", body, pc)
      if rr.Code != 200 {
          t.Fatalf("建成就 = %d %s", rr.Code, rr.Body.String())
      }
      var a achOne
      unmarshalTo(t, rr, &a)
      return a
  }

  func TestAchievementCRUD(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "achcrud")
      pc := parentCookie(p.Token)
      it := mkItem(t, h, pc, "刷牙", 5)

      a := mkAchievement(t, h, pc, map[string]any{
          "title": "刷牙小达人", "conditionType": "item_count",
          "conditionValue": 10, "refRewardItemId": it.ID, "rewardPoints": 20,
      })
      if a.ID == 0 || a.Summary != "累计获得「刷牙」10 次" || a.RefRewardItemID == nil ||
          *a.RefRewardItemID != it.ID || a.RefRewardItemTitle == nil || *a.RefRewardItemTitle != "刷牙" {
          t.Errorf("create 响应不符: %+v", a)
      }
      fc := deps.Store.Family(p.FamilyID)
      if fc == nil || len(fc.Achievements) != 1 || fc.Achievements[0].Title != "刷牙小达人" ||
          fc.Achievements[0].RefRewardItemTitle != "刷牙" || !fc.Achievements[0].Active {
          t.Errorf("快照未载入成就: %+v", fc)
      }

      // 改名称 / N / 奖励：条件不动
      rr := doJSON(h, "PATCH", apiPath("achievements", a.ID), map[string]any{
          "title": "护牙卫士", "conditionValue": 5, "rewardPoints": 30,
      }, pc)
      if rr.Code != 200 {
          t.Fatalf("patch = %d %s", rr.Code, rr.Body.String())
      }
      var b achOne
      unmarshalTo(t, rr, &b)
      if b.Title != "护牙卫士" || b.ConditionValue != 5 || b.RewardPoints != 30 ||
          b.ConditionType != "item_count" || b.Summary != "累计获得「刷牙」5 次" {
          t.Errorf("patch 后不符: %+v", b)
      }

      // 停用 → 软删 → 响应与快照仍是 active=false（行保留）
      doJSON(h, "PATCH", apiPath("achievements", a.ID), map[string]any{"active": false}, pc)
      rr = doJSON(h, "DELETE", apiPath("achievements", a.ID), nil, pc)
      if rr.Code != 200 {
          t.Fatalf("delete = %d %s", rr.Code, rr.Body.String())
      }
      unmarshalTo(t, rr, &b)
      if b.Active {
          t.Errorf("软删后应 active=false: %+v", b)
      }
      if fc := deps.Store.Family(p.FamilyID); fc == nil || len(fc.Achievements) != 1 || fc.Achievements[0].Active {
          t.Errorf("软删后快照应仍含该成就且 Active=false: %+v", fc)
      }

      // 其余四种条件的摘要
      for _, c := range []struct {
          body map[string]any
          want string
      }{
          {map[string]any{"title": "猫", "conditionType": "adult_pets", "conditionValue": 3, "rewardPoints": 1}, "养到成年 3 只"},
          {map[string]any{"title": "分", "conditionType": "total_earn_points", "conditionValue": 200, "rewardPoints": 1}, "累计得分 200 分"},
          {map[string]any{"title": "鸡", "conditionType": "collection_adult", "conditionValue": 3, "refSpecies": "chicken", "rewardPoints": 1}, "把小鸡的全部 3 种都养到成年"},
          {map[string]any{"title": "猫格", "conditionType": "collection_adopted", "conditionValue": 15, "refSpecies": "cat", "rewardPoints": 1}, "集齐小猫的全部 15 种"},
          {map[string]any{"title": "猫格5", "conditionType": "collection_adopted", "conditionValue": 5, "refSpecies": "cat", "rewardPoints": 1}, "集齐小猫的 5 种（领养到即算）"},
      } {
          if got := mkAchievement(t, h, pc, c.body).Summary; got != c.want {
              t.Errorf("summary = %q, want %q", got, c.want)
          }
      }

      // 30 个 emoji 的名称可用（Review Focus 2；31 个与控制字符见校验测试）
      ok := mkAchievement(t, h, pc, map[string]any{
          "title": strings.Repeat("🐶", 30), "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 1,
      })
      if ok.Title != strings.Repeat("🐶", 30) {
          t.Errorf("30 个 emoji 的名称应原样保留: %q", ok.Title)
      }
  }

  func TestAchievementValidation(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "achval")
      pc := parentCookie(p.Token)
      it := mkItem(t, h, pc, "刷牙", 5)
      off := mkItem(t, h, pc, "已停项", 5)
      doJSON(h, "PATCH", apiPath("reward-items", off.ID), map[string]any{"active": false}, pc)
      other := regParent(t, svc, "achvalx")
      foreign := mkItem(t, h, parentCookie(other.Token), "别家的项", 5)

      body := func(kv map[string]any) map[string]any {
          m := map[string]any{"title": "名称", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 1}
          maps.Copy(m, kv)
          return m
      }
      for _, c := range []struct {
          name string
          body map[string]any
          code string
      }{
          {"空名称", body(map[string]any{"title": "  "}), "invalid_title"},
          {"31 字", body(map[string]any{"title": strings.Repeat("字", 31)}), "invalid_title"},
          {"含换行", body(map[string]any{"title": "刷\n牙"}), "invalid_title"},
          {"奖励为 0", body(map[string]any{"rewardPoints": 0}), "invalid_reward_points"},
          {"奖励超 10 万", body(map[string]any{"rewardPoints": 100001}), "invalid_reward_points"},
          {"未知类型", body(map[string]any{"conditionType": "bogus"}), "invalid_condition_type"},
          {"N 为 0", body(map[string]any{"conditionValue": 0}), "invalid_condition_value"},
          {"积分项类缺积分项", body(map[string]any{"conditionType": "item_count"}), "invalid_condition"},
          {"积分项类带物种", body(map[string]any{"conditionType": "item_count", "refRewardItemId": it.ID, "refSpecies": "cat"}), "invalid_species"},
          {"成年宠物类带积分项", body(map[string]any{"refRewardItemId": it.ID}), "invalid_condition"},
          {"成年宠物类带物种", body(map[string]any{"refSpecies": "cat"}), "invalid_species"},
          {"收集类缺物种", body(map[string]any{"conditionType": "collection_adult"}), "invalid_species"},
          {"收集类物种非法", body(map[string]any{"conditionType": "collection_adopted", "refSpecies": "dragon"}), "invalid_species"},
          {"集齐数超物种格数", body(map[string]any{"conditionType": "collection_adopted", "refSpecies": "chicken", "conditionValue": 4}), "invalid_condition_value"},
          {"目标积分项已停用", body(map[string]any{"conditionType": "item_count", "refRewardItemId": off.ID}), "item_inactive"},
      } {
          rr := doJSON(h, "POST", "/api/achievements", c.body, pc)
          if rr.Code != 422 || errCode(t, rr) != c.code {
              t.Errorf("%s = %d %s, want 422 %s", c.name, rr.Code, rr.Body.String(), c.code)
          }
      }
      // 跨家庭：目标积分项 / PATCH / DELETE 一律 404
      rr := doJSON(h, "POST", "/api/achievements", body(map[string]any{
          "conditionType": "item_count", "refRewardItemId": foreign.ID,
      }), pc)
      if rr.Code != 404 {
          t.Errorf("跨家庭积分项 = %d, want 404", rr.Code)
      }
      a := mkAchievement(t, h, pc, body(map[string]any{"conditionValue": 2, "rewardPoints": 5}))
      for _, locked := range []map[string]any{
          {"conditionType": "total_earn_points"}, {"refSpecies": "cat"}, {"refRewardItemId": it.ID},
      } {
          rr = doJSON(h, "PATCH", apiPath("achievements", a.ID), locked, pc)
          if rr.Code != 422 || errCode(t, rr) != "condition_locked" {
              t.Errorf("PATCH %v = %d %s, want 422 condition_locked", locked, rr.Code, rr.Body.String())
          }
      }
      if rr = doJSON(h, "PATCH", apiPath("achievements", a.ID), map[string]any{"title": "改"}, parentCookie(other.Token)); rr.Code != 404 {
          t.Errorf("跨家庭 PATCH = %d, want 404", rr.Code)
      }
      if rr = doJSON(h, "DELETE", apiPath("achievements", a.ID), nil, parentCookie(other.Token)); rr.Code != 404 {
          t.Errorf("跨家庭 DELETE = %d, want 404", rr.Code)
      }
      // 422 / 404 不得半写：快照里只有 mkAchievement 建的那一个
      if fc := deps.Store.Family(p.FamilyID); fc == nil || len(fc.Achievements) != 1 {
          t.Errorf("校验失败后快照成就数 = %d, want 1", len(fc.Achievements))
      }
  }
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi/ -run 'TestAchievement' -count=1`
  Expected: FAIL——`建成就 = 404`（路由尚未注册）。

- [ ] **Step 3: 实现 handler**

  新建 `achievements_handlers.go`：`achievementService`、`childProgress` / `achievementView`、`summaryOf`、三个 handler、`writeAchievementView`；`server.go` 注册路由并在 `newServer` 里建 `achv`。创建的请求体字段：`title`、`conditionType`、`conditionValue`、`refRewardItemId`、`refSpecies`、`rewardPoints`。名称校验：`strings.TrimSpace` 后用 `utf8.RuneCountInString` 计 1–30，逐 rune `unicode.IsControl` 出现即拒。目标积分项归属用 `owned(w, r, "reward_items", id, sess.FamilyID)`（404），启用与否查 `active` 列。

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi/ -run 'TestAchievement' -count=1`
  Expected: PASS

- [ ] **Step 5: 全量测试与提交**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./... -timeout 300s` → 全部 ok。

  ```bash
  git add internal/httpapi/achievements_handlers.go internal/httpapi/achievements_handlers_test.go internal/httpapi/server.go
  git commit -m "feat(achievements): 成就增删改查——五种条件的校验与条件摘要" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 6: 管理列表——每孩子进度、不适用、物种清单

**Files:**
- Modify: `internal/httpapi/achievements_handlers.go`、`internal/httpapi/server.go`
- Test: `internal/httpapi/achievements_handlers_test.go`

**Interfaces:**
- Produces:

  ```go
  // metric 孩子在成就条件下的当前值：次数 / 得分查读连接池，宠物类用 pets 推导。
  func (s *achievementService) metric(a store.Achievement, childID int64, pets []pets.State, now int64) (int64, error)
  // appliesTo 报告 item_count 成就的目标积分项是否适用于该孩子；积分项已不在快照（停用）时按适用。
  func (s *achievementService) appliesTo(fam *store.FamilyConfig, a store.Achievement, childID int64) bool
  // viewOf 把快照里的成就转成 API 视图（含每个启用中孩子的进度）。
  func (s *achievementService) viewOf(fam *store.FamilyConfig, a store.Achievement, now int64) (achievementView, error)
  // GET /api/achievements：{achievements, species}
  func (s *server) handleAchievementsList(w http.ResponseWriter, r *http.Request)

  type speciesMeta struct {
      Key   string `json:"key"`
      Name  string `json:"name"`
      Total int    `json:"total"`
  }
  ```

  `metric` 的口径（设计文档 §4.2）：`item_count` → `SELECT COUNT(*) FROM ledger WHERE child_id=? AND kind='earn' AND ref_reward_item_id=?`；`total_earn_points` → `SELECT COALESCE(SUM(delta),0) FROM ledger WHERE child_id=? AND kind='earn'`；`adult_pets` → `pets.AdultCount(pets, now)`；`collection_adult` → `pets.CollectedCount(pets, a.RefSpecies, true, now)`；`collection_adopted` → `pets.CollectedCount(pets, a.RefSpecies, false, now)`。
  进度：启用中的孩子各取一次 `AchievementSnapshot()`；`AchievedAt` 取内存标记（非 0 时给地址）；`Applicable=false` 仅当 item_count 且积分项在快照里且 `!item.AppliesTo(childID)` 且 `Progress == 0`。`species` 来自 `pets.Catalog()`（顺序 chicken / duck / cat / dog，`Total` 取 `pets.SpeciesTotal`）。创建 / 修改 / 软删的响应也带真实进度（`writeAchievementView` 改走 `viewOf`）。

- [ ] **Step 1: 写失败的测试**

  `achievements_handlers_test.go` 追加（import 加 `fmt`）：

  ```go
  type achList struct {
      Achievements []achOne `json:"achievements"`
      Species      []struct {
          Key   string `json:"key"`
          Name  string `json:"name"`
          Total int    `json:"total"`
      } `json:"species"`
  }

  func listAchievements(t *testing.T, h http.Handler, pc *http.Cookie) achList {
      t.Helper()
      rr := doJSON(h, "GET", "/api/achievements", nil, pc)
      if rr.Code != 200 {
          t.Fatalf("列表 = %d %s", rr.Code, rr.Body.String())
      }
      var l achList
      unmarshalTo(t, rr, &l)
      return l
  }

  func TestAchievementListProgress(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "achlist")
      pc := parentCookie(p.Token)
      jia := mkChild(t, h, pc, "achlistjia", "甲")
      yi := mkChild(t, h, pc, "achlistyi", "乙")
      onlyA := mkScopedItem(t, h, pc, "只给甲", 3, jia.ID)
      ach := mkAchievement(t, h, pc, map[string]any{
          "title": "只给甲的成就", "conditionType": "item_count",
          "conditionValue": 5, "refRewardItemId": onlyA.ID, "rewardPoints": 10,
      })
      for i := 0; i < 2; i++ {
          doJSON(h, "POST", "/api/earnings", map[string]any{"childId": jia.ID, "rewardItemId": onlyA.ID}, pc)
      }

      byChild := func(children []achChild, id int64) achChild {
          t.Helper()
          for _, c := range children {
              if c.ChildID == id {
                  return c
              }
          }
          t.Fatalf("进度里没有孩子 %d: %+v", id, children)
          return achChild{}
      }
      l := listAchievements(t, h, pc)
      if len(l.Achievements) != 1 || l.Achievements[0].ID != ach.ID {
          t.Fatalf("列表不符: %+v", l.Achievements)
      }
      got := l.Achievements[0]
      if len(got.Children) != 2 {
          t.Fatalf("应有两个孩子的进度: %+v", got.Children)
      }
      if a := byChild(got.Children, jia.ID); a.Progress != 2 || !a.Applicable || a.AchievedAt != nil {
          t.Errorf("甲的进度 = %+v, want 2 适用 未达成", a)
      }
      if b := byChild(got.Children, yi.ID); b.Progress != 0 || b.Applicable {
          t.Errorf("乙的进度 = %+v, want 0 不适用", b)
      }
      wantSpecies := []struct {
          Key   string
          Name  string
          Total int
      }{{"chicken", "小鸡", 3}, {"duck", "小鸭", 3}, {"cat", "小猫", 15}, {"dog", "小狗", 15}}
      if len(l.Species) != len(wantSpecies) {
          t.Fatalf("species = %+v", l.Species)
      }
      for i, w := range wantSpecies {
          if l.Species[i].Key != w.Key || l.Species[i].Name != w.Name || l.Species[i].Total != w.Total {
              t.Errorf("species[%d] = %+v, want %+v", i, l.Species[i], w)
          }
      }

      // 目标积分项被软删：列表照常带出标题与摘要，不报错（Review Focus 1）
      doJSON(h, "DELETE", apiPath("reward-items", onlyA.ID), nil, pc)
      l = listAchievements(t, h, pc)
      got = l.Achievements[0]
      if got.RefRewardItemTitle == nil || *got.RefRewardItemTitle != "只给甲" ||
          got.Summary != "累计获得「只给甲」5 次" || len(got.Children) != 2 {
          t.Errorf("积分项软删后列表项不符: %+v", got)
      }
  }
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi/ -run 'TestAchievementListProgress' -count=1`
  Expected: FAIL——`列表 = 404`。

- [ ] **Step 3: 实现 `metric` / `appliesTo` / `viewOf` / `handleAchievementsList`**——按 Interfaces；`writeAchievementView` 改用 `s.achv.viewOf`。

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi/ -run 'TestAchievement' -count=1`
  Expected: PASS（含 Task 5 的测试——创建 / 修改 / 软删的响应现在带进度，`Children` 不再恒空）。

- [ ] **Step 5: 全量测试与提交**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./... -timeout 300s` → 全部 ok。

  ```bash
  git add internal/httpapi/achievements_handlers.go internal/httpapi/achievements_handlers_test.go internal/httpapi/server.go
  git commit -m "feat(achievements): 管理列表——每孩子进度、不适用与物种清单" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 7: 结算（一次性发奖、并发与漏载防线）

**Files:**
- Modify: `internal/httpapi/achievements_handlers.go`、`internal/httpapi/server.go`
- Test: `internal/httpapi/achievements_handlers_test.go`

**Interfaces:**
- Produces:

  ```go
  // award 一次新达成的奖励。
  type award struct {
      AchievementID int64  `json:"achievementId"`
      Title         string `json:"title"`
      RewardPoints  int64  `json:"rewardPoints"`
      AchievedAt    int64  `json:"achievedAt"`
  }

  // settle 结算一个孩子：对每个启用中且未达成的成就算当前值，达标即发奖（一次性）。
  // 顺序：Flush → 加锁拷贝 → 解锁算 metric → 有待发项则查 DB 标记对账 → 加锁发奖入队 → 解锁 → Flush。
  // 内存漏载而 DB 已有标记：只补内存、不发奖。返回的切片恒非 nil。
  func (s *achievementService) settle(familyID, childID int64, now int64) ([]award, error)

  // POST /api/achievements/settle（child）：{newlyAchieved:[...]}，无新达成时为空数组。
  func (s *server) handleAchievementSettle(w http.ResponseWriter, r *http.Request)
  ```

  路由：`mux.HandleFunc("POST /api/achievements/settle", RequireRole("child", s.handleAchievementSettle))`。
- Consumes: Task 3 的 `ledger.AchievementOp`、Task 4 的三个纯函数、Task 6 的 `metric`。

- [ ] **Step 1: 写失败的测试**（设计文档 §4.2、§6.4、§8、§9）

  `achievements_handlers_test.go` 追加（import 补 `fmt`、`net/http`、`strings`、`sync`、`sync/atomic`、`time` 与 `good-habit/internal/auth`、`good-habit/internal/config`、`good-habit/internal/ledger`、`good-habit/internal/pets`、`good-habit/internal/store`）：

  ```go
  // addPet 直接往内存里放一只宠物（growth 为锚点成长值；168 = 成年）。
  func addPet(deps Deps, childID int64, species, breed, variant string, growth int64) {
      st := pets.NewState(
          species+"|"+breed+"|"+variant+"|"+fmt.Sprint(growth)+"|"+fmt.Sprint(time.Now().UnixNano()),
          species, breed, variant, "calm", "宠", time.Now().UnixMilli())
      st.Growth = growth
      c := deps.Store.Child(childID)
      c.Lock()
      c.Pets = append(c.Pets, st)
      c.Unlock()
  }

  type settleResp struct {
      NewlyAchieved []award `json:"newlyAchieved"`
  }

  func settle(t *testing.T, h http.Handler, kc *http.Cookie) settleResp {
      t.Helper()
      rr := doJSON(h, "POST", "/api/achievements/settle", nil, kc)
      if rr.Code != 200 {
          t.Fatalf("settle = %d %s", rr.Code, rr.Body.String())
      }
      var resp settleResp
      unmarshalTo(t, rr, &resp)
      return resp
  }

  func TestAchievementSettleAwardsOnce(t *testing.T) {
      deps, svc := newPetDeps(t) // 同步落盘：Enqueue 当场 WithTx
      h := New(deps)
      p := regParent(t, svc, "achset1")
      pc := parentCookie(p.Token)
      it := mkItem(t, h, pc, "刷牙", 5)
      child := mkChild(t, h, pc, "achset1kid", "娃")
      kc := loginAs(t, h, "achset1kid", "password8")
      ach := mkAchievement(t, h, pc, map[string]any{
          "title": "刷牙小达人", "conditionType": "item_count",
          "conditionValue": 3, "refRewardItemId": it.ID, "rewardPoints": 20,
      })
      earn := func() {
          doJSON(h, "POST", "/api/earnings", map[string]any{"childId": child.ID, "rewardItemId": it.ID}, pc)
      }

      earn()
      earn()
      // 孩子账户是懒创建的零值账户（标记 map 为 nil）：结算不得崩
      if resp := settle(t, h, kc); resp.NewlyAchieved == nil || len(resp.NewlyAchieved) != 0 {
          t.Fatalf("未达标结算应为空数组（不是 null）: %+v", resp.NewlyAchieved)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 10 {
          t.Errorf("未达标余额 = %d, want 10", got)
      }

      earn()
      resp := settle(t, h, kc)
      if len(resp.NewlyAchieved) != 1 || resp.NewlyAchieved[0].AchievementID != ach.ID ||
          resp.NewlyAchieved[0].Title != "刷牙小达人" || resp.NewlyAchieved[0].RewardPoints != 20 ||
          resp.NewlyAchieved[0].AchievedAt <= 0 {
          t.Errorf("达标结算 = %+v", resp.NewlyAchieved)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 35 {
          t.Errorf("发奖后余额 = %d, want 35", got)
      }
      var kind, note string
      var delta, refAch int64
      if err := deps.DBs.Read.QueryRow(
          "SELECT kind, delta, note, ref_achievement_id FROM ledger WHERE child_id=? AND kind='achievement'", child.ID).
          Scan(&kind, &delta, &note, &refAch); err != nil {
          t.Fatalf("查账单: %v", err)
      }
      if delta != 20 || note != "达成成就「刷牙小达人」" || refAch != ach.ID {
          t.Errorf("🏆 行不符: %s %d %q ref=%d", kind, delta, note, refAch)
      }
      var stateN int64
      deps.DBs.Read.QueryRow(
          "SELECT COUNT(*) FROM achievement_state WHERE achievement_id=? AND child_id=?", ach.ID, child.ID).Scan(&stateN)
      if stateN != 1 {
          t.Errorf("achievement_state 行数 = %d, want 1", stateN)
      }
      assertLedgerChain(t, deps.DBs, child.ID)

      // 再结算：不重发
      if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
          t.Errorf("重复结算不应再发奖: %+v", resp.NewlyAchieved)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 35 {
          t.Errorf("重复结算后余额 = %d, want 35", got)
      }

      // 目标积分项被软删后：按历史流水照常达成（Review Focus 1）
      mkAchievement(t, h, pc, map[string]any{
          "title": "护牙卫士", "conditionType": "item_count",
          "conditionValue": 3, "refRewardItemId": it.ID, "rewardPoints": 1,
      })
      doJSON(h, "DELETE", apiPath("reward-items", it.ID), nil, pc)
      if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 1 || resp.NewlyAchieved[0].RewardPoints != 1 {
          t.Errorf("积分项软删后应按历史达成: %+v", resp.NewlyAchieved)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 36 {
          t.Errorf("余额 = %d, want 36", got)
      }
  }

  func TestAchievementSettleAllTypes(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "achset2")
      pc := parentCookie(p.Token)
      it := mkItem(t, h, pc, "五分项", 5)
      child := mkChild(t, h, pc, "achset2kid", "娃")
      doJSON(h, "POST", "/api/adjustments", map[string]any{"childId": child.ID, "delta": 1000, "note": "启动"}, pc)
      kc := loginAs(t, h, "achset2kid", "password8")
      earn := func() {
          doJSON(h, "POST", "/api/earnings", map[string]any{"childId": child.ID, "rewardItemId": it.ID}, pc)
      }
      achTotal := mkAchievement(t, h, pc, map[string]any{"title": "得分", "conditionType": "total_earn_points", "conditionValue": 12, "rewardPoints": 1})
      achAdult := mkAchievement(t, h, pc, map[string]any{"title": "成年", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 2})
      achColA := mkAchievement(t, h, pc, map[string]any{"title": "鸡齐", "conditionType": "collection_adult", "conditionValue": 2, "refSpecies": "chicken", "rewardPoints": 3})
      achColO := mkAchievement(t, h, pc, map[string]any{"title": "猫齐", "conditionType": "collection_adopted", "conditionValue": 2, "refSpecies": "cat", "rewardPoints": 4})

      // 得分 10 + 手动调整 50：调整不计入累计得分 → 都不达成
      earn()
      earn()
      doJSON(h, "POST", "/api/adjustments", map[string]any{"childId": child.ID, "delta": 50, "note": "不算"}, pc)
      if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
          t.Fatalf("尚无成就应达成: %+v", resp.NewlyAchieved)
      }

      // 得分到 15（≥12）；一只成年小鸡；一只幼年小猫 → 达成「得分」「成年」，两个收集类各 1/2
      earn()
      addPet(deps, child.ID, "chicken", "yellow", "common", 168)
      addPet(deps, child.ID, "cat", "orange", "common", 0)
      resp := settle(t, h, kc)
      if len(resp.NewlyAchieved) != 2 || resp.NewlyAchieved[0].AchievementID != achTotal.ID ||
          resp.NewlyAchieved[1].AchievementID != achAdult.ID {
          t.Errorf("第二轮结算 = %+v", resp.NewlyAchieved)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 1068 {
          t.Errorf("余额 = %d, want 1068", got)
      }

      // 第二格成年小鸡 + 第二种小猫 → 两个收集类达成
      addPet(deps, child.ID, "chicken", "yellow", "rare", 168)
      addPet(deps, child.ID, "cat", "tabby", "common", 0)
      resp = settle(t, h, kc)
      if len(resp.NewlyAchieved) != 2 || resp.NewlyAchieved[0].AchievementID != achColA.ID ||
          resp.NewlyAchieved[1].AchievementID != achColO.ID {
          t.Errorf("第三轮结算 = %+v", resp.NewlyAchieved)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 1075 {
          t.Errorf("余额 = %d, want 1075", got)
      }
      assertLedgerChain(t, deps.DBs, child.ID)
  }

  func TestAchievementSettleConcurrent(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "achset3")
      pc := parentCookie(p.Token)
      child := mkChild(t, h, pc, "achset3kid", "娃")
      kc := loginAs(t, h, "achset3kid", "password8")
      mkAchievement(t, h, pc, map[string]any{"title": "一", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 7})
      addPet(deps, child.ID, "duck", "yellow", "common", 168)

      var wg sync.WaitGroup
      var hits int32
      for i := 0; i < 20; i++ {
          wg.Add(1)
          go func() {
              defer wg.Done()
              rr := doJSON(h, "POST", "/api/achievements/settle", nil, kc)
              if strings.Contains(rr.Body.String(), `"achievementId"`) {
                  atomic.AddInt32(&hits, 1)
              }
          }()
      }
      wg.Wait()
      if hits != 1 {
          t.Errorf("并发结算发奖次数 = %d, want 1", hits)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 7 {
          t.Errorf("余额 = %d, want 7", got)
      }
      var n int64
      deps.DBs.Read.QueryRow("SELECT COUNT(*) FROM ledger WHERE child_id=? AND kind='achievement'", child.ID).Scan(&n)
      if n != 1 {
          t.Errorf("achievement 账单行 = %d, want 1", n)
      }
  }

  func TestAchievementSettleSelfHeals(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "achset4")
      pc := parentCookie(p.Token)
      child := mkChild(t, h, pc, "achset4kid", "娃")
      kc := loginAs(t, h, "achset4kid", "password8")
      ach := mkAchievement(t, h, pc, map[string]any{"title": "一", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 7})
      addPet(deps, child.ID, "dog", "shiba", "common", 168)
      settle(t, h, kc)

      // 模拟内存标记漏载（DB 仍有标记）：只补内存，不发奖
      c := deps.Store.Child(child.ID)
      c.Lock()
      delete(c.Achievements, ach.ID)
      c.Unlock()
      if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
          t.Errorf("内存漏载时不应重发: %+v", resp.NewlyAchieved)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 7 {
          t.Errorf("余额 = %d, want 7", got)
      }
      if done, _ := c.AchievementSnapshot(); done[ach.ID] == 0 {
          t.Error("漏载的标记应被补回内存")
      }
  }

  func TestAchievementSettleRoleAndInactive(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "achset5")
      pc := parentCookie(p.Token)
      child := mkChild(t, h, pc, "achset5kid", "娃")
      kc := loginAs(t, h, "achset5kid", "password8")
      off := mkAchievement(t, h, pc, map[string]any{"title": "停用", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 9})
      doJSON(h, "PATCH", apiPath("achievements", off.ID), map[string]any{"active": false}, pc)
      addPet(deps, child.ID, "dog", "shiba", "common", 168)

      if rr := doJSON(h, "POST", "/api/achievements/settle", nil, pc); rr.Code != 403 {
          t.Errorf("家长结算 = %d, want 403", rr.Code)
      }
      if rr := doJSON(h, "POST", "/api/achievements/settle", nil); rr.Code != 401 {
          t.Errorf("未登录结算 = %d, want 401", rr.Code)
      }
      if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
          t.Errorf("停用的成就不应判定: %+v", resp.NewlyAchieved)
      }
      if got := deps.Store.Child(child.ID).Bal(); got != 0 {
          t.Errorf("余额 = %d, want 0", got)
      }
  }

  func TestAchievementReactivationKeepsMarker(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "achreact")
      pc := parentCookie(p.Token)
      it := mkItem(t, h, pc, "一次", 5)
      child := mkChild(t, h, pc, "achreactkid", "娃")
      kc := loginAs(t, h, "achreactkid", "password8")
      mkAchievement(t, h, pc, map[string]any{"title": "一", "conditionType": "item_count", "conditionValue": 1, "refRewardItemId": it.ID, "rewardPoints": 20})
      doJSON(h, "POST", "/api/earnings", map[string]any{"childId": child.ID, "rewardItemId": it.ID}, pc)
      settle(t, h, kc)

      // 停用 → 模拟重启（全新 store，只载启用中的孩子）→ 恢复启用
      doJSON(h, "PATCH", apiPath("children", child.ID), map[string]any{"active": false}, pc)
      apply := func(op ledger.Op) { _ = deps.DBs.WithTx(op.Apply) }
      st2 := store.New()
      if err := st2.LoadAll(deps.DBs); err != nil {
          t.Fatalf("LoadAll: %v", err)
      }
      h2 := New(Deps{
          Cfg: config.Config{}, DBs: deps.DBs, Store: st2,
          Auth:    &auth.Service{DBs: deps.DBs, Store: st2, Enqueue: apply, LockWindow: time.Minute},
          Enqueue: apply, Flush: func() error { return nil },
      })
      putSession(t, st2, p.Token, "parent")
      if rr := doJSON(h2, "PATCH", apiPath("children", child.ID), map[string]any{"active": true}, parentCookie(p.Token)); rr.Code != 200 {
          t.Fatalf("恢复启用 = %d %s", rr.Code, rr.Body.String())
      }
      kc2 := loginAs(t, h2, "achreactkid", "password8")
      if resp := settle(t, h2, kc2); len(resp.NewlyAchieved) != 0 {
          t.Errorf("恢复启用后不应重发: %+v", resp.NewlyAchieved)
      }
      if got := st2.Child(child.ID).Bal(); got != 25 {
          t.Errorf("恢复后余额 = %d, want 25", got)
      }
      var n int64
      deps.DBs.Read.QueryRow("SELECT COUNT(*) FROM ledger WHERE child_id=? AND kind='achievement'", child.ID).Scan(&n)
      if n != 1 {
          t.Errorf("achievement 账单行 = %d, want 1", n)
      }
  }
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi/ -run 'TestAchievementSettle|TestAchievementReactivation' -count=1`
  Expected: 编译失败（`award` 未定义）。

- [ ] **Step 3: 实现 `settle` 与 `handleAchievementSettle`**——逐步照设计文档 §6.4 的伪代码：

  1. `if s.flush != nil { if err := s.flush(); err != nil { slog.Warn("结算前 Flush 失败", "err", err) } }`。
  2. `fam := s.store.Family(familyID)`；nil → 返回 `[]award{}`。
  3. `acct := s.store.Child(childID)`；`done, pets := acct.AchievementSnapshot()`。
  4. `pending` = 快照里 `Active && done[a.ID] == 0` 且 `metric(...) >= a.ConditionValue` 的成就（保持快照顺序）。为空 → 返回空切片。
  5. 查 `SELECT achievement_id, achieved_at FROM achievement_state WHERE child_id=?` 得 `dbDone`。
  6. `acct.Lock()`：逐个——内存标记非 0 则跳过；`dbDone` 里有则只回填内存标记；否则发奖（`acct.Achievements` 为 nil 时先建空 map；`acct.Balance += a.RewardPoints`；标记 = `now`；`s.enqueue(ledger.AchievementOp{UUID: ledger.NewUUID(), FamilyID: familyID, ChildID: childID, AchievementID: a.ID, Delta: a.RewardPoints, BalanceAfter: acct.Balance, Note: "达成成就「" + a.Title + "」", CreatedAt: now})`；追加到返回值）。`acct.Unlock()`。
  7. 再 Flush 一次（同样 nil 判断、只记日志），返回。

  handler：`sess, _ := SessionFrom(r)`；`awards, err := s.achv.settle(sess.FamilyID, sess.UserID, time.Now().UnixMilli())`；出错 `writeInternal(w, r, err, "结算成就失败")`；否则 `writeJSON(w, http.StatusOK, map[string]any{"newlyAchieved": awards})`。

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi/ -run 'TestAchievement' -count=1`
  Expected: PASS

- [ ] **Step 5: 全量测试与提交**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./... -timeout 300s` → 全部 ok。

  ```bash
  git add internal/httpapi/achievements_handlers.go internal/httpapi/achievements_handlers_test.go internal/httpapi/server.go
  git commit -m "feat(achievements): 惰性结算——一次性发奖、并发与漏载防线" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 8: 账单按 kind 筛选

**Files:**
- Modify: `internal/httpapi/read_handlers.go:200-277`（`handleLedger`）
- Test: `internal/httpapi/read_handlers_test.go`

**Interfaces:**
- Produces: `GET /api/ledger?kind=<earn|draw|adjust|pet|achievement>`——只返回该 kind 的行；缺省不过滤；非法值 422 `invalid_input`。可与 `childId` / `before` / `limit` 组合。

- [ ] **Step 1: 写失败的测试**

  `read_handlers_test.go` 追加：

  ```go
  func TestLedgerKindFilter(t *testing.T) {
      deps, w, h, s := drawSetup(t, "kindf1") // 孩子 1 笔 earn（100）
      doJSON(h, "POST", "/api/draws", map[string]any{"mode": "single"}, s.Child)
      doJSON(h, "POST", "/api/adjustments", map[string]any{"childId": s.ChildID, "delta": -20, "note": "测试"}, s.Parent)
      now := int64(1730000000000)
      if err := deps.DBs.WithTx(func(tx *sql.Tx) error {
          _, err := tx.Exec(`INSERT INTO ledger (uuid, family_id, child_id, delta, balance_after, kind, ref_achievement_id, note, created_at)
              VALUES ('ach-row', ?, ?, 20, 100, 'achievement', 999, '达成成就「测试」', ?)`, s.FamilyID, s.ChildID, now)
          return err
      }); err != nil {
          t.Fatalf("铺成就行: %v", err)
      }
      if err := w.w.Stop(); err != nil {
          t.Fatalf("Stop: %v", err)
      }

      get := func(url string, cookie *http.Cookie) []ledgerRowT {
          rr := doJSON(h, "GET", url, nil, cookie)
          var page struct {
              Rows []ledgerRowT `json:"rows"`
          }
          unmarshalTo(t, rr, &page)
          return page.Rows
      }
      rows := get("/api/ledger?kind=achievement", s.Child)
      if len(rows) != 1 || rows[0].Kind != "achievement" || rows[0].Delta != 20 ||
          rows[0].Note != "达成成就「测试」" || rows[0].Device != "" {
          t.Errorf("kind=achievement = %+v", rows)
      }
      if rows = get("/api/ledger?kind=draw", s.Child); len(rows) != 1 || rows[0].Kind != "draw" {
          t.Errorf("kind=draw = %+v", rows)
      }
      if rows = get(fmt.Sprintf("/api/ledger?kind=earn&childId=%d", s.ChildID), s.Parent); len(rows) != 1 || rows[0].Kind != "earn" {
          t.Errorf("家长 kind=earn = %+v", rows)
      }
      if rows = get("/api/ledger", s.Child); len(rows) != 4 {
          t.Errorf("不带 kind 应返回全部: %d 行", len(rows))
      }
      rr := doJSON(h, "GET", "/api/ledger?kind=bogus", nil, s.Child)
      if rr.Code != 422 || errCode(t, rr) != "invalid_input" {
          t.Errorf("非法 kind = %d %s, want 422 invalid_input", rr.Code, rr.Body.String())
      }
  }
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi/ -run 'TestLedgerKindFilter' -count=1`
  Expected: FAIL——不带 kind 之外的断言都不成立（`kind` 被忽略，返回 4 行；`bogus` 也返回 200）。

- [ ] **Step 3: 实现**——`handleLedger` 里解析 `kind`（包级 `var ledgerKinds = map[string]bool{"earn": true, "draw": true, "adjust": true, "pet": true, "achievement": true}`），非空且不在表内 → `writeErr(w, http.StatusUnprocessableEntity, "invalid_input", "kind 不合法")`；SQL 的 WHERE 追加 `AND (? = '' OR l.kind = ?)`，参数依次补 `kind, kind`。

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi/ -run 'TestLedger' -count=1`
  Expected: PASS（含既有的分页 / 联查测试）。

- [ ] **Step 5: 全量测试与提交**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./... -timeout 300s` → 全部 ok。

  ```bash
  git add internal/httpapi/read_handlers.go internal/httpapi/read_handlers_test.go
  git commit -m "feat(ledger): 账单按 kind 筛选" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 9: 领养保底——集齐前不出已有的图鉴格

**Files:**
- Create: `internal/pets/draw.go`
- Modify: `internal/pets/catalog.go`（删除 `DrawBreed` / `DrawVariant`，保留 `randIndex` / `DrawPersonality`）
- Modify: `internal/pets/catalog_test.go`（`TestDrawDistribution` 去掉用 `DrawVariant` / `DrawBreed` 的两段，只留性格那段，测试名改为 `TestDrawPersonalitySeesAll`）
- Modify: `internal/httpapi/pet_handlers.go:162-168`（`Adopt`）
- Test: `internal/pets/draw_test.go`、`internal/httpapi/pet_handlers_test.go`

**Interfaces:**
- Produces:

  ```go
  // CellKey 一只宠物所在的图鉴格："品种|毛色"。
  func CellKey(st State) string
  // CellCounts 统计 pets 里属于 sp 这一个物种的各格数量（键同 CellKey）。
  func CellCounts(sp Species, pets []State) map[string]int
  // CellWeights 按目录顺序（品种 × 毛色）返回各格抽取权重：该物种还有没领养过的格子时，
  // 没领养的格权重 = 毛色档位权重（70 / 25 / 5）、已领养的为 0；
  // 全部领养过（或没有任何记录）时一律按档位权重。
  func CellWeights(sp Species, ownedCount map[string]int) []int64
  // DrawCell 按权重抽一格（crypto/rand 拒绝采样，沿用 randIndex）；权重全 0 时 ok=false。
  func DrawCell(sp Species, weights []int64) (Breed, Variant, bool)
  ```

  档位权重是 `draw.go` 里的包级常量表（common 70 / rare 25 / ultra 5），取值来自原 `DrawVariant`（catalog.go:275-291）。
- Consumes: `Adopt` 在已持有的孩子锁内把 `pets.DrawBreed(sp)` + `pets.DrawVariant(br)` 换成：

  ```go
  br, va, ok := pets.DrawCell(sp, pets.CellWeights(sp, pets.CellCounts(sp, c.Pets)))
  if !ok {
      return petView{}, 0, 0, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "抽取图鉴格失败"}
  }
  ```

- [ ] **Step 1: 写失败的测试**

  `internal/pets/draw_test.go`（`petAt` 来自 Task 4 的 `collection_test.go`）：

  ```go
  package pets

  import "testing"

  func mustSpecies(t *testing.T, key string) Species {
      sp, ok := SpeciesByKey(key)
      if !ok {
          t.Fatalf("物种 %s 不存在", key)
      }
      return sp
  }

  func TestCellWeights(t *testing.T) {
      cat := mustSpecies(t, "cat")
      // 没有任何记录：15 格全按档位权重
      w := CellWeights(cat, nil)
      if len(w) != 15 {
          t.Fatalf("小猫权重数 = %d, want 15", len(w))
      }
      for b := 0; b < 5; b++ {
          if w[b*3] != 70 || w[b*3+1] != 25 || w[b*3+2] != 5 {
              t.Errorf("品种 %d 的权重 = %v, want [70 25 5]", b, w[b*3:b*3+3])
          }
      }
      // 领养过 orange|common（两只）与 tabby|ultra：这两格为 0，其余不变
      w = CellWeights(cat, map[string]int{"orange|common": 2, "tabby|ultra": 1})
      if w[0] != 0 || w[5] != 0 || w[1] != 25 || w[3] != 70 {
          t.Errorf("部分集齐的权重 = %v", w)
      }
      // 全部领养过：恢复 70 / 25 / 5（Review Focus 5）
      all := map[string]int{}
      for _, br := range cat.Breeds {
          for _, v := range br.Variants {
              all[br.Key+"|"+v.Key] = 1
          }
      }
      w = CellWeights(cat, all)
      if w[0] != 70 || w[14] != 5 {
          t.Errorf("全部集齐后应恢复档位权重: %v", w)
      }
      if len(CellWeights(mustSpecies(t, "chicken"), nil)) != 3 {
          t.Error("小鸡应有 3 格")
      }
  }

  func TestCellCounts(t *testing.T) {
      cat := mustSpecies(t, "cat")
      list := []State{
          petAt("cat", "orange", "common", 0), petAt("cat", "orange", "common", 0),
          petAt("chicken", "yellow", "ultra", 0),
      }
      got := CellCounts(cat, list)
      if len(got) != 1 || got["orange|common"] != 2 {
          t.Errorf("CellCounts = %v, want {orange|common: 2}", got)
      }
  }

  func TestDrawCellSkipsOwned(t *testing.T) {
      cat := mustSpecies(t, "cat")
      owned := map[string]int{}
      for _, br := range cat.Breeds {
          for _, v := range br.Variants {
              if br.Key+"|"+v.Key != "orange|ultra" {
                  owned[br.Key+"|"+v.Key] = 1
              }
          }
      }
      for i := 0; i < 200; i++ {
          br, v, ok := DrawCell(cat, CellWeights(cat, owned))
          if !ok || br.Key != "orange" || v.Key != "ultra" {
              t.Fatalf("第 %d 抽 = %s|%s ok=%v, want orange|ultra", i, br.Key, v.Key, ok)
          }
      }
  }

  func TestDrawCellAllOwnedKeepsRarity(t *testing.T) {
      // 没有未领养的格子时仍按 70 / 25 / 5（沿用原 TestDrawDistribution 的区间）
      chicken := mustSpecies(t, "chicken")
      counts := map[string]int{}
      for i := 0; i < 10_000; i++ {
          _, v, ok := DrawCell(chicken, CellWeights(chicken, nil))
          if !ok {
              t.Fatal("DrawCell 不应失败")
          }
          counts[v.Key]++
      }
      if counts["ultra"] < 350 || counts["ultra"] > 650 {
          t.Fatalf("ultra = %d, want [350, 650]", counts["ultra"])
      }
      if counts["rare"] < 2000 || counts["rare"] > 3000 {
          t.Fatalf("rare = %d, want [2000, 3000]", counts["rare"])
      }
  }
  ```

  `internal/httpapi/pet_handlers_test.go` 追加：

  ```go
  // TestAdoptNoDuplicateUntilComplete：图鉴没集齐前，领养只出该孩子还没有的「品种·毛色」格；
  // 两个物种都集齐后再领养仍成功。
  func TestAdoptNoDuplicateUntilComplete(t *testing.T) {
      deps, svc := newPetDeps(t)
      h := New(deps)
      p := regParent(t, svc, "adoptdup")
      pc := parentCookie(p.Token)
      child := mkChild(t, h, pc, "adoptdupkid", "娃")
      doJSON(h, "POST", "/api/adjustments", map[string]any{"childId": child.ID, "delta": 700, "note": "启动"}, pc)
      if err := deps.Store.LoadAll(deps.DBs); err != nil {
          t.Fatalf("LoadAll: %v", err)
      }
      kc := loginAs(t, h, "adoptdupkid", "password8")

      adopt := func(species string) petViewT {
          rr := doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": species, "name": "小白"}, kc)
          if rr.Code != 200 {
              t.Fatalf("adopt %s = %d %s", species, rr.Code, rr.Body.String())
          }
          var a petActT
          unmarshalTo(t, rr, &a)
          return a.Pet
      }
      seen := map[string]bool{}
      for i := 0; i < 3; i++ {
          v := adopt("chicken")
          k := "chicken|" + v.Variant
          if seen[k] {
              t.Fatalf("第 %d 只小鸡重复了格子 %s", i+1, k)
          }
          seen[k] = true
      }
      for i := 0; i < 15; i++ {
          v := adopt("cat")
          k := "cat|" + v.Breed + "|" + v.Variant
          if seen[k] {
              t.Fatalf("第 %d 只小猫重复了格子 %s", i+1, k)
          }
          seen[k] = true
      }
      if len(seen) != 18 {
          t.Errorf("集齐的格子数 = %d, want 18", len(seen))
      }
      // 两个物种都集齐后：再领养仍成功（允许重复）
      if v := adopt("chicken"); v.Species != "chicken" {
          t.Errorf("集齐后再领养 = %+v", v)
      }
  }
  ```

- [ ] **Step 2: 跑测试确认失败**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/pets/ ./internal/httpapi/ -run 'TestCell|TestDrawCell|TestAdoptNoDuplicate' -count=1`
  Expected: 编译失败（`CellWeights` 等未定义）。

- [ ] **Step 3: 实现并接线**——新建 `draw.go`；从 `catalog.go` 删除 `DrawBreed` / `DrawVariant`；按 Interfaces 改 `Adopt`（同时把函数注释里的"抽品种/毛色/性格建档"改为"保底抽图鉴格"）；改 `catalog_test.go`。

- [ ] **Step 4: 跑测试确认通过**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/pets/ ./internal/httpapi/ -count=1`
  Expected: PASS（既有的 `TestPetJourney` 等不受影响：首次领养的分布与原来一致）。

- [ ] **Step 5: 全量测试与提交**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./... -timeout 300s` → 全部 ok。

  ```bash
  git add internal/pets/draw.go internal/pets/draw_test.go internal/pets/catalog.go internal/pets/catalog_test.go internal/httpapi/pet_handlers.go internal/httpapi/pet_handlers_test.go
  git commit -m "feat(pets): 领养保底——图鉴没集齐前不出已有的格子" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 10: 应用层旅程（发奖、落盘、重启不重发）

**Files:**
- Test: `internal/app/achievements_journey_test.go`（新建）

**Interfaces:**
- Consumes: Task 5 / Task 7 的 HTTP 端点，`newCfg` / `openProbe` / `postJSON` / `cookieOf` / `loginCookie`（app_test.go / journey_test.go）。

- [ ] **Step 1: 写测试并确认通过**（此时后端已齐全，这一任务只补端到端覆盖）

  `internal/app/achievements_journey_test.go`：

  ```go
  package app

  import (
      "context"
      "encoding/json"
      "testing"
      "time"
  )

  // TestAchievementJourneyRestart：登记得分 → 达成 → 结算发奖 → 优雅停机 → 冻结库核对 →
  // 重启后再次结算不重发（达成标记从 DB 水合）。
  func TestAchievementJourneyRestart(t *testing.T) {
      cfg, dbPath := newCfg(t)
      a, err := New(cfg)
      if err != nil {
          t.Fatalf("New: %v", err)
      }
      h := a.Handler()

      rr := postJSON(h, "/api/auth/register", map[string]any{"username": "achvparent", "password": "password8"})
      if rr.Code != 200 {
          t.Fatalf("注册家长 = %d %s", rr.Code, rr.Body.String())
      }
      pc := cookieOf(rr)
      rr = postJSON(h, "/api/children", map[string]any{"username": "achvkid", "password": "password8", "displayName": "娃"})
      var kid struct {
          ID int64 `json:"id"`
      }
      json.Unmarshal(rr.Body.Bytes(), &kid)
      rr = postJSON(h, "/api/reward-items", map[string]any{"title": "早读", "points": 5})
      var item struct {
          ID int64 `json:"id"`
      }
      json.Unmarshal(rr.Body.Bytes(), &item)
      for i := 0; i < 3; i++ {
          if rr = postJSON(h, "/api/earnings", map[string]any{"childId": kid.ID, "rewardItemId": item.ID}, pc); rr.Code != 200 {
              t.Fatalf("登记得分 = %d %s", rr.Code, rr.Body.String())
          }
      }
      rr = postJSON(h, "/api/achievements", map[string]any{
          "title": "早读小达人", "conditionType": "item_count",
          "conditionValue": 3, "refRewardItemId": item.ID, "rewardPoints": 20,
      }, pc)
      if rr.Code != 200 {
          t.Fatalf("建成就 = %d %s", rr.Code, rr.Body.String())
      }
      cc := loginCookie(t, h, "achvkid", "password8")

      type settleJSON struct {
          NewlyAchieved []struct {
              Title        string `json:"title"`
              RewardPoints int64  `json:"rewardPoints"`
          } `json:"newlyAchieved"`
      }
      rr = postJSON(h, "/api/achievements/settle", nil, cc)
      var first settleJSON
      json.Unmarshal(rr.Body.Bytes(), &first)
      if rr.Code != 200 || len(first.NewlyAchieved) != 1 ||
          first.NewlyAchieved[0].Title != "早读小达人" || first.NewlyAchieved[0].RewardPoints != 20 {
          t.Fatalf("结算 = %d %s", rr.Code, rr.Body.String())
      }

      ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
      defer cancel()
      if err := a.Shutdown(ctx); err != nil {
          t.Fatalf("Shutdown: %v", err)
      }

      // 冻结库核对：3 笔 earn + 1 笔 achievement，余额链自洽，SUM == users.balance == 35
      probe, err := openProbe(dbPath)
      if err != nil {
          t.Fatalf("openProbe: %v", err)
      }
      defer probe.Close()
      rows, err := probe.Read.Query(
          "SELECT delta, balance_after, kind, note FROM ledger WHERE child_id=? ORDER BY id", kid.ID)
      if err != nil {
          t.Fatalf("查链: %v", err)
      }
      prev := int64(0)
      i := 0
      for rows.Next() {
          var d, b int64
          var kind, note string
          if err := rows.Scan(&d, &b, &kind, &note); err != nil {
              rows.Close()
              t.Fatalf("scan 链: %v", err)
          }
          if prev+d != b {
              t.Errorf("第 %d 行 (delta=%d bal=%d) 不自洽（前值 %d）", i+1, d, b, prev)
          }
          prev = b
          i++
      }
      rows.Close()
      if i != 4 {
          t.Errorf("链行数 = %d, want 4", i)
      }
      var kind, note string
      var delta, bal int64
      probe.Read.QueryRow(
          "SELECT kind, delta, balance_after, note FROM ledger WHERE child_id=? AND kind='achievement'", kid.ID).
          Scan(&kind, &delta, &bal, &note)
      if delta != 20 || bal != 35 || note != "达成成就「早读小达人」" {
          t.Errorf("achievement 行 = %s %d %d %q", kind, delta, bal, note)
      }
      var sum, dbBal, stateN int64
      probe.Read.QueryRow("SELECT COALESCE(SUM(delta),0) FROM ledger WHERE child_id=?", kid.ID).Scan(&sum)
      probe.Read.QueryRow("SELECT balance FROM users WHERE id=?", kid.ID).Scan(&dbBal)
      probe.Read.QueryRow("SELECT COUNT(*) FROM achievement_state WHERE child_id=?", kid.ID).Scan(&stateN)
      if sum != 35 || dbBal != 35 || stateN != 1 {
          t.Errorf("SUM/DB/标记行 = %d/%d/%d, want 35/35/1", sum, dbBal, stateN)
      }

      // 重启恢复：再结算不重发，余额不变
      a2, err := New(cfg)
      if err != nil {
          t.Fatalf("二次 New: %v", err)
      }
      defer func() {
          ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
          defer cancel()
          _ = a2.Shutdown(ctx)
      }()
      rr = postJSON(a2.Handler(), "/api/achievements/settle", nil, cc)
      var again settleJSON
      json.Unmarshal(rr.Body.Bytes(), &again)
      if rr.Code != 200 || again.NewlyAchieved == nil || len(again.NewlyAchieved) != 0 {
          t.Errorf("重启后结算不应重发: %d %s", rr.Code, rr.Body.String())
      }
      if got := a2.store.Child(kid.ID).Bal(); got != 35 {
          t.Errorf("重启后余额 = %d, want 35", got)
      }
  }
  ```

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/app/ -run TestAchievementJourneyRestart -count=1`
  Expected: PASS（若失败，说明前面某个任务有缺口——回到对应任务修，不要在这里放宽断言）。

- [ ] **Step 2: 全量测试与提交**

  Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./... -timeout 300s` → 全部 ok。

  ```bash
  git add internal/app/achievements_journey_test.go
  git commit -m "test(achievements): 全链路旅程——发奖、落盘、重启不重发" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 11: 前端——类型、🏆 账单行、「🏆成就」开关、家长账单

**Files:**
- Modify: `web/src/types.ts`、`web/src/api.ts`、`web/src/components/BillRow.vue`、`web/src/views/parent/BillsView.vue`
- Create: `web/src/components/AchievementToggle.vue`

前端没有测试设施（不新增）：每个前端任务的验证都是 `npm --prefix web run build`（vue-tsc + vite build）退出码 0；行为在 Task 15 手工验收。

**Interfaces:**
- Produces（`types.ts`；与后端 JSON 逐字对应）：

  ```ts
  export type LedgerKind = 'earn' | 'draw' | 'adjust' | 'pet' | 'achievement'

  export type AchievementConditionType =
    | 'item_count' | 'adult_pets' | 'total_earn_points'
    | 'collection_adult' | 'collection_adopted'

  export interface AchievementChildProgress {
    childId: number
    achievedAt: number | null
    progress: number
    applicable: boolean
  }

  export interface AchievementView {
    id: number
    title: string
    conditionType: AchievementConditionType
    conditionValue: number
    refRewardItemId: number | null
    refRewardItemTitle: string | null
    refSpecies: PetSpeciesKey | null
    refSpeciesName: string | null
    rewardPoints: number
    active: boolean
    summary: string
    children: AchievementChildProgress[]
  }

  export interface SpeciesMeta {
    key: PetSpeciesKey
    name: string
    total: number
  }

  export interface AchievementsResp {
    achievements: AchievementView[]
    species: SpeciesMeta[]
  }

  export interface NewAchievement {
    achievementId: number
    title: string
    rewardPoints: number
    achievedAt: number
  }

  export interface SettleResp {
    newlyAchieved: NewAchievement[]
  }
  ```

- Produces: `AchievementToggle.vue`——`modelValue: boolean`，`update:modelValue`；按下态与 `ChildScopeChips.vue:38-40` 的选中态同类：

  ```vue
  <script setup lang="ts">
  // 「🏆成就」开关按钮：按下 = 只看成就入账行。daisyUI 的 toggle 已被裁掉，用带 aria-pressed 的胶囊按钮。
  defineProps<{ modelValue: boolean }>()
  const emit = defineEmits<{ (e: 'update:modelValue', value: boolean): void }>()
  const ON =
    'btn-primary border-primary/25 bg-primary/10 text-brand-ink hover:border-primary/25 hover:bg-primary/15 hover:text-brand-ink'
  </script>

  <template>
    <button
      type="button"
      class="btn rounded-full max-lg:btn-lg"
      :class="modelValue ? ON : 'btn-soft'"
      :aria-pressed="modelValue"
      @click="emit('update:modelValue', !modelValue)"
    >
      🏆成就
    </button>
  </template>
  ```

- Produces: `BillsView.vue`（家长）的"会话号"模式——Task 13 的孩子账单照同一写法：

  ```ts
  // 会话号：换筛选时自增；在途的旧请求回来时若会话号已变，结果整体丢弃
  let session = 0
  function reload() {
    session++
    rows.value = []
    nextBefore.value = null
    done.value = false
    loading.value = false
    loadMore()
  }
  ```

  `loadMore` 开头记下 `const s = session`，`await` 之后 `if (s !== session) return`，`finally` 里只在 `s === session` 时把 `loading` 置回 false。

- [ ] **Step 1: 类型和错误文案**

  `types.ts` 按 Interfaces 替换 `LedgerKind`（:28）并追加各类型。`api.ts` 的 `errMsg` 映射表追加：`invalid_title` → `成就名称需为 1–30 个字，且不含换行等控制字符`；`invalid_reward_points` → `奖励积分须为 1~100000 的正整数`；`invalid_condition_type` → `达成条件类型不合法`；`invalid_condition_value` → `数值超出允许范围`；`invalid_condition` → `达成条件的字段不匹配`；`invalid_species` → `物种不合法`；`condition_locked` → `达成条件创建后不能修改，请新建一个成就`。

- [ ] **Step 2: 🏆 行**

  `BillRow.vue`：图标链在 `pet` 之后加 `achievement → '🏆'`（:9-17）；`reason` 在宠物分支之后加 `if (props.row.kind === 'achievement') return props.row.note`（:18-28）；`deltaClass` 加 `achievement: 'text-success'`（:30-35）。

- [ ] **Step 3: 开关组件与家长账单**

  新建 `AchievementToggle.vue`。`views/parent/BillsView.vue`：加 `const onlyAchievements = ref(false)`；`loadMore` 带 `kind=achievement`（开关打开时）并套上会话号模式；`switchChild` 改为调用 `reload()`；模板里下拉与开关同排（`<div class="mb-4 flex flex-wrap items-center gap-2">`，开关用 `v-model="onlyAchievements"` + `@update:model-value="reload"`）；空状态文案 `onlyAchievements ? '还没有达成任何成就' : '还没有账单记录'`。

- [ ] **Step 4: 构建确认**

  Run: `npm --prefix web run build`
  Expected: 退出码 0。

- [ ] **Step 5: 提交**

  ```bash
  git add web/src/types.ts web/src/api.ts web/src/components/BillRow.vue web/src/components/AchievementToggle.vue web/src/views/parent/BillsView.vue
  git commit -m "feat(web): 账单 🏆 行与「🏆成就」开关" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 12: 前端——结算 composable、庆祝队列、礼花、庆祝宿主

> 2026-12-10 验收后修订（二）：庆祝通知由 toast 改为带「收下」按钮的弹窗（成就名 / 得分 / 达成条件说明），见设计文档 §4.5——本任务里的「庆祝卡」文案、`CELEBRATE_MS` 自动换条与宿主模板已被取代；结算响应 `newlyAchieved` 多了 `summary`（Task 7 的 `award`）。队列与宿主的挂载位置不变。
> 2026-12-10 验收后修订（三）：礼花不再检查系统「减少动态效果」，一律播放（用户决定；`burstConfetti` 里的 matchMedia 早退与验收清单第 8 条「reduce 下不喷」已被取代，见设计文档 D11 / §4.5 / 决策 X）。

**Files:**
- Create: `web/src/composables/useSettleAchievements.ts`、`web/src/composables/useAchievementCelebration.ts`、`web/src/fx/confetti.ts`、`web/src/components/AchievementCelebrationHost.vue`
- Modify: `web/src/App.vue`

**Interfaces:**
- Produces:

  ```ts
  // useSettleAchievements.ts
  // 调一次结算；同一时刻的并发调用共用一个在途请求。新达成送进庆祝队列。失败返回 null（调用方照常加载页面）。
  export function settleAchievements(): Promise<SettleResp | null>

  // useAchievementCelebration.ts
  /** 一条庆祝卡的停留时长（毫秒）。 */
  export const CELEBRATE_MS = 3000
  /** 两条之间留给淡出动画的间隔（毫秒；toast-fade 离场 0.25s）。 */
  export const CELEBRATION_GAP_MS = 260
  export function useAchievementCelebration(): {
    current: Ref<NewAchievement | null>
    enqueue: (items: NewAchievement[]) => void
    /** 当前这条播完：清空卡片，间隔后取下一条。 */
    advance: () => void
  }

  // fx/confetti.ts
  /** 礼花起点的竖直位置（视口高度的比例）：屏幕水平正中、中点再往上一半。 */
  export const CONFETTI_ORIGIN_Y_RATIO = 0.25
  /** 从 (originX, originY)（视口像素）喷一把彩色碎片，约 2 秒后自行清理；系统开了"减少动态效果"时不喷。 */
  export function burstConfetti(originX: number, originY: number): void
  ```

  `useAchievementCelebration` 的队列是**模块级**单例（`current` ref + 模块内数组），不挂 `router.afterEach`——普通 toast 切页即清（useToast.ts:30），庆祝不能走它。`settleAchievements` 写法照 `session.ts:16-30` 的在途去重，成功后 `enqueue(res.newlyAchieved)`（数组非空时）。

- 礼花（设计文档 D11）：全屏固定画布（`position: fixed; inset: 0; pointer-events: none; z-index: 60`，按 devicePixelRatio 缩放，resize 时重设尺寸），模块内懒创建、无粒子时停掉 rAF。每次喷发约 70 片矩形碎片（6–11px，宽高比约 0.6），颜色取 `--color-primary` / `--color-accent` / `--color-secondary` / `--color-success` / `--color-warning` / `--color-error` 的**当前计算值**（深浅主题各自正确）。起点在原点、初始缩放 0.25；初速度方向在竖直向上 ±60° 的扇形内、大小 420–780 px/s；前 0.35 秒缩放到 1（"由小变大、喷到屏幕上"），随后受重力（900 px/s²）自由落下，带自转（±720°/s）与轻微横向摆动；寿命 1.6–2.0 秒，最后 25% 淡出，出屏即移除。`window.matchMedia('(prefers-reduced-motion: reduce)').matches` 时直接返回。

- Produces: `AchievementCelebrationHost.vue`——挂在 `App.vue` 的 `<ToastHost />` 之后：

  ```vue
  <script setup lang="ts">
  // 庆祝宿主：常驻 App.vue。每轮到一条新成就就喷一次礼花，停留 CELEBRATE_MS 后播下一条。
  // 队列是模块级单例，路由切换不清——孩子播到一半切页面，剩下的继续播完。
  import { onUnmounted, watch } from 'vue'
  import { CELEBRATE_MS, useAchievementCelebration } from '../composables/useAchievementCelebration'
  import { burstConfetti, CONFETTI_ORIGIN_Y_RATIO } from '../fx/confetti'

  const { current, advance } = useAchievementCelebration()
  let timer = 0
  watch(current, (item) => {
    window.clearTimeout(timer)
    if (!item) return
    burstConfetti(window.innerWidth / 2, window.innerHeight * CONFETTI_ORIGIN_Y_RATIO)
    timer = window.setTimeout(advance, CELEBRATE_MS)
  })
  onUnmounted(() => window.clearTimeout(timer))
  </script>

  <template>
    <!-- 比普通 toast 再抬高一层：两者同时出现时上下排开，互不遮挡 -->
    <Transition name="toast-fade">
      <div
        v-if="current"
        class="toast toast-center toast-bottom pointer-events-none z-50 mb-40 lg:mb-20"
        role="status"
        aria-live="polite"
      >
        <div class="alert alert-success border-none py-2 shadow-overlay">
          <span class="text-sm font-medium">🎉 达成成就「{{ current.title }}」+{{ current.rewardPoints }} 积分！</span>
        </div>
      </div>
    </Transition>
  </template>
  ```

- [ ] **Step 1: 实现四个文件并挂载宿主**——按 Interfaces 与礼花规格；`App.vue` import 后放在 `<ToastHost />` 之后。
- [ ] **Step 2: 构建确认**

  Run: `npm --prefix web run build`
  Expected: 退出码 0。

- [ ] **Step 3: 提交**

  ```bash
  git add web/src/composables/useSettleAchievements.ts web/src/composables/useAchievementCelebration.ts web/src/fx/confetti.ts web/src/components/AchievementCelebrationHost.vue web/src/App.vue
  git commit -m "feat(web): 成就庆祝——礼花、应用级队列与庆祝宿主" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 13: 前端——触发点（首页、孩子账单、宠物页）

**Files:**
- Modify: `web/src/views/kid/HomeView.vue`、`web/src/views/kid/BillsView.vue`、`web/src/views/kid/PetView.vue`

**Interfaces:**
- Consumes: Task 11 的 `AchievementToggle`、Task 12 的 `settleAchievements`。
- 规则（设计文档 §4.2）：首页与账单页**先 `await` 结算、再加载**；挂载时与回到前台时各触发一次（并发由 composable 去重）；结算失败不阻塞页面。宠物页在领养揭晓关闭后、照料成功后各结算一次，有新达成才刷新余额。

- [ ] **Step 1: 首页**——`HomeView.vue` 把 `onMounted(load)` 换成下面这段（`vue` 的 import 补上 `onUnmounted`）：

  ```ts
  // 先结算、后加载：奖励到账后余额才是新的；结算失败不阻塞页面
  function enter() {
    settleAchievements().then(load)
  }
  function onVisible() {
    if (document.visibilityState === 'visible') enter()
  }
  onMounted(() => {
    enter()
    document.addEventListener('visibilitychange', onVisible)
  })
  onUnmounted(() => document.removeEventListener('visibilitychange', onVisible))
  ```

- [ ] **Step 2: 孩子账单**——`views/kid/BillsView.vue` 的 `<script setup>` 整体为：

  ```ts
  import { onMounted, onUnmounted, ref } from 'vue'
  import { api } from '../../api'
  import { settleAchievements } from '../../composables/useSettleAchievements'
  import AchievementToggle from '../../components/AchievementToggle.vue'
  import BillRow from '../../components/BillRow.vue'
  import EmptyState from '../../components/ui/EmptyState.vue'
  import ListStatus from '../../components/ui/ListStatus.vue'
  import PageHeader from '../../components/ui/PageHeader.vue'
  import type { LedgerPage, LedgerRow } from '../../types'

  const rows = ref<LedgerRow[]>([])
  const nextBefore = ref<number | null>(null)
  const loading = ref(false)
  const done = ref(false)
  const onlyAchievements = ref(false)
  // 会话号：换筛选时自增；在途的旧请求回来时若会话号已变，结果整体丢弃（Review Focus 4）
  let session = 0

  async function loadMore() {
    if (loading.value || done.value) return
    const s = session
    loading.value = true
    try {
      const params = new URLSearchParams()
      if (onlyAchievements.value) params.set('kind', 'achievement')
      if (nextBefore.value !== null) params.set('before', String(nextBefore.value))
      const qs = params.toString()
      const page = await api<LedgerPage>('GET', qs ? `/api/ledger?${qs}` : '/api/ledger')
      if (s !== session) return
      rows.value.push(...page.rows)
      nextBefore.value = page.nextBefore
      if (page.nextBefore === null) done.value = true
    } finally {
      if (s === session) loading.value = false
    }
  }

  // 换筛选：清空已加载行与游标后重载
  function reload() {
    session++
    rows.value = []
    nextBefore.value = null
    done.value = false
    loading.value = false
    loadMore()
  }

  function onScroll() {
    const bottom = document.documentElement.scrollHeight - window.innerHeight - 200
    if (window.scrollY >= bottom) loadMore()
  }

  // 回到前台：有新达成（多了 🏆 行）才整页重载，否则不打断已翻到的位置
  function onVisible() {
    if (document.visibilityState !== 'visible') return
    settleAchievements().then((r) => {
      if (r && r.newlyAchieved.length > 0) reload()
    })
  }

  onMounted(() => {
    settleAchievements().then(loadMore)
    window.addEventListener('scroll', onScroll, { passive: true })
    document.addEventListener('visibilitychange', onVisible)
  })
  onUnmounted(() => {
    window.removeEventListener('scroll', onScroll)
    document.removeEventListener('visibilitychange', onVisible)
  })
  ```

  模板：`<PageHeader title="我的账单" />` 之后加 `<div class="mb-4"><AchievementToggle v-model="onlyAchievements" @update:model-value="reload" /></div>`；空状态文案改为 `onlyAchievements ? '还没有达成任何成就' : '还没有记录，快去完成第一个积分项吧！'`；其余不变。

- [ ] **Step 3: 宠物页**——`PetView.vue`：

  ```ts
  // 照料 / 领养后结算一次成就；有新达成（余额变了）就刷新
  function settleAfterAction() {
    settleAchievements().then((r) => {
      if (r && r.newlyAchieved.length > 0) load().catch(() => undefined)
    })
  }
  ```

  在 `finishAdopt()` 的 `reveal.value = null` 之后、`act()` 成功分支的末尾（成长里程碑 toast 之后）各调用一次。领养面板四张卡的 `</div>`（网格结束）之后加一行说明：`<p class="text-center text-xs text-base-content/55">图鉴没集齐时，每次都会开出还没有的品种和毛色</p>`。

- [ ] **Step 4: 构建确认**

  Run: `npm --prefix web run build`
  Expected: 退出码 0。

- [ ] **Step 5: 提交**

  ```bash
  git add web/src/views/kid/HomeView.vue web/src/views/kid/BillsView.vue web/src/views/kid/PetView.vue
  git commit -m "feat(web): 孩子端结算触发——首页、账单、宠物页" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 14: 前端——家长「成就」配置页

**Files:**
- Create: `web/src/views/parent/AchievementsView.vue`、`web/src/components/AchievementEditDialog.vue`
- Modify: `web/src/router.ts`、`web/src/layouts/ParentLayout.vue`、`web/src/components/ui/BaseIcon.vue`

**Interfaces:**
- Consumes: `GET /api/achievements`（`AchievementsResp`）、`POST/PATCH/DELETE /api/achievements`、`GET /api/reward-items`、`GET /api/children`。
- Produces: 路由 `/parent/achievements`（`router.ts`，放在 `items` 之后，懒加载）；导航「设置」组在「积分项」之后加 `{ to: '/parent/achievements', label: '成就', icon: 'trophy' }`；`BaseIcon.vue` 的 `paths` 加 `trophy`（Lucide `trophy`，ISC，与文件头部的来源说明一致）：

  ```ts
  // 成就：奖杯
  trophy: [
    'M6 9H4.5a2.5 2.5 0 0 1 0-5H6',
    'M18 9h1.5a2.5 2.5 0 0 0 0-5H18',
    'M4 22h16',
    'M10 14.66V17c0 .55-.47.98-.97 1.21C7.85 18.75 7 20.24 7 22',
    'M14 14.66V17c0 .55.47.98.97 1.21C16.15 18.75 17 20.24 17 22',
    'M18 2H6v7a6 6 0 0 0 12 0V2Z',
  ],
  ```

- `AchievementsView.vue`（页面形态照 `ItemsView.vue` / `PrizesView.vue`）：

  ```ts
  const CONDITIONS: { key: AchievementConditionType; label: string; unit: string }[] = [
    { key: 'item_count', label: '获得积分项', unit: '次' },
    { key: 'adult_pets', label: '成年宠物', unit: '只' },
    { key: 'total_earn_points', label: '累计得分', unit: '分' },
    { key: 'collection_adult', label: '集齐图鉴（养到成年）', unit: '种' },
    { key: 'collection_adopted', label: '集齐图鉴（领养到即算）', unit: '种' },
  ]
  ```

  状态：`achievements`、`species`、`children`（只留 `active`）、`error`、`editing: Ref<AchievementView | null>`；添加表单 `newTitle`、`newType`（`AchievementConditionType | ''`）、`newValue`、`newItemId`、`newSpecies`、`newReward`（数字输入一律 `number | '' | null`，`v-model.number` 清空时给的是 `''`）。派生：`isCollection`、`maxValue`（收集类取所选物种的 `total`，其余 1,000,000）、`unit`、`canAdd`（名称非空；N 为 1..maxValue 的整数；`item_count` 选中一个启用中的积分项；收集类选中物种；奖励为 1..100000 的整数）。`load()` 用 `Promise.all` 拉 `/api/achievements` 与 `/api/children`。`create()` 的请求体：`{ title, conditionType, conditionValue, refRewardItemId?, refSpecies?, rewardPoints }`，成功后清表单并 `load()`，失败 `error = errMsg(e)`。`toggle(a)` PATCH `{ active: !a.active }`。进度胶囊：

  ```ts
  // 已达成 ✅昵称 日期；范围外且无历史 不适用；其余 昵称 进度；已达标未结算加 ·待结算
  function chipText(a: AchievementView, c: AchievementChildProgress): string {
    const name = children.value.find((x) => x.id === c.childId)?.displayName ?? ''
    if (c.achievedAt !== null) {
      const d = new Date(c.achievedAt)
      return `✅${name} ${d.getMonth() + 1}/${d.getDate()}`
    }
    if (!c.applicable && c.progress === 0) return `${name} 不适用`
    const progress = a.conditionType.startsWith('collection_')
      ? `已集齐 ${c.progress}/${a.conditionValue} 种`
      : `${c.progress}/${a.conditionValue}`
    return c.progress >= a.conditionValue ? `${name} ${progress} ·待结算` : `${name} ${progress}`
  }
  ```

  模板要点：`<PageHeader title="成就" />`；错误 `alert alert-error`；添加卡（`surface p-5`，标题 `添加成就`）里依次是 名称（placeholder `成就名称，如：刷牙小达人`）、条件类型 `<select class="select">`、数值（label `数值（{unit}）`，收集类旁边一枚小按钮 `全部` 把 N 填成上限，并提示 `最多 {maxValue}`）、随类型出现的积分项或物种 `<select class="select">`、奖励积分（placeholder `奖励积分`）、`添加` 按钮（`:disabled="!canAdd"`）；卡片下一行灰字 `达成条件创建后不能修改；要换条件请新建一个成就`。列表每项一个 `RowCard`（停用的加 `opacity-60`）：`<span class="font-medium">标题</span>` + `<em class="badge badge-soft not-italic">+N 分</em>`、灰字 `summary`、每个孩子一枚 `status-chip`（`chipText`）；`#actions` 里是 `编辑` 与 `停用` / `启用` 两个 ghost 按钮（类照 `ItemsView.vue:188-200`；不单独放"删除"——与停用是同一状态，照积分项页）。空状态 `还没有成就`。

- `AchievementEditDialog.vue`（照 `ItemScopeDialog.vue` 的"自己 PATCH、错误就地展示"）：props `{ achievement: AchievementView }`，emits `close` / `saved`；`BaseDialog` 标题 `编辑成就`；字段 名称 / 数值 N（收集类 `max` 为物种总数）/ 奖励积分；条件以灰字只读展示 `achievement.summary`，下加一行 `达成条件创建后不能修改`；`保存` 发 `PATCH { title, conditionValue, rewardPoints }`，成功 `emit('saved')`，失败不关弹窗。按钮 `取消` / `保存`。

- [ ] **Step 1: 图标、路由、导航**——按 Interfaces 改 `BaseIcon.vue`、`router.ts`、`ParentLayout.vue`。
- [ ] **Step 2: 编辑弹窗与页面**——新建两个组件，页面用 `v-if="editing"` 挂载弹窗（关闭即卸载），`@saved` 里 `editing = null; load()`。
- [ ] **Step 3: 构建确认**

  Run: `npm --prefix web run build`
  Expected: 退出码 0。

- [ ] **Step 4: 提交**

  ```bash
  git add web/src/views/parent/AchievementsView.vue web/src/components/AchievementEditDialog.vue web/src/router.ts web/src/layouts/ParentLayout.vue web/src/components/ui/BaseIcon.vue
  git commit -m "feat(web): 家长「成就」配置页" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

### Task 15: 文档与整体验收

**Files:**
- Modify: `README.md`（功能一览、文档索引）

- [ ] **Step 1: README**

  「功能一览」孩子端那条之后加一行：`- **成就**：家长配置达成条件（积分项次数 / 成年宠物 / 累计得分 / 集齐图鉴）与奖励，孩子打开页面时自动结算领奖，账单可按「🏆成就」筛选；图鉴没集齐前领养不出重复的品种·毛色`。「文档索引」追加：

  ```markdown
  - [成就系统设计](docs/superpowers/specs/2026-12-09-achievements-design.md)——家长配置成就、惰性结算、账单 🏆 筛选、领养保底
  - [成就系统计划](docs/superpowers/plans/2026-12-09-achievements.md)——15 个任务的执行记录
  ```

- [ ] **Step 2: 全量验证**

  Run（全部通过再往下）：
  - `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./... -timeout 300s`
  - `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe vet ./...`
  - `npm --prefix web run build`
  - 对本计划改动过的每个 `.go` 文件做 CRLF 去除后的 gofmt 对比（见「本机环境」），输出应为空。

- [ ] **Step 3: 起验证服务并手工验收**

  开工检查：`netstat -ano | grep ':18080'` 无监听。然后：

  ```bash
  mkdir -p /tmp/gh-verify
  C:/Users/Ryan/sdk/go1.27.4/bin/go.exe build -o /tmp/gh-verify/good-habit-verify.exe ./cmd/good-habit
  /tmp/gh-verify/good-habit-verify.exe -addr 127.0.0.1:18080 -db /tmp/gh-verify/verify.db
  ```

  （服务作为后台任务运行；`curl -s http://127.0.0.1:18080/healthz` 返回 `ok`。）用 chrome-devtools MCP 或请用户在浏览器里逐条核对：

  1. **家长端**：注册家长、建一个孩子、加两个积分项；进「设置 → 成就」，五种条件各建一个（含"集齐小鸡全部"与"集齐小猫 5 种"）。空名称时「添加」禁用；31 字名称出现错误文案；列表卡片有摘要、`+N 分`、孩子进度胶囊。
  2. **待结算**：登记得分让"累计得分"达标但孩子还没打开页面 → 家长列表该孩子显示 `… ·待结算`。
  3. **孩子端首页**：登录后余额已含奖励；庆祝卡逐条出现（多条时一条播完再播下一条），每条伴随礼花（碎片在屏幕中央偏上由小变大、再落下）。
  4. **孩子端账单**：🏆 行（图标 🏆、绿色金额、`达成成就「…」`）；打开「🏆成就」只剩这些行，关闭恢复；**在列表加载中快速切换开关**，列表只含当前筛选的行；刷新页面不再出现庆祝。
  5. **切页续播**：另建两条一次性触发的成就，孩子打开首页后在第一条播放时切到「宠物」页——剩下的庆祝继续播完。
  6. **宠物页**：连续领养 3 只小鸡毛色各不相同；领养卡下有说明文案；领养揭晓关闭后若触发成就会庆祝。
  7. **手机视口 390×844**：开关与下拉同排不溢出；庆祝卡在底部标签栏之上。
  8. **减少动态效果**：模拟 `prefers-reduced-motion: reduce` 后达成成就只出卡片、不喷礼花。

  chrome-devtools 的已知坑：`emulate` 每次替换全部模拟设置（要组合就一次传齐，结束清空）；登录用页内 `fetch('/api/auth/login')`（没有 setCookie 工具）；只新开一个标签页、用完关掉；`/api/auth/*` 每 IP 每分钟 10 次。

- [ ] **Step 4: 收尾与提交**

  停掉验证服务，`rm -rf /tmp/gh-verify`，清空模拟设置并关闭标签页。

  ```bash
  git add README.md
  git commit -m "docs(achievements): README 补成就功能与文档索引" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
  ```

  最后 `git status --short` 只应剩用户自己的 `.agents/`、`skills-lock.json`。
