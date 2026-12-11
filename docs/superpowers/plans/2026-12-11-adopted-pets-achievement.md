# 领养宠物成就（领养 N 只）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

> **修订（2026-12-11，执行后）**：用户指出 0005 已经应用，已应用的迁移不能回改。本计划里「并入 0005、不新建迁移」的约束（Global Constraints、Review Focus 最后一条、Task 1 Step 3）随之作废——0005 已恢复成已应用的文本，新类型改由 `migrations/0006_adopted_pets.sql` 带来，见 `2026-12-11-adopted-pets-migration.md`。

**Goal:** 在成就系统上新增基础条件类型「领养宠物」（`adopted_pets`）：孩子名下宠物满 N 只即达成，按只数计、不看阶段、不分物种 / 品种 / 毛色、同一格重复也计。

**Architecture:** 后端加一个与 `adult_pets` 并列的基础条件类型：标识符 `adopted_pets`，不带积分项 / 物种引用，当前值 = 结算与进度共用的宠物快照长度 `len(list)`；类型直接并入**尚未上线**的 `migrations/0005_achievements.sql` 的 CHECK（不需要新迁移）。前端只在条件下拉加一项——N 上限、编辑弹窗、进度 chip 都落在既有的「其余类型」分支上，逻辑不动。

**Tech Stack:** Go 1.27（stdlib net/http）、SQLite（modernc）、Vue 3.5 + TS + Vite + Tailwind/daisyUI。

**Spec:** `docs/superpowers/specs/2026-12-09-achievements-design.md`（D14、§2 目标 2、§4.1、§4.2、§6.4、§6.6、§7、§9、决策 AC、「上手验收后修订（2026-12-11）」）

## Global Constraints

- 条件类型标识符逐字：`adopted_pets`；其余七个已有标识符不改。
- 该类型不带 `refRewardItemId`、`refSpecies`（带了 → 422，沿用既有互斥校验，不写新分支）；`conditionValue` 1..1,000,000（走既有 `maxN` 默认值）。
- 语义：当前值 = 该孩子名下宠物只数，在 `metric` 里取 `int64(len(list))`——不看阶段、不去重、不分物种，同一「品种|毛色」格有两只算两只。不新增 `pets` 包函数。
- 摘要逐字：`领养 {N} 只`。管理页 chip 沿用次数类写法 `{progress}/{N}`，不加前缀。
- 界面文案逐字：下拉项「领养宠物」，单位「只」（数值标签随之成为「数值（只）」）。
- 类型直接并入未上线的 `migrations/0005_achievements.sql` 的 `condition_type` CHECK：不新建迁移文件，迁移数仍为 5。
- 不新增前端依赖；不碰庆祝弹窗、礼花；`AchievementEditDialog.vue` 无需改动（新类型落在它的 1,000,000 分支）。
- 工作树里有用户自己的未提交改动（`web/src/views/kid/PetView.vue`、`web/src/views/parent/BillsView.vue`、`web/vite.config.ts`，以及未跟踪的 `.agents/`、`skills-lock.json`）：不要改动或还原它们，提交时只 `git add` 本任务列出的文件。
- Go 工具链必须用 `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe`（PATH 上的 go 是 1.20，太旧）。

## Review Focus

- 没有宠物的孩子（懒创建的零值账户，`Pets` 为 nil）：进度 0/N、结算返回空数组、不崩 → Task 1 Step 1c 第一轮。
- 同一格养两只：算 2 只（对照：按格去重的 `collection_adopted` 只算 1 种）→ Task 1 Step 1c 第三轮。
- 幼崽即算：全是幼崽也能达成 `adopted_pets`，同轮 `adult_pets` 不达成 → Task 1 Step 1c 第三轮。
- 新类型带物种 → 422 `invalid_species`；N = 1,000,001 → 422 `invalid_condition_value` → Task 1 Step 1b。
- 庆祝弹窗的条件说明来自服务端 `summaryOf`，新类型不能是空串 → Task 1 Step 1a 与 Step 1c 的 `Summary` 断言。
- 已按旧版 0005（七种类型）建好的本地库改不了 CHECK：在这种库里新建「领养宠物」会被 SQLite 拒绝（接口 500「新建成就失败」）。不是代码缺陷，不提供旧库升级路径——验收必须用全新库（Task 3）。

---

### Task 1: 后端——0005 CHECK 并入 `adopted_pets`、判定、校验与摘要

**Files:**
- Modify: `migrations/0005_achievements.sql:9-11`
- Modify: `internal/httpapi/achievements_handlers.go`
- Test: `internal/httpapi/achievements_handlers_test.go`

