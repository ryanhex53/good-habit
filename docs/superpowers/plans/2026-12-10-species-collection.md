# 跨物种成就（集齐 N 个物种）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在成就系统上新增「集齐 N 个物种」两类条件，让家长用一条成就覆盖多个物种（每个物种图鉴全部集齐算 1 个）。

**Architecture:** 后端新增两个条件类型（`species_collection_adult` / `species_collection_adopted`），判定 = 目录里图鉴完整的物种数；类型直接并入**尚未上线**的 0005 迁移（不需要单列 0006）。前端在家长「成就」页加两个下拉项，N 上限 = 物种数（当前 4）。

**Tech Stack:** Go 1.27（stdlib net/http）、SQLite（modernc）、Vue 3.5 + TS + Vite + Tailwind/daisyUI。

**Spec:** `docs/superpowers/specs/2026-12-09-achievements-design.md`（D13、§4.1、§4.2、§7、决策 AB、验收修订 #3/#4）

## Global Constraints

- 条件类型标识符逐字：`species_collection_adult` / `species_collection_adopted`；其余已有标识符不改。
- 这两类不带 `refSpecies`（带了 → 422），`conditionValue` 1..物种数（`len(pets.Catalog())`，当前 4）。
- 语义：某物种的每个「品种|毛色」格都至少有一只满足口径的宠物，该物种才算集齐 1 个；`_adult` 口径 = 此刻成年（Stage 4），`_adopted` = 领养过即算。
- 摘要逐字：N 等于物种数 → `集齐全部 {4} 个物种的图鉴（养到成年）` / `（领养到即算）`；否则 → `集齐任意 {N} 个物种的图鉴（养到成年/领养到即算）`。
- 管理页 chip 逐字：`已集齐 {progress}/{N} 个物种`（超 N 由 `min(当前值, N)` 截断，沿用现有逻辑）。
- 跨物种类型直接并入未上线的 `0005_achievements.sql` 的 `condition_type` CHECK：没有已部署的旧库需要升级。0005 已提交过，但功能未上线，发布前允许回改。
- 不新增前端依赖；不碰 `web/src/fx/confetti.ts`、庆祝弹窗。
- 未提交的工作树里已有上一批改动（礼花 / 弹窗 / 表单对齐），提交本计划时只 `git add` 本任务涉及文件，勿把 `.agents/`、`skills-lock.json` 带入。

## Review Focus

- 0005 改 CHECK 后，全新库直接带七种类型；已有 0005 的本地库只要重建（或由开发环境自行重置）即可，不提供旧库升级路径。
- `species_collection_*` 与既有 `collection_*` 的判定互不串味：单物种类仍只看 `refSpecies`；跨物种类忽略 `refSpecies`。
- 进度截断：已集齐物种数超过 N 时 chip 显示 `N/N`，不显示超过 N。
- 编辑弹窗：跨物种成就的 N 上限是物种数（4），不是某个物种的图鉴格数；保存后摘要随之改变。
- 孩子端庆祝的 `summary` 来自服务端 `summaryOf`，新类型必须能生成，不能为空串。

---

### Task 1: 后端——0005 CHECK 并入跨物种类型、判定、校验与摘要

**Files:**
- Modify: `migrations/0005_achievements.sql`
- Modify: `internal/pets/collection.go`
- Test: `internal/pets/collection_test.go`
- Modify: `internal/httpapi/achievements_handlers.go`
- Test: `internal/httpapi/achievements_handlers_test.go`

**Interfaces:**
- Produces: `pets.FullyCollectedSpecies(list []pets.State, adultOnly bool, now int64) int` —— 目录里图鉴完整的物种数。
- Produces: 条件类型 `species_collection_adult` / `species_collection_adopted` 被 `POST/PATCH /api/achievements` 接受；`GET /api/achievements` 的 `summary` / `children[].progress` 对新类型生效；结算自动生效。
- Consumes: 既有 `pets.CollectedCount`、`pets.SpeciesTotal`、`pets.Catalog`。

- [ ] **Step 1: 写失败的纯函数测试**

在 `internal/pets/collection_test.go` 末尾追加：