**Interfaces:**
- Consumes: 既有 `metric(a store.Achievement, childID int64, list []pets.State, now int64)` 的 `list`（`AchievementSnapshot()` 拷出的宠物列表）。
- Produces: 条件类型 `adopted_pets` 被 `POST /api/achievements` 接受（`PATCH` 同样认可其 N 1..1,000,000）；`GET /api/achievements` 里该类型成就的 `summary` = `领养 {N} 只`、`children[].progress` = 名下宠物只数（截断到 N）；`POST /api/achievements/settle` 对其自动判定发奖。

- [ ] **Step 1: 写失败的后端行为测试**

a. `TestAchievementCRUD` 的摘要表（「多种2」那行之后）追加：

```go
		{map[string]any{"title": "领", "conditionType": "adopted_pets", "conditionValue": 3, "rewardPoints": 1}, "领养 3 只"},
```

b. `TestAchievementValidation` 的用例表（「跨物种数超物种数」那行之后）追加：

```go
		{"领养宠物类带物种", body(map[string]any{"conditionType": "adopted_pets", "refSpecies": "chicken"}), "invalid_species"},
		{"领养数超上限", body(map[string]any{"conditionType": "adopted_pets", "conditionValue": 1000001}), "invalid_condition_value"},
```

c. 在 `TestAchievementSettleSpeciesCollection` 之后新增结算测试：

```go
func TestAchievementSettleAdoptedPets(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achadopt")
	pc := parentCookie(p.Token)
	child := mkChild(t, h, pc, "achadoptkid", "娃")
	kc := loginAs(t, h, "achadoptkid", "password8")
	ach := mkAchievement(t, h, pc, map[string]any{"title": "铲屎官", "conditionType": "adopted_pets", "conditionValue": 3, "rewardPoints": 5})
	// 对照组：同轮结算里都不该达成（没有成年；小鸡只开出 1 个格）
	mkAchievement(t, h, pc, map[string]any{"title": "成年", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 2})
	mkAchievement(t, h, pc, map[string]any{"title": "鸡格", "conditionType": "collection_adopted", "conditionValue": 2, "refSpecies": "chicken", "rewardPoints": 3})

	progressOf := func() achChild {
		t.Helper()
		for _, a := range listAchievements(t, h, pc).Achievements {
			if a.ID != ach.ID {
				continue
			}
			for _, c := range a.Children {
				if c.ChildID == child.ID {
					return c
				}
			}
		}
		t.Fatalf("列表里没有成就 %d 对孩子 %d 的进度", ach.ID, child.ID)
		return achChild{}
	}

	// 第一轮：没有宠物（懒创建的零值账户，Pets 为 nil）→ 0/3，不发奖、不崩
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Fatalf("没有宠物不应发奖: %+v", resp.NewlyAchieved)
	}
	if c := progressOf(); c.Progress != 0 || c.AchievedAt != nil {
		t.Fatalf("没有宠物时的进度 = %+v, want 0 未达成", c)
	}

	// 第二轮：小鸡、小鸭各一只幼崽 → 跨物种合计 2/3，仍不发奖
	addPet(deps, child.ID, "chicken", "yellow", "common", 0)
	addPet(deps, child.ID, "duck", "yellow", "common", 0)
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Fatalf("两只不应发奖: %+v", resp.NewlyAchieved)
	}
	if c := progressOf(); c.Progress != 2 || c.AchievedAt != nil {
		t.Fatalf("两只时的进度 = %+v, want 2 未达成", c)
	}

	// 第三轮：再领一只同格的小鸡幼崽 → 满 3 只，达成；对照组两个都不达成
	addPet(deps, child.ID, "chicken", "yellow", "common", 0)
	resp := settle(t, h, kc)
	if len(resp.NewlyAchieved) != 1 || resp.NewlyAchieved[0].AchievementID != ach.ID ||
		resp.NewlyAchieved[0].Summary != "领养 3 只" {
		t.Fatalf("第三轮 = %+v, want 只有 %d", resp.NewlyAchieved, ach.ID)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 5 {
		t.Errorf("余额 = %d, want 5", got)
	}
	if c := progressOf(); c.Progress != 3 || c.AchievedAt == nil {
		t.Errorf("达成后的进度 = %+v, want 3 已达成", c)
	}
	assertLedgerChain(t, deps.DBs, child.ID)

	// 再结算：不重发
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Errorf("重复结算不应再发奖: %+v", resp.NewlyAchieved)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi -run 'TestAchievement(CRUD|Validation|SettleAdoptedPets)$' -count=1`
Expected: FAIL——`adopted_pets` 被 `isConditionType` 拒为 422，`mkAchievement` Fatal（`建成就 = 422 …invalid_condition_type`）。

- [ ] **Step 3: 0005 的 CHECK 并入新类型**

编辑 `migrations/0005_achievements.sql`，`achievements.condition_type` 的 CHECK 清单改为（其余内容不动，不新建迁移文件）：