```go
func TestFullyCollectedSpecies(t *testing.T) {
	full := []State{
		petAt("chicken", "yellow", "common", 0),
		petAt("chicken", "yellow", "rare", 0),
		petAt("chicken", "yellow", "ultra", 0),
		petAt("cat", "orange", "common", 0), // 小猫只集齐 1/15 格
	}
	if got := FullyCollectedSpecies(full, false, A); got != 1 {
		t.Errorf("领养口径 = %d, want 1（小鸡整图鉴 3 格）", got)
	}
	adult := []State{
		petAt("chicken", "yellow", "common", 168),
		petAt("chicken", "yellow", "rare", 168),
		petAt("chicken", "yellow", "ultra", 168),
		petAt("duck", "yellow", "common", 167), // 差一点成年，不算；且只有 1/3 格
	}
	if got := FullyCollectedSpecies(adult, true, A); got != 1 {
		t.Errorf("成年口径 = %d, want 1（小鸭那格 167 不算成年，且本来也只 1/3 格）", got)
	}
	if got := FullyCollectedSpecies(adult, false, A); got != 1 {
		t.Errorf("领养口径（成年列表）= %d, want 1（小鸡完整；小鸭只有 1 格）", got)
	}
	if got := FullyCollectedSpecies(nil, false, A); got != 0 {
		t.Errorf("空列表 = %d, want 0", got)
	}
}
```

（`adult` 列表里小鸡三格成年前值是 168、小鸭一格为 167 且只有这一格——所以两个口径都只有小鸡算“图鉴完整”。）

- [ ] **Step 2: 跑测试确认失败**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/pets -run TestFullyCollectedSpecies -v`
Expected: FAIL（`undefined: FullyCollectedSpecies`）

- [ ] **Step 3: 实现纯函数**

在 `internal/pets/collection.go` 末尾追加：

```go
// FullyCollectedSpecies 目录里图鉴完整（每格至少一只满足口径）的物种数；adultOnly 时只按成年宠物算。
func FullyCollectedSpecies(pets []State, adultOnly bool, now int64) int {
	n := 0
	for _, sp := range Catalog() {
		if CollectedCount(pets, sp.Key, adultOnly, now) >= SpeciesTotal(sp.Key) {
			n++
		}
	}
	return n
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/pets -run TestFullyCollectedSpecies -v`
Expected: PASS

- [ ] **Step 5: 0005 的 CHECK 并入两种新类型**

编辑 `migrations/0005_achievements.sql`，把 `achievements.condition_type` 的 CHECK 清单从五行扩为：

```sql
  condition_type TEXT NOT NULL CHECK (condition_type IN
    ('item_count','adult_pets','total_earn_points','collection_adult','collection_adopted',
     'species_collection_adult','species_collection_adopted')),
```

其余内容（ledger 重建等）不动；不新建迁移文件。

- [ ] **Step 6: 写失败的后端行为测试**

在 `internal/httpapi/achievements_handlers_test.go` 的 `TestAchievementCRUD` 摘要表（约 :102-116）追加两行：

```go
		{map[string]any{"title": "多种", "conditionType": "species_collection_adopted", "conditionValue": 4, "rewardPoints": 1}, "集齐全部 4 个物种的图鉴（领养到即算）"},
		{map[string]any{"title": "多种2", "conditionType": "species_collection_adult", "conditionValue": 2, "rewardPoints": 1}, "集齐任意 2 个物种的图鉴（养到成年）"},
```

在 `TestAchievementValidation` 的用例表（约 :143-215）追加：

```go
		{"跨物种类带物种", body(map[string]any{"conditionType": "species_collection_adopted", "refSpecies": "chicken"}), "invalid_species"},
		{"跨物种数超物种数", body(map[string]any{"conditionType": "species_collection_adult", "conditionValue": 5}), "invalid_condition_value"},
```

新增结算测试（放在 `TestAchievementSettleAllTypes` 之后）：

```go
func TestAchievementSettleSpeciesCollection(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achspecies")
	pc := parentCookie(p.Token)
	child := mkChild(t, h, pc, "achspecieskid", "娃")
	kc := loginAs(t, h, "achspecieskid", "password8")
	achO := mkAchievement(t, h, pc, map[string]any{"title": "多物种领养", "conditionType": "species_collection_adopted", "conditionValue": 2, "rewardPoints": 7})
	achA := mkAchievement(t, h, pc, map[string]any{"title": "多物种成年", "conditionType": "species_collection_adult", "conditionValue": 1, "rewardPoints": 3})

	// 第一轮：只集齐小鸡（3 格，领养即算）→ 跨物种进度 1/2，不发奖
	for _, v := range []string{"common", "rare", "ultra"} {
		addPet(deps, child.ID, "chicken", "yellow", v, 0)
	}
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Fatalf("只集齐一个物种不应发奖: %+v", resp.NewlyAchieved)
	}
	// 管理页进度 = 完整物种数（1/2）
	var prog int64 = -1
	for _, a := range listAchievements(t, h, pc).Achievements {
		if a.ID != achO.ID {
			continue
		}
		for _, c := range a.Children {
			if c.ChildID == child.ID {
				prog = c.Progress
			}
		}
	}
	if prog != 1 {
		t.Fatalf("跨物种进度 = %d, want 1", prog)
	}
	// 第二轮：集齐小鸭 → 领养口径达成（2/2）
	for _, v := range []string{"common", "rare", "ultra"} {
		addPet(deps, child.ID, "duck", "yellow", v, 0)
	}
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 1 || resp.NewlyAchieved[0].AchievementID != achO.ID {
		t.Fatalf("第二轮 = %+v, want 只有 %d", resp.NewlyAchieved, achO.ID)
	}
	// 第三轮：把小鸡三格推到成年 → 成年口径集齐 1 个物种
	for _, v := range []string{"common", "rare", "ultra"} {
		addPet(deps, child.ID, "chicken", "yellow", v, 168)
	}
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 1 || resp.NewlyAchieved[0].AchievementID != achA.ID {
		t.Fatalf("第三轮 = %+v, want %d", resp.NewlyAchieved, achA.ID)
	}
	assertLedgerChain(t, deps.DBs, child.ID)
}
```

（`listAchievements` 的返回结构以现有测试里 `l.Achievements[0].Children` 的用法为准。）

- [ ] **Step 7: 跑测试确认失败**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/httpapi -run 'TestAchievement' -count=1`
Expected: FAIL（`species_collection_*` 被拒 422 / summary 空串）

- [ ] **Step 8: 实现 handler 支持**

`internal/httpapi/achievements_handlers.go`：

1. `isConditionType` 的 switch 增加两个 case。
2. 新增：

```go
// isSpeciesCollectionType 是否跨物种「集齐 N 个物种」类。
func isSpeciesCollectionType(t string) bool {
	return t == "species_collection_adult" || t == "species_collection_adopted"
}
```

3. `summaryOf` 增加分支：

```go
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
```

4. `metric` 增加分支：

```go
	case "species_collection_adult":
		return int64(pets.FullyCollectedSpecies(list, true, now)), nil
	case "species_collection_adopted":
		return int64(pets.FullyCollectedSpecies(list, false, now)), nil
```

5. 创建校验的 `maxN` 计算：

```go
	maxN := int64(1000000)
	if isCollectionType(body.ConditionType) {
		maxN = int64(pets.SpeciesTotal(body.RefSpecies))
	} else if isSpeciesCollectionType(body.ConditionType) {
		maxN = int64(len(pets.Catalog()))
	}
```

（`refSpecies` 的互斥校验不用改：`isCollectionType` 为假时带了物种走 else-if → `invalid_species`，正好满足“跨物种带物种 → 422”。）

6. PATCH 的 `maxN` 计算同样加 `else if isSpeciesCollectionType(cur.ConditionType) { maxN = int64(len(pets.Catalog())) }`。

- [ ] **Step 9: 跑测试确认通过**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe test ./internal/pets ./internal/httpapi ./internal/db -count=1`
Expected: PASS（含迁移全量测试）

- [ ] **Step 10: 格式化、静态检查、提交**

Run: `C:/Users/Ryan/sdk/go1.27.4/bin/go.exe vet ./...`
Run: `C:/Users/Ryan/sdk/go1.27.4/bin/gofmt.exe -l internal migrations`（预期只列出既有的两处漂移，不新增）
Run:
```bash
git add migrations/0005_achievements.sql internal/pets/collection.go internal/pets/collection_test.go internal/httpapi/achievements_handlers.go internal/httpapi/achievements_handlers_test.go
git commit -m "feat(achievements): 跨物种集齐 N 个物种条件" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: 前端——下拉项、表单上限、进度 chip、README

**Files:**
- Modify: `web/src/types.ts:244-246`
- Modify: `web/src/views/parent/AchievementsView.vue`
- Modify: `web/src/components/AchievementEditDialog.vue`
- Modify: `README.md:10`