```sql
  condition_type TEXT NOT NULL CHECK (condition_type IN
    ('item_count','adult_pets','adopted_pets','total_earn_points','collection_adult','collection_adopted',
     'species_collection_adult','species_collection_adopted')),
```

- [ ] **Step 4: 实现 handler 支持**

`internal/httpapi/achievements_handlers.go`：

1. `isConditionType`：`case` 列表在 `"adult_pets"` 后加 `"adopted_pets"`；函数注释「是否七种条件类型之一」改「八种」。
2. `summaryOf`：在 `case "adult_pets"` 分支之后加

```go
	case "adopted_pets":
		return fmt.Sprintf("领养 %d 只", a.ConditionValue)
```

3. `metric`：在 `case "adult_pets"` 分支之后加

```go
	case "adopted_pets":
		return int64(len(list)), nil
```

4. 创建与 PATCH 两处 `maxN` 上方的注释「基础三类」改「基础四类」（逻辑不变：默认值 1,000,000 已覆盖新类型）。

- [ ] **Step 5: 跑测试确认通过**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/pets ./internal/httpapi ./internal/db ./internal/app -count=1`
Expected: PASS（含迁移全量测试）

- [ ] **Step 6: 静态检查、格式检查、提交**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe vet ./...`
Expected: 无输出

Run（工作副本是 CRLF，`gofmt -l` 会全员误报，所以用这条）:
```bash
for f in internal/httpapi/achievements_handlers.go internal/httpapi/achievements_handlers_test.go; do
  diff <(tr -d '\r' < "$f") <(tr -d '\r' < "$f" | C:/Users/Ryan/sdk/go1.27.4/bin/gofmt.exe) >/dev/null || echo "需要 gofmt: $f"
done
```
Expected: 无输出（有输出就对那个文件跑 `gofmt -w` 后重跑 Step 5）

Run:
```bash
git add migrations/0005_achievements.sql internal/httpapi/achievements_handlers.go internal/httpapi/achievements_handlers_test.go
git commit -m "feat(achievements): 领养 N 只宠物条件" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: 前端——下拉项、类型联合、README

**Files:**
- Modify: `web/src/types.ts:245`
- Modify: `web/src/views/parent/AchievementsView.vue:23`
- Modify: `README.md:10`

**Interfaces:**
- Consumes: Task 1 的条件类型标识符 `adopted_pets`（基础类型，N 1..1,000,000）。
- Produces: 家长「成就」页可创建「领养宠物」成就；卡片 chip 显示 `x/N`。

- [ ] **Step 1: 类型联合**

`web/src/types.ts` 的 `AchievementConditionType` 第一行改为：

```ts
  | 'item_count' | 'adult_pets' | 'adopted_pets' | 'total_earn_points'
```

- [ ] **Step 2: 家长页下拉项**

`web/src/views/parent/AchievementsView.vue` 的 `CONDITIONS`，在「成年宠物」那行之后加：

```ts
  { key: 'adopted_pets', label: '领养宠物', unit: '只' },
```

（`maxValue` / `canAdd` / `chipText` / 编辑弹窗都不用改：新类型不是收集类也不是跨物种类，自然落在「其余类型」分支。）

- [ ] **Step 3: README**

`README.md:10` 的条件清单改为：`（积分项次数 / 成年宠物 / 领养宠物 / 累计得分 / 集齐图鉴 / 集齐多个物种）`。

- [ ] **Step 4: 构建与类型检查**

Run: `npm --prefix web run build`
Expected: vue-tsc 与 vite 均通过，输出 `✓ built in ...`。

- [ ] **Step 5: 提交**

```bash
git add web/src/types.ts web/src/views/parent/AchievementsView.vue README.md
git commit -m "feat(web): 成就表单支持领养宠物" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 3: 端到端验收（主 agent 执行，不入实现者任务）

- 用新二进制 + **全新临时库**启动：`-addr 127.0.0.1:18082 -db <临时目录>/preview.db`（18080 上是用户的演示服务，别动；演示库是旧版七种类型的 CHECK，建不了新类型）。
- API：家长创建 `adopted_pets`、N=3、奖励 9 → `summary == "领养 3 只"`；带 `refSpecies` → 422 `invalid_species`；`PATCH conditionValue=5` → `summary == "领养 5 只"`。
- 家长页截图：下拉含「领养宠物」（排在「成年宠物」后）；选中后标签「数值（只）」、没有物种下拉、没有「最多」提示与「全部」按钮、填齐后「添加」可用；列表 chip 为 `x/3`。
- 孩子端冒烟：专用测试娃在宠物页领养 3 只 → 结算发奖一次，庆祝弹窗条件说明为「领养 3 只」（判定细节已有单测兜底）。
- 只用专用测试数据，不动 小明 / 小雨 的待庆祝；验收完停掉 18082 服务。