**Interfaces:**
- Consumes: Task 1 的条件类型标识符与 1..物种数 的 N 上限；`GET /api/achievements` 的 `species` 数组长度 = 物种数。
- Produces: 家长页可创建 / 编辑跨物种成就；卡片 chip 显示 `已集齐 x/N 个物种`。

- [ ] **Step 1: 类型联合**

`web/src/types.ts`：

```ts
export type AchievementConditionType =
  | 'item_count' | 'adult_pets' | 'total_earn_points'
  | 'collection_adult' | 'collection_adopted'
  | 'species_collection_adult' | 'species_collection_adopted'
```

- [ ] **Step 2: 家长页**

`web/src/views/parent/AchievementsView.vue`：

1. `CONDITIONS` 追加：

```ts
  { key: 'species_collection_adult', label: '集齐多个物种（养到成年）', unit: '个物种' },
  { key: 'species_collection_adopted', label: '集齐多个物种（领养到即算）', unit: '个物种' },
```

2. 新增 computed：

```ts
const isSpeciesCount = computed(
  () => newType.value === 'species_collection_adult' || newType.value === 'species_collection_adopted',
)
```

3. `maxValue`：

```ts
const maxValue = computed(() => {
  if (isSpeciesCount.value) return species.value.length
  if (!isCollection.value) return 1_000_000
  return species.value.find((sp) => sp.key === newSpecies.value)?.total ?? 0
})
```

4. 「全部」按钮与上限提示的 `v-if` 都把 `isCollection` 扩成 `(isCollection || isSpeciesCount)`（两处：按钮、标签行里的 `最多 {{ maxValue }}` span）。物种下拉保持 `v-if="isCollection"`——跨物种类不选物种。
5. `chipText` 的进度分支：

```ts
  const progress = a.conditionType.startsWith('species_collection_')
    ? `已集齐 ${c.progress}/${a.conditionValue} 个物种`
    : a.conditionType.startsWith('collection_')
      ? `已集齐 ${c.progress}/${a.conditionValue} 种`
      : `${c.progress}/${a.conditionValue}`
```

- [ ] **Step 3: 编辑弹窗**

`web/src/components/AchievementEditDialog.vue`：

```ts
const isSpeciesCount = props.achievement.conditionType.startsWith('species_collection_')
const maxValue = computed(() => {
  if (isSpeciesCount) return props.species.length
  if (!isCollection) return 1_000_000
  return props.species.find((sp) => sp.key === props.achievement.refSpecies)?.total ?? 0
})
```

标签行的上限提示 `v-if` 改为 `(isCollection || isSpeciesCount) && maxValue > 0`。

- [ ] **Step 4: README**

`README.md:10` 的条件清单改为：`（积分项次数 / 成年宠物 / 累计得分 / 集齐图鉴 / 集齐多个物种）`。

- [ ] **Step 5: 构建与类型检查**

Run: `npm --prefix web run build`
Expected: vue-tsc 与 vite 均通过，输出 `✓ built in ...`。

- [ ] **Step 6: 提交**

```bash
git add web/src/types.ts web/src/views/parent/AchievementsView.vue web/src/components/AchievementEditDialog.vue README.md
git commit -m "feat(web): 成就表单支持集齐多个物种" -m "Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 3: 端到端验收（主 agent 执行，不入实现者任务）

- 用新二进制启动（全新临时库与现有测试库各一次）：全新库直接带七种类型；现有测试库（本地已应用过中间版 0006）照常启动。
- 以家长会话创建一条 `species_collection_adopted`、N=2、奖励 9 的成就 → 返回 `summary == "集齐任意 2 个物种的图鉴（领养到即算）"`；`PATCH` N=4 → `summary == "集齐全部 4 个物种的图鉴（领养到即算）"`。
- 家长页截图：下拉含两个新项；选「集齐多个物种」时无物种下拉、`数值（个物种） 最多 4`、输入框仍与同行对齐；列表 chip 文案正确（用测试娃的数据）。
- 孩子端结算进度：用专用测试娃验证第一轮进度 1/2 不发奖、集齐第二个物种后发奖一次（已有单测兜底，页面只做冒烟）。
- 清理验收用的测试成就与宠物，不打扰 小明 / 小雨 的待庆祝。
