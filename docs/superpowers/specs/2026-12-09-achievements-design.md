# 好习惯 · 成就系统 · 设计文档

- 日期：2026-12-09
- 状态：待用户定稿（builder check 已通过；二次复核修订与两轮讨论的改动逐条记在文末「评审采纳记录」）
- 基线：分支 `feat/pet`（HEAD 09d0c17）。文中代码事实均核对于该基线，行号来自只读侦察与逐文件复核。
- 与既有文档的关系：`2026-11-29-pet-design.md` §2 将「成就系统」列为非目标（:39）、§11 列为后续可选（:359）。本文档将其正式立项，取代该非目标定性；另按 D12 修订其领养抽取规则（见 4.6）；其余内容不冲突。

## 0. 已由用户拍板的决策

| # | 决策 | 来源 |
|---|------|------|
| D1 | 家长可配置成就：名称、达成条件、奖励积分 | 原始需求 |
| D2 | 条件类型：指定积分项累计获得 N 次；成年宠物 ≥ N；累计得分 ≥ N 分。另加「图鉴收集」两类，见 D8；再加「跨物种集齐 N 个物种」，见 D13；再加「领养宠物 ≥ N」，见 D14 | 2026-12-09 检查点；2026-12-10 / 12-11 追加 |
| D3 | 达成时机 = 打开页面时结算（惰性）；不做后台定时扫描、不做推送 | 2026-12-09 检查点 |
| D4 | 管理入口 = 家长导航新增「成就」页，照积分项页样式 | 2026-12-09 检查点 |
| D5 | 孩子端反馈 = 🎉 庆祝弹窗（带「收下」按钮；2026-12-10 由 toast 改定）；不做孩子端成就查看页（原始需求："省去另外增加成就的查看界面"） | 2026-12-09 检查点 |
| D6 | 账单筛选 = 「🏆成就」开关按钮（家长"家庭账单" + 孩子"我的账单"两页都加） | 原始需求 + 2026-12-09 修订（由"只看成就"改为开关按钮 🏆成就） |
| D7 | 结算触发 = 只在孩子页面；家长页面一律只读、不结算 | 2026-12-09 builder check 追问（避免家长先开页面结算、抢走孩子端庆祝） |
| D8 | 「图鉴收集」条件 = 物种 + 数量 N（1 到该物种总数，选"全部"即养完所有小鸡 / 小猫）；达标口径分「养到成年」「领养到即算」两种，可分别设置 | 2026-12-09 第二轮讨论 |
| D9 | 庆祝 = 弹窗 + 喷礼花动画；多个成就同时达成时逐个体现，不合并（点了「收下」才出下一个） | 2026-12-09 第二轮讨论；2026-12-10 由通知改定 |
| D10 | 已播过的庆祝下次进入不重播；庆祝没播完就中断的不补播 | 2026-12-09 第二轮讨论 |
| D11 | 礼花形态：双侧礼炮——彩色碎片从屏幕左下、右下两角同时向中上方喷出（由小变大），升到半空后自由飘落、覆盖全屏，约 3 秒 | 2026-12-09 第二轮讨论；2026-12-10 用户上手验收后由「屏幕中央偏上单点喷发」改定；同日决定不检查系统「减少动态效果」，一律播放（家庭设备常关系统动画） |
| D12 | 领养抽取保底：某物种图鉴没集齐前，不出该孩子已有的「品种·毛色」；集齐后恢复完全随机 | 2026-12-09 第三轮讨论 |
| D13 | 「集齐多个物种」= 新增两个跨物种条件类型 `species_collection_adult` / `species_collection_adopted`：N = 要求集齐的物种个数（1..4），每个物种各自的图鉴全部集齐才算 1 个；不指定单一物种 | 2026-12-10 用户上手验收后追加 |
| D14 | 「领养宠物」= 新增基础条件类型 `adopted_pets`：N = 要求领养的宠物只数（1..1,000,000）；按只数计，不看阶段、不分物种 / 品种 / 毛色、同一「品种·毛色」格有两只算两只；不指定物种 | 2026-12-11 用户提出 |

## 1. 意图

孩子持续完成积分项、把宠物养成成年、集齐图鉴的行为，值得被"里程碑式"地奖励。家长按自家规则定义成就（做什么、做多少、奖多少分），系统在孩子达成时自动发放奖励积分并入账单；账单既是记录也是孩子查看成就的唯一界面（🏆 行）。

## 2. 目标 / 非目标 / 反目标

**目标**
1. 家长可创建、编辑、停用、删除（软删）成就。创建时定全部字段：名称、条件类型、数值 N、（积分项类）目标积分项、（收集类）目标物种、奖励积分；创建后可改名称 / N / 奖励 / 启停（条件类型、目标积分项、目标物种不可改，见 4.1）。
2. 八种条件类型（4 种基础 + 4 种图鉴收集：单物种两档 + 跨物种两档）的自动判定与一次性发奖。
3. 达成奖励以新账单 kind `achievement` 入账，余额、balance_after 链、`users.balance = SUM(ledger.delta)` 不变量全部保持。
4. 「🏆成就」开关筛选两张账单页；BillRow 正确渲染 🏆 行。
5. 孩子端结算时逐个弹出庆祝弹窗（弹窗 + 礼花，点了「收下」出下一个）。
6. 管理页展示每个成就下每个孩子的达成日期或实时进度。
7. 领养抽取保底不重复（D12，见 4.6）——让"集齐全部"类的成就现实可达。

**非目标**
- 孩子端成就进度页 / 徽章墙（用户明确省去）。
- 后台定时任务、WebSocket / 轮询推送。
- 可重复成就（每周打卡之类）、成就按孩子限定适用范围（照 reward_item_children 那样的 scope 表）。
- 对抽奖、手动调整、宠物消费流水的成就条件。
- 庆祝的"送达回执 / 补播"机制（D10）。
- 宠物形象 / Rive 素材的任何改动。

**反目标**
- 任何路径下同一孩子同一成就被发放两次奖励。
- 打破余额不变量（balance_after 断链、`users.balance` 与 SUM 不一致）。
- 重启后把已经落盘的奖励再发一遍。
- 孩子看到"达成"提示、余额却没涨，或账上没有的"幽灵奖励"。
- 同一个成就的庆祝在孩子面前播第二次。

## 3. 角色

- **家长**（`RequireRole("parent")`，middleware.go:30-43）：成就 CRUD、查看每孩子进度。家长页面一律不触发结算（D7），对余额只读。
- **孩子**（child role）：触发自身结算、收到庆祝、在账单看 🏆 行。孩子不能创建/编辑成就，也没有成就列表接口（无查看页）。

## 4. 产品行为

### 4.1 家长配置成就（新页 /parent/achievements）

- 页面照 `web/src/views/parent/ItemsView.vue` 的形态：顶部内联添加表单 + RowCard 卡片列表 + `useDialogs` 编辑。导航项放进「设置」组（ParentLayout.vue:20-27，与积分项并列）。
- 添加字段：成就名称、条件类型、数值 N、奖励积分，以及随类型出现的第三项：
  - 条件类型下拉 8 项：获得积分项 / 成年宠物 / 领养宠物 / 累计得分 / 集齐图鉴（养到成年）/ 集齐图鉴（领养到即算）/ 集齐多个物种（养到成年）/ 集齐多个物种（领养到即算）。
  - 「获得积分项」→ 积分项下拉（只列启用中的积分项；`GET /api/reward-items` 返回含停用项，前端过滤）。
  - 「集齐图鉴」两类 → 物种下拉（小鸡 / 小鸭 / 小猫 / 小狗）。N 的上限随物种变化（3 / 3 / 15 / 15），并提供「全部」快捷选择把 N 填成上限。
  - 「集齐多个物种」两类 → 没有物种下拉；N = 要求集齐的物种个数，上限为物种数（当前 4），「全部」把 N 填成物种数。
  - 「领养宠物」→ 没有附加下拉；N = 要求领养的宠物只数，上限 1,000,000。
- 校验：`rewardPoints` 沿用积分项口径（items_handlers.go:79-82：1..100000）；成就名称 trim 后 1–30 字——积分项标题现在只校验非空（items_handlers.go:74-78），没有长度规则可继承，而成就名会快照进账单、庆祝卡和管理页 chips，必须限长。
  - `item_count`：`conditionValue` 1..1,000,000，`refRewardItemId` 必填、属于本家族（复用 `owned()` items_handlers.go:309-323）且创建时处于启用中。
  - `adult_pets` / `adopted_pets` / `total_earn_points`：`conditionValue` 1..1,000,000。
  - `collection_adult` / `collection_adopted`：`refSpecies` 必填且在目录内；`conditionValue` 1..该物种的「品种 × 毛色」总数（按 `pets.Catalog()` 现算）。目录将来扩充时上限自动跟随，但已有成就的 N 不会自动变大。
  - `species_collection_adult` / `species_collection_adopted`：不带 `refSpecies`（带了 → 422）；`conditionValue` 1..物种数（按 `pets.Catalog()` 现算，当前 4）。
  - 三组字段互斥：`refRewardItemId` 只在 item_count 时非空，`refSpecies` 只在收集类时非空。
- 可改与不可改：名称、数值 N、奖励积分、启停可编辑；**条件类型、目标积分项、目标物种创建后不可修改**（PATCH 带了且与现值不同 → 422），要换条件就新建一个成就。否则"已达成的孩子"会挂在一个他从未满足过的新条件上，管理页出现无法解释的 ✅。
- 卡片展示：标题、条件摘要、奖励 +N 分、每个启用中孩子一枚状态 chip：已达成 `✅大宝 12-09`；未达成显示进度；当前值已达标但尚未结算（孩子还没触发过结算）加 `·待结算` 后缀。进度写法随类型：次数类 `二宝 3/10`（min(当前值, N)），单物种收集类 `二宝 已集齐 5/15 种`，跨物种收集类 `二宝 已集齐 2/3 个物种`。条件摘要示例："累计获得「刷牙」10 次" / "养到成年 3 只" / "领养 3 只" / "累计得分 200 分" / "把小鸡的全部 3 种都养到成年"（N 等于总数时）/ "集齐小猫的 5 种（领养到即算）" / "集齐任意 3 个物种的图鉴（养到成年）" / "集齐全部 4 个物种的图鉴（领养到即算）"（N 等于物种数时，无"任意"）。管理页 GET 保持无副作用（决策 C），待结算状态如实呈现。
- 「不适用」：积分项类成就引用的积分项若限定了适用孩子，范围外的孩子本来就没法记这一项（`item_not_applicable`，earnings_handlers.go:62-65）。这类孩子在历史计数为 0 时 chip 显示「二宝 不适用」，而不是永远的 0/10；有过历史记录的照常显示进度。收集类不涉及。
- 追溯判定：新建的成就按历史判定——已经满足条件的孩子，下次结算就达成并领奖。
- 行内操作：编辑（BaseDialog 弹窗：名称 / N / 奖励可改，条件只读展示）、停用/启用（PATCH active）、删除（软删 active=0，照积分项 DELETE）。
- 编辑语义：修改 N / 奖励只影响尚未达成的孩子；已达成者的标记与历史账单行不变（奖励 delta 与名称都已快照）。N 调低后，未达成的孩子按当前进度在下一次结算达成。
- 停用/删除后：不再参与判定；已产生的 🏆 账单行保留。重新启用后照常判定。
- 条件引用的积分项后来被停用/软删：计数继续从账单流水统计，成就仍然有效。

### 4.2 达成判定与结算（惰性）

- **触发点（前端，D7）**：只有孩子端，三处：
  - 「首页」（HomeView）与「我的账单」（BillsView）：页面挂载时、页面从后台回到前台时（`visibilitychange` → visible；先例 PetView.vue:301-304）。
  - 「宠物」页（PetView）：领养揭晓弹窗关闭后（`finishAdopt`，PetView.vue:196-210）、每次照料成功后（PetView.vue:217-242）。"领养到即算"和照料把宠物推到成年都只发生在这里，不在这里结算的话庆祝会和引发它的动作脱节。

  家长页面（概览/账单/成就管理）一律只读：不发奖、不动余额。奖励与庆祝因此总是发生在孩子面前。
- **先后顺序（必须）**：首页与账单页先 `await` 结算、再加载页面数据——否则庆祝说 +20 分，余额卡 / 账单列表却还是旧值。结算请求失败不阻塞页面：吞掉错误照常加载。宠物页在动作成功后结算，有新达成时刷新一次余额（`load()`）。同一时刻的并发触发由 composable 去重，只保留一个在途结算。
- **已知延迟**：宠物被动成长到成年时没有任何请求发生，这类成就要等孩子切到首页 / 账单、或在这两页回到前台才结算——这是 D3 惰性模型的既定行为。
- **判定（后端语义）**：结算 = 对每个 active 且该孩子未达成的成就计算当前值：
  - `item_count`：`SELECT COUNT(*) FROM ledger WHERE child_id=? AND kind='earn' AND ref_reward_item_id=?`（从流水统计，见 4.1 最后一条）。
  - `total_earn_points`：`SELECT COALESCE(SUM(delta),0) FROM ledger WHERE child_id=? AND kind='earn'`（只算得分项，不含抽奖 / 调整 / 宠物消费，也不含成就奖励本身）。
  - `adult_pets`：对该孩子的宠物逐只 `pets.Derive(st, now).Stage >= 4` 计数（internal/pets/state.go:112,119-120；宠物永不删除，计数无损——pet_handlers 无 delete 路由，server.go:96-102）。
  - `adopted_pets`：该孩子名下宠物的只数（结算与进度共用的宠物快照 `len(list)`）——不看阶段、不去重、不分物种；同一「品种|毛色」格有两只算两只。宠物永不删除（同上），所以也就是累计领养数。
  - `collection_adult`：该孩子名下该物种的宠物，按「品种|毛色」去重，取此刻派生阶段为成年（Stage == 4）的组合数。同一格养了两只只算一种。
  - `collection_adopted`：同样去重，但不看阶段——这一格调出来过就算。
  - `species_collection_adult`：遍历目录里每个物种，某物种的全部「品种|毛色」格都至少有一只此刻成年的，该物种算集齐 1 个；当前值 = 图鉴完整的物种数。
  - `species_collection_adopted`：同样按物种遍历，但不看阶段——每格领养过就算；当前值 = 图鉴完整的物种数。
  - 四个收集类都在内存里算（加锁拷贝宠物列表后推导），与图鉴接口是同一套推导（pet_handlers.go:403-418）；单物种口径用 `pets.CollectedCount` / `pets.SpeciesTotal`，跨物种只是对目录逐个物种套用同一口径再计数。
  - 当前值 ≥ N → 待发奖。
- **发奖（临界区，详见 6.4）**：加孩子锁后**再次**核对内存标记，并先与 DB 标记对账一次；然后逐个 `Balance += rewardPoints`、写内存标记、`Enqueue(AchievementOp)`；出锁后 `writer.Flush()`（写后读屏障，先例 read_handlers.go:68-73）。结算开头先 `Flush()` 一次，保证 COUNT/SUM 读到最近入账。`deps.Flush` 为 nil（无 writer 的测试装配）时跳过屏障；Flush 出错不改变结算结果（与 earn 同语义），只记日志。
- 计数来源与发奖无反馈回路：成就奖励行 kind≠earn，不影响 item_count / total_earn_points。

### 4.3 奖励入账

- 新账单 kind：`'achievement'`。delta = 奖励分（>0），`balance_after` 快照，`note = 达成成就「{标题}」`（**快照**：成就后来改名/停用不影响历史行显示——与 earn 的 join-live 行为不同，属有意选择）。
- 该行 `user_agent` 为空串（不是哪台设备的操作），账单上不显示设备标签。
- 达成标记行、🏆 账单行、`users.balance` 三处写入在同一个算子事务里完成（6.3）。崩溃安全见 §8。

### 4.4 账单展示与「🏆成就」筛选

- `GET /api/ledger` 新增可选参数 `kind`，合法值 = 五种 kind 之一，非法值 **422 invalid_input**（照本 API 入参校验的家规：同 handler 的 childId / before / limit 都是 422 `invalid_input`，read_handlers.go:210-238）；SQL 增加 `kind = ?` 谓词（read_handlers.go:240-251 处）。`before` 游标分页行为不变。
- 家长 BillsView 与孩子 BillsView 各加一枚「🏆成就」开关按钮（chip 样式，复用 ChildScopeChips 的 `btn rounded-full` + `aria-pressed` 形态，ChildScopeChips.vue:33-62）；家长页与孩子下拉同排。打开时请求带 `kind=achievement`，关闭恢复默认；**切换开关必须清空已加载行与分页游标后重载**（照家长页 `switchChild`，parent/BillsView.vue:34-39），否则无限滚动会拼接两种筛选的行。开关状态不跨页面保留。开启态空列表文案：「还没有达成任何成就」。
- BillRow.vue 增加 `achievement` 分支：图标 🏆（:9-17 的 if/else 处），原因文案 = note（:18-28 处）。金额颜色沿用 `text-success`：它是正入账，与 earn 同色（:30-35）；不用 `text-warning`——浅色主题下该色（#b97a0a）对白底对比度约 3.6:1，低于 18px 半粗文本需要的 4.5:1，success 色（#2e8540）约 4.6:1（app.css:42-44）。与 earn 的区分靠 🏆 图标和文案。

### 4.5 孩子端庆祝通知

- 结算响应返回 `newlyAchieved` 数组；非空时**逐条排队播放**，不合并（D9）。每条是一个带「收下」按钮的弹窗，孩子点了才出下一条。
- 每条 = 一个庆祝弹窗 + 一次礼花。弹窗照抽奖结果弹窗的形态（ResultModal.vue：居中一列、品牌色标题、底部通栏主按钮），自上而下是：`🎉 达成成就 🎉`、成就名称（中号字）、`+{N} 积分`（单独一行、大号粗体、成功色）、达成条件说明（结算接口返回的 `summary` 快照，如 `累计获得「刷牙」10 次`）、主按钮「收下」。弹窗不可关闭（Esc 与点遮罩都无效），必须点按钮；只有模态对话框默认的轻微压暗，不另加遮罩层，礼花在弹窗四周照常可见。
- 礼花（D11，双侧礼炮）：屏幕左下、右下两角各一门「礼炮」，每次庆祝同时向中上方喷射彩色碎片（两门共约 180 片，9–18px）。碎片从角落出发时很小、边飞边变大，最高点铺满上半屏；到顶后减速飘落（有终速，不是砸下来），边转边翻、左右轻摆，覆盖整个屏幕；寿命约 3 秒，最后淡出，出屏即移除。速度按屏幕宽高换算，手机竖屏与桌面观感一致。这些都是观感参数，验收时按观感调。
- 实现是手写的 canvas 2D 粒子（新文件 `web/src/fx/confetti.ts`）：全屏固定画布、不拦截点击、用主题色。不引入第三方库——运行时依赖目前只有 vue / vue-router / Rive（package.json:12-16），转盘画布也是手写的（WheelCanvas.vue）。礼花不检查系统「减少动态效果」，一律播放（2026-12-10 用户决定：家庭设备常关着系统动画，否则孩子整段错过礼花）。
- 队列在应用层，不在页面里：新建庆祝宿主挂在 App.vue（与 ToastHost 并列），队列是模块级单例。普通 toast 全局只有一条、且路由一切换就清（useToast.ts:9-10,30），庆祝不能走它——孩子看着弹窗时切页面，弹窗留着、剩下的要继续播完。弹窗是模态的（原生 `<dialog>` 的 showModal），打开期间页面其余部分不可点。
- **不重播的保证（D10）**："看过"不是一种状态，"发过奖"才是。庆祝只由"结算接口这一次新发的奖励"触发，而每个成就对每个孩子只发一次奖（§8.3 三道防线）。下次进入，结算返回空，什么都不播。浏览器端不存任何"已看过"的记录，没有缓存失效或换设备重播的问题。
- **已知缝隙（用户已知情并选择不补播）**：奖励已发、庆祝没播完（结算响应在网络层丢失，或播到一半页面被整个关掉 / 刷新），没播到的那几条不再补；账单里仍有 🏆 行，积分照常到账。
- 家长端无结算、无庆祝。

### 4.6 领养抽取：集齐前不重复（D12）

现状：领养时品种、毛色两步独立随机（品种等概率，毛色 70 / 25 / 5，catalog.go:268-291），完全不看孩子已经有什么（pet_handlers.go:163-164）。

新规则，按**每个孩子**、**每个物种**分别算：

- 该物种的图鉴还没集齐 → 只在该孩子还没领养过的「品种·毛色」里抽：品种之间机会相等，毛色仍按普通 70 / 稀有 25 / 超稀有 5 加权。也就是每领养一次，必定开出一个新的格子。
- 该物种已经集齐 → 恢复现状的完全随机，可以重复。
- 性格照旧等概率随机，不受影响。

效果：

- 集齐小鸡 / 小鸭恰好 3 次领养，集齐小猫 / 小狗恰好 15 次。"集齐全部（领养到即算）"这类成就因此现实可达。
- 第一次领养出超稀有的概率不变（仍是 5%）；之后随着普通、稀有被集齐，剩下的格子里超稀有的占比逐步升高，最后必然出。按目录推演，第一个超稀有平均在第 3 次（小鸡）/ 第 7 次（小猫）领养出现，现状平均第 20 次。
- "有没有过"按该孩子名下的全部宠物判定；宠物永不删除，格子不会因为什么操作被"丢回去"。

领养面板加一行说明（我的取向，可去掉）：图鉴没集齐时，每次都会开出还没有的品种和毛色。

## 5. 界面清单

| 界面 | 文件 | 变更 |
|------|------|------|
| 家长「成就」页 | `web/src/views/parent/AchievementsView.vue`（新） | 配置 CRUD + 每孩子进度 |
| 家长导航 | `web/src/layouts/ParentLayout.vue:12-35` | 「设置」组增加「成就」项 |
| 路由 | `web/src/router.ts` | `/parent/achievements`（meta.role parent，懒加载） |
| 家长账单页 | `web/src/views/parent/BillsView.vue` | +「🏆成就」开关（只读，不结算） |
| 孩子账单页 | `web/src/views/kid/BillsView.vue` | +「🏆成就」开关；挂载 / 回到前台：先结算后加载 |
| 账单行 | `web/src/components/BillRow.vue` | + achievement 分支 |
| 孩子首页 | `web/src/views/kid/HomeView.vue` | 挂载 / 回到前台：先结算后加载 |
| 宠物页 | `web/src/views/kid/PetView.vue` | 领养揭晓关闭后、照料成功后各结算一次 |
| 宠物页领养面板 | `web/src/views/kid/PetView.vue:430` | "随机毛色 · 随机性格"旁加一行"没集齐时必出新格"的说明 |
| 结算 composable | `web/src/composables/useSettleAchievements.ts`（新） | 调结算接口、在途去重、结果入庆祝队列 |
| 庆祝宿主 | `web/src/components/AchievementCelebrationHost.vue`（新） | 逐条弹庆祝弹窗并喷礼花；挂在 App.vue |
| 礼花 | `web/src/fx/confetti.ts`（新） | canvas 2D 粒子喷发；不检查减少动态效果（2026-12-10 决定） |
| 应用根 | `web/src/App.vue` | 挂载庆祝宿主 |
| 类型 | `web/src/types.ts` | LedgerKind 联合类型（:28）+ 'achievement'；新增 AchievementView / AchievementsResp / SettleResp |

## 6. 架构

### 6.1 状态模型

- `store.FamilyConfig` 增加 `Achievements []store.Achievement`（ID、Title、ConditionType、ConditionValue、RefRewardItemID、RefSpecies、RewardPoints、Active）。加载方式照 `loadFamily`（load.go:243-308）；与积分项不同，**停用项也载入**（管理页要显示），判定时过滤 active。家长 CRUD 后由 `reloadFamily` 整体换新快照，与积分项同路。
- `store.ChildAcct` 增加 `Achievements map[int64]int64`（成就ID → 达成时间 Unix ms；缺省/0 = 未达成）。**读写都必须持孩子锁**（与 Balance / Pets 同纪律，store.go:63-72）——它是 Go map，无锁并发读写会直接崩进程。启动时在 `LoadAll` 里加一步 `loadAchievements`：照 loadPets（load.go:157-188）"先查全量、再逐账户加锁挂载"的方式，排在 loadChildren 之后；查询失败则启动失败（与其它加载一致）。
- 内存标记是权威热状态；DB `achievement_state` 是持久权威。两条水合路径都要覆盖：① 启动 `loadAchievements`；② 停用孩子再恢复启用时的 `hydrateChild`（children_handlers.go:224-257）——必须一并重载标记，否则"达成 → 停用 → 重启 → 恢复"会重复发奖（重启时 loadChildren 只载启用中的孩子，load.go:59）。达成状态随停用/恢复**永久保留**（与宠物的处理一致，children_handlers.go:174-188,201-205）。hydrateChild 里标记加载失败只记日志、不阻塞恢复（与它其它步骤一致）；漏掉的标记由 6.4 的发奖前 DB 对账在下次结算时补回。已声明的边界：hydrateChild 的标记加载若失败（只记日志），而此后该孩子的条件又不再满足（例如 N 被调高），发奖前的 DB 对账就没有触发点，管理页会一直显示未达成，直到下次重启水合。

### 6.2 迁移 `migrations/0005_achievements.sql`

1. `CREATE TABLE achievements` + `CREATE INDEX idx_achievements_family(family_id, active)`。
2. `CREATE TABLE achievement_state`（复合主键）+ `CREATE INDEX idx_achievement_state_child(child_id)`（水合与发奖前对账都按孩子查）。
3. ledger 表重建：照 `0004_pets.sql:29-49` 的完整先例（新表 → `INSERT...SELECT` 显式列清单 → DROP → RENAME → 重建两个索引）。变更点：CHECK 加入 `'achievement'`；新列 `ref_achievement_id INTEGER`（旧行为 NULL）。`sqlite_sequence` 随显式 id 插入延续，`before` 游标存活（0004 的 TestMigrateFromV3PreservesLedger 验证过同一机制）。
4. 同步改 `internal/db/migrate_test.go`：硬编码迁移数 4→5（:42,:62,:115,:195）与表清单（:16-19）。
5. `migrations/0006_adopted_pets.sql`（2026-12-11 追加）：0005 已经应用，已应用的迁移不再回改，所以由新迁移重建 `achievements` 表——同样的四步（新表 → `INSERT...SELECT` 显式列清单 → DROP → RENAME）之后重建 `idx_achievements_family`。列与 0005 逐字一致，只有 `condition_type` 的 CHECK 多一个 `'adopted_pets'`。id 原样搬运：`achievement_state.achievement_id` 与 `ledger.ref_achievement_id` 按名字引用本表，重建后仍指向同一行；自增从旧的最大 id 续接。连接没开 `foreign_keys`（见 §7），DROP 不会被子表行拦下。`migrate_test.go`：硬编码迁移数 5→6，新增 `TestMigrateFromV5PreservesAchievements`。

### 6.3 账本操作 `ledger.AchievementOp`

照 `EarnOp`/`AdjustOp`（ops.go:20-42）形态：

```go
type AchievementOp struct {
    UUID                             string
    FamilyID, ChildID, AchievementID int64
    Delta, BalanceAfter              int64 // BalanceAfter = 入队时锁内算好的快照
    Note                             string
    CreatedAt                        int64 // Unix 毫秒
}
// Apply(tx)（单事务，原子；三步顺序不能换）：
// 1) INSERT INTO achievement_state(achievement_id, child_id, achieved_at) VALUES(...)
//    主键冲突 = 这个孩子这个成就已经发过奖 → 整笔失败回滚，不会产生第二行
// 2) INSERT INTO ledger(uuid, family_id, child_id, delta, balance_after, kind, ref_achievement_id, note, user_agent, created_at)
//    VALUES(..., 'achievement', ?, ?, '', ...)   // user_agent 列 NOT NULL，传空串（ops.go:75 同款）
// 3) setBalance(tx, o.ChildID, o.BalanceAfter)   // ops.go:144-154 同款
```

重复落盘不是幂等、而是被拒：同 (achievement_id, child_id) 撞 achievement_state 主键、同 uuid 撞 ledger 唯一约束，事务整体回滚。这是双发防线的最后一道，前两道是内存标记（锁内核对）与发奖前 DB 对账（6.4）。

写入走既有 group-commit writer（writer.go:76,191），与 earn/draw/pet 同路。同一孩子一次结算发多笔奖时，各算子在锁内连续入队，`BalanceAfter` 依次递增，balance_after 链保持连续。

### 6.4 结算引擎

新文件 `internal/httpapi/achievements_handlers.go` + 纯判定函数（可放 `internal/achievements` 或 handlers 内，builder 定）。锁纪律：先短暂加锁拷贝标记与宠物，解锁后再做 COUNT/SUM 查询，发奖时重新加锁——不得持着孩子锁查库，也不得在锁外读写 `Achievements`。

```
settleChild(familyID, childID, now) []Award:
  if deps.Flush != nil { Flush() }        // 让 COUNT/SUM 读到最近入账；出错只记日志
  fc := Store.Family(familyID); if fc == nil { return nil }
  acct := Store.Child(childID)
  acct.Lock(); done := copy(acct.Achievements); pets := copy(acct.Pets); acct.Unlock()
  pending := [a in fc.Achievements : a.Active && done[a.ID]==0 && metric(childID,a,pets,now) >= a.ConditionValue]
  if pending 为空: return nil
  dbDone := SELECT achievement_id, achieved_at FROM achievement_state WHERE child_id=?   // 发奖前 DB 对账
  acct.Lock():
    for a in pending:
      if acct.Achievements[a.ID] != 0 { continue }      // 并发双发防线
      if t, ok := dbDone[a.ID]; ok {                    // DB 已记、内存漏载
        acct.Achievements[a.ID] = t; continue           // 只补内存，不发奖
      }
      acct.Balance += a.RewardPoints
      acct.Achievements[a.ID] = now
      Enqueue(AchievementOp{UUID: NewUUID(), Delta: a.RewardPoints, BalanceAfter: acct.Balance,
                            Note: "达成成就「"+a.Title+"」", CreatedAt: now, ...})
      awards += {a.ID, a.Title, a.RewardPoints, now}
  acct.Unlock()
  if deps.Flush != nil { Flush() }        // 响应前落盘，随后的账单 / 余额读取能看到新行
  return awards
```

`metric` 对 count / points 类查读连接池，对 `adult_pets` / `adopted_pets` 与各收集类用上面拷出来的 `pets` 推导。管理页的进度计算复用同一个 `metric`，保证"显示已达标"与"真的会发奖"永远是同一个口径。

### 6.5 HTTP 端点（server.go 注册，照 items_handlers 模式）

| 端点 | 角色 | 语义 |
|------|------|------|
| `POST /api/achievements` | parent | 创建，返回成就视图 |
| `PATCH /api/achievements/{id}` | parent | 局部更新名称 / N / 奖励 / active（条件类型、目标积分项、目标物种不可改，见 4.1），同步 `WithTx` + `reloadFamily`（items_handlers.go:90-102,151-182,325-329 模式） |
| `DELETE /api/achievements/{id}` | parent | 软删 active=0 |
| `GET /api/achievements` | parent | `{achievements, species}`。achievements 含每个启用中孩子 `{childId, achievedAt?, progress}`：`achievedAt` 读内存标记（加锁；含尚未落盘的刚达成），`progress` 实时计算。species = 目录里各物种的 `{key, name, total}`（`pets.Catalog()` 现算），供表单做物种下拉和 N 的上限，前端不重复维护目录 |
| `POST /api/achievements/settle` | child | 孩子结算自己（`RequireRole("child")`，家长调用 403）。响应 `{newlyAchieved:[{achievementId,title,rewardPoints,achievedAt}]}` |

显式 POST 做结算（而非 GET 带副作用）：结算会写账本，保持 GET 无副作用。

### 6.6 响应形状

```ts
// types.ts 新增
type AchievementConditionType =
  | 'item_count' | 'adult_pets' | 'adopted_pets' | 'total_earn_points'
  | 'collection_adult' | 'collection_adopted'
interface AchievementView {
  id: number
  title: string
  conditionType: AchievementConditionType
  conditionValue: number
  refRewardItemId: number | null // 仅 item_count
  refRewardItemTitle: string | null
  refSpecies: PetSpeciesKey | null // 仅 collection_*
  refSpeciesName: string | null
  rewardPoints: number
  active: boolean
  // 仅启用中的孩子
  children: { childId: number; achievedAt: number | null; progress: number }[]
}
interface AchievementsResp {
  achievements: AchievementView[]
  species: { key: PetSpeciesKey; name: string; total: number }[]
}
interface SettleResp {
  newlyAchieved: { achievementId: number; title: string; rewardPoints: number; achievedAt: number; summary: string }[]
}
// LedgerKind += 'achievement'（types.ts:28）
```

### 6.7 领养抽取的实现要点

- `internal/pets` 增一个纯函数：输入物种 + 该孩子各格的已有数量，输出每个格子的抽取权重（整数）。规则即 4.6：还有没领养过的格子时，它们的权重 = 毛色档位权重（70 / 25 / 5），已有的为 0；全部领养过后一律按毛色档位权重。品种等概率已经折算进去——每格的权重只由毛色档位决定。
- 抽样沿用现有习惯：crypto/rand 拒绝采样（catalog.go:257-265）。
- `petService.Adopt` 在已持有的孩子锁内，用 `c.Pets` 统计该物种各格数量后调用；原来两步抽取的 `DrawBreed` / `DrawVariant` 若无其它调用方一并删除。性格仍用 `DrawPersonality`。

## 7. 数据模型（DDL 摘要）

```sql
-- 成就表最终形态：0005 建表（七种类型），0006 重建后 CHECK 含 adopted_pets；下面是重建后的定义
CREATE TABLE achievements (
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
CREATE INDEX idx_achievements_family ON achievements(family_id, active);

CREATE TABLE achievement_state (
  achievement_id INTEGER NOT NULL REFERENCES achievements(id),
  child_id INTEGER NOT NULL REFERENCES users(id),
  achieved_at INTEGER NOT NULL,
  PRIMARY KEY (achievement_id, child_id)
);
CREATE INDEX idx_achievement_state_child ON achievement_state(child_id);

-- ledger 重建（照 0004 先例）：
--   kind CHECK 增至 ('earn','draw','adjust','pet','achievement')
--   新列 ref_achievement_id INTEGER REFERENCES achievements(id)
```

注意：本项目的 SQLite 连接没有开 `foreign_keys`（db.go:23-44 的连接串里没有这个 pragma），所有 `REFERENCES` 都只是说明性的、不被强制执行——与既有表一致。真正起约束作用的是主键与唯一约束（achievement_state 主键、ledger.uuid），不要依赖外键做任何校验。

跨物种类型并入 0005（并入当时 0005 尚未应用）。「领养宠物」不回改 0005：2026-12-11 用户指出 0005 已经应用，已应用的迁移文件不再回改，所以由 `migrations/0006_adopted_pets.sql` 重建 `achievements` 表，把 `condition_type` 的 CHECK 扩为八种（§6.2）。**已知限制**：2026-12-10 的中间版本曾有过一个同版本号的 0006（跨物种类型，后并入 0005）；迁移器只按版本号判断是否已应用，`schema_migrations` 里已经记录版本 6 的库会跳过新的 0006，这类库要重建才能新建「领养宠物」成就（用户 2026-12-11 选择保持序号连续、接受这一点）。

图鉴构成（决定收集类 N 的上限）：小鸡、小鸭各 1 个品种 × 3 种毛色 = 3 格；小猫、小狗各 5 个品种 × 3 种毛色 = 15 格（internal/pets/catalog.go:67-180）。"全部"就是这 3 / 15 种。按 4.6 的保底规则，从零到全部集齐恰好是 3 次 / 15 次领养（不改规则的话，因为领养时品种与毛色不能挑，平均要 21 次 / 两三百次）。集齐之后再领养的同格宠物照常属于孩子、照常成长，也计入「成年宠物 ≥ N」。

## 8. 一致性与不变量

1. `users.balance = SUM(ledger.delta)` 与 balance_after 链：AchievementOp 走 setBalance，同款不变量保持（设计基线 2026-11-25-good-habit-design.md:322-326）。
2. `achievement_state` 行与 🏆 ledger 行**同一事务**写入：要么都存在要么都不存在。
3. 双发防线三道，缺一不可：① 发奖在孩子锁内核对内存标记（防并发）；② 发奖前与 DB 标记对账（防水合漏载，并能自愈）；③ achievement_state 主键 + ledger uuid 唯一约束（兜住一切漏网，重复落盘直接失败回滚）。
4. 写入丢失窗口：内存已标记但 writer 未落盘时进程崩溃 → 重启水合自 DB，标记不存在 → 条件仍满足 → 重新发奖；此时余额也因 ledger 行丢失而回退（SUM 重建，load.go:57-92），两态重新一致。可接受：那笔奖励从未落盘，孩子可能看到两次相同的庆祝，但账上只有一笔。
5. 结算只增正 delta，无透支交互；与 earn/draw/pet 共用孩子锁，顺序安全。
6. 结算的 COUNT/SUM 在读连接池执行，与写路径无锁交叉（Flush 屏障保证时点）。
7. `ChildAcct.Achievements` 与 `Pets` 一样只在孩子锁内读写；结算不得持锁查库。
8. 庆祝不重播靠的是"发奖一次性"，不是浏览器端的状态：浏览器里没有任何需要保持一致的"已看"记录。

## 9. 测试策略（照 README:93-96，真 SQLite、无 mock）

- **迁移**：migrate_test 数量 / 表清单更新；0004→0005 升级测试照 TestMigrateFromV3PreservesLedger（migrate_test.go:141-269）——按 0004 列清单铺旧行，升级后逐列核对、旧行 `ref_achievement_id` 为 NULL、`kind='achievement'` 可写、自增 id 续接、非法 kind 被 CHECK 拒。0005→0006 升级测试（TestMigrateFromV5PreservesAchievements）同理：铺成就行、达成记录与引用成就的 🏆 账单行，升级后逐列不变、id 不变、引用仍指向同一行，`adopted_pets` 可写且自增续接，非法类型仍被拒。
- **AchievementOp**：Apply 后 achievement_state + ledger + balance 三处一致；同一 (成就, 孩子) 第二次 Apply 因主键冲突失败、回滚后不产生第二行。（仓库没有"同 UUID 重复 Apply 幂等"的测试口径，不要按那个写。）
- **判定纯函数**（表驱动，管理页进度与结算共用）：
  - item_count（含已停用积分项的历史流水）、total_earn_points（只计 earn）、adult_pets（造 pets 行使派生成长 ≥168）、adopted_pets（幼崽也算、跨物种合计、同格两只算两只、没有宠物 = 0）。
  - collection_adult：同一格调了两只只算一种；别的物种不计；刚好成年（168）算、差一点（167）不算。
  - collection_adopted：刚领养的幼崽也算；去重与物种过滤同上。
- **领养抽取权重**（表驱动）：未集齐时已有格子权重为 0、没领养的格子权重之比等于毛色档位 70 : 25 : 5；恰好集齐后全部恢复 70 : 25 : 5；别的物种、别的孩子的宠物不影响本格权重。端到端：同一孩子连续领养 15 只小猫，图鉴 15 格全亮且无一重复。
- **校验**：单物种收集类缺物种 / 物种非法 / N 超过该物种总数 → 422；跨物种集齐类带物种 / N 超过物种数 → 422；领养宠物类带物种 / N 超过 1,000,000 → 422；非收集类带物种 → 422；item_count 缺积分项 → 422；PATCH 改条件类型 / 物种 → 422。
- **结算 HTTP**：达标 → settle → 发奖一次、余额与账单行正确；再 settle 不重发；并发双 settle 不重发；停用成就不判定；N 调低后可达成；新建成就对已有历史追溯达成；家长调 settle → 403；跨家族成就 404（owned()）；家庭快照未加载时返回空。
- **对账自愈**：内存标记缺失而 DB 有标记 → settle 只补内存、不发奖、响应为空。
- **水合**：孩子停用 → 重启 → 恢复启用 → 达成标记仍在，settle 不重发（hydrateChild 覆盖 achievement_state）。
- **账单**：`?kind=achievement` 只回 🏆 行；非法 kind 422；与 childId / before 组合正常；角色门 401/403（server_test.go:91-124 模式）。
- **journey**：app.New 全链路——建积分项 → 得分 N 次 → settle → 账单出现 🏆 行、余额正确 → 优雅停机 → 重启（照 journey_test.go「阶段二：重启恢复」）后不重发。
- **前端**：无测试设施，门禁为 `vue-tsc -b && vite build`（package.json:8）。以下没有自动化，需浏览器手工验收："先结算后加载""回到前台触发""开关切换重载""多条庆祝逐个播放且切页后继续""礼花在系统减少动态效果下照常播放""再次进入不重播"。

## 10. 文档

- README.md 文档索引（:100-104）追加本设计文档。
- 本文档头部已注明对 pet-design 非目标条目的取代关系。

## 11. 后续可选

- 成就按孩子限定适用范围（照 reward_item_children）。
- 可重复/周期成就（每周、每月重置）。
- 孩子首页宠物卡上的成就进度条 / 最新徽章。
- 成就图标字段（emoji）与解锁弹窗。
- 配置页可选显示"集齐全部平均需要多少次领养"的参考数字（见 §7 末段）。
- 庆祝的送达回执 / 补播（D10 明确本轮不做）。

## 15. 决策归属清单（均属我的既定取向，可推翻）

| # | 决策 |
|---|------|
| A | kind 名 `'achievement'`；ledger 重建顺带加 `ref_achievement_id` 溯源列 |
| B | 🏆 行 note 快照成就名（历史不受改名/停用影响），与 earn 的 join-live 不同系有意选择 |
| C | 结算做成显式 `POST /api/achievements/settle`，GET 一律无副作用 |
| D | 首页与「我的账单」在挂载时与回到前台时各结算一次；先结算后加载页面数据（家长页面不结算，见 D7） |
| E | item_count / total 从账单流水统计（积分项停用/删除不影响已计入历史）；新建成就按历史追溯判定 |
| F | 成就一次性；编辑只影响未达成者；停用后不判定、已发奖行保留 |
| G | 删除 = 软删（照积分项）；管理页显示停用项 |
| H | 管理页每孩子进度实时计算，达成显示日期；范围外且无历史的孩子显示「不适用」；进度与结算共用同一个 metric |
| I | 🏆 行金额沿用 `text-success`（正入账同 earn；warning 色对比度不够），BillRow 图标 🏆 |
| J | 多条庆祝逐条播放（弹窗 + 礼花，点「收下」出下一条），不合并；队列在应用层，切页不清；家长端不弹 |
| K | 成就默认适用全部孩子（无 per-child scope，列入后续可选） |
| L | 校验口径沿用积分项（rewardPoints 1..100000 等）；conditionValue 1..1,000,000 |
| M | 内存标记 `ChildAcct.Achievements` 为热权威，DB 水合兜底；settle 前后各 Flush 一次 |
| N | 非法 `kind` 入参返回 422 invalid_input（照家规，不用 400） |
| O | `hydrateChild`（恢复启用）一并重载达成标记；停用/恢复不影响已达成状态与进度 |
| P | 管理页"已达条件但未结算"显示 `·待结算` 后缀；管理 GET 保持无副作用 |
| Q | 孩子端各结算点都触发庆祝，收敛到共用 composable `useSettleAchievements` |
| R | 条件类型、目标积分项、目标物种创建后不可改（要换条件就新建）；名称 / N / 奖励 / 启停可改 |
| S | 成就名称 trim 后 1–30 字；创建时目标积分项须启用中 |
| T | 发奖前与 DB 标记对账一次：内存漏载只补内存、不发奖（自愈，杜绝幽灵奖励） |
| U | 收集类做成两个条件类型 `collection_adult` / `collection_adopted`，参数 = 物种 + N；N 上限取自目录 |
| V | 宠物页在领养揭晓关闭后、照料成功后各结算一次（有新达成时刷新余额） |
| W | 庆祝不做送达回执、不补播：只播结算当次新发的奖励 |
| X | 礼花手写 canvas 2D（形态见 D11：双侧礼炮、由小变大、飘落全屏），不引第三方库；不检查系统减少动态效果，一律播放（2026-12-10 用户决定） |
| Y | 管理接口随列表返回物种清单与总数，前端不重复维护目录 |
| Z | 领养抽取保底：未集齐前只在该孩子没领养过的格里按毛色档位 70 / 25 / 5 抽，集齐后恢复完全随机；性格不变（见 4.6、6.7） |
| AA | 领养面板加一行"没集齐时必出新格"的说明 |
| AB | 跨物种集齐做成两个新条件类型 `species_collection_adult` / `species_collection_adopted`（不扩展现有 `collection_*` 的 refSpecies 语义）：N = 图鉴完整的物种个数，上限 = 物种数；扩目录时上限自动跟随 |
| AC | 「领养宠物」做成独立的基础条件类型 `adopted_pets`（不扩展 `adult_pets` 的阶段语义，也不复用按格去重的 `collection_*`）：当前值 = 名下宠物只数，不看阶段、不去重、不分物种；N 上限 1,000,000，与另三种基础类型一致 |
| AD | 「领养宠物」不回改已应用的 0005，改由新迁移 `0006_adopted_pets.sql` 重建 `achievements` 表加进 CHECK（2026-12-11 用户更正：0005 已经应用）。编号取 0006 以保持序号连续，代价是记录过 2026-12-10 中间版 0006 的库会跳过它、需重建 |

## 评审采纳记录

### 二次复核（2026-12-09）

| # | 复核发现 | 处理 |
|---|---------|------|
| 1 | 结算伪代码在锁外读 `ChildAcct.Achievements`（Go map），并发下是数据竞争，会崩进程 | 改为"加锁拷贝 → 解锁查库 → 再加锁发奖"（6.4、§8.7） |
| 2 | 内存标记漏载而 DB 已有标记时，结算会入队一笔必然失败的奖励：孩子看到幽灵 toast，余额虚高直到重启，重启后按账单回退（孩子会觉得积分"丢了"） | 发奖前与 DB 标记对账，只补内存不发奖（决策 T） |
| 3 | 文档自相矛盾：§3 与决策 D 仍写"家长页面触发结算 / 四处触发"，与 D7 冲突 | 全文改为与 D7 一致 |
| 4 | 没规定结算与页面加载的先后：提示报 +N 分而余额 / 账单仍是旧值 | 明确"先结算后加载" |
| 5 | §9 称"重复 Apply 同 UUID 幂等，照 ops 既有测试口径"——仓库没有这种口径，重复 Apply 实际是被唯一约束拒绝 | 如实描述，并要求写"第二次 Apply 失败回滚"的测试（6.3、§9） |
| 6 | 只在 `onMounted` 触发：手机上页面留在后台再回来不会结算，而宠物的被动成长恰恰发生在这种时候 | 增加"回到前台"触发（决策 D） |
| 7 | 原稿"多条 toast 合并成一条" | 已被第二轮讨论推翻，改为逐条播放 + 礼花（D9、决策 J） |
| 8 | 🏆 行用 `text-warning`：浅色主题对比度约 3.6:1，低于 4.5:1，且与"正入账 = 绿"的现有约定不一致 | 沿用 `text-success`（决策 I） |
| 9 | 允许改条件类型，会让"已达成的孩子"挂在他从未满足的新条件上 | 条件类型不可改（决策 R） |
| 10 | "标题长度沿用现行规则"——积分项根本没有长度规则 | 明确 1–30 字（决策 S） |
| 11 | 开关切换未要求重置分页，无限滚动会拼接两种筛选的行 | 写明切换即清空重载（4.4） |
| 12 | 小项：Flush 的名称写反（是写后读屏障）、`deps.Flush` 可为 nil、积分项类成就对范围外孩子永远显示 0/N、外键在本项目未启用、家庭快照未加载时要返回空 | 逐条补正 |

### 第二轮讨论（2026-12-09，用户提出）

| # | 用户提出 | 处理 |
|---|---------|------|
| 1 | 想设"养完所有小鸡 / 小猫（多变种）"，原三种条件表达不了 | 新增两种图鉴收集条件：物种 + N，达标口径分「养到成年」「领养到即算」（D8、决策 U） |
| 2 | 达成时要喷礼花，多个成就同时达成要逐个体现 | 庆祝卡 + 手写礼花，应用级队列逐条播放，切页不清（D9、决策 J / X） |
| 3 | 如何保证已通知过的成就下次进入不重播 | 庆祝只由结算当次新发的奖励触发，浏览器不存"已看"状态；中断不补播（D10、决策 W） |
| 4 | （连带）"领养到即算"只在宠物页发生，原设计宠物页不触发结算 | 宠物页增加两个结算时机（决策 V） |

### 第三轮讨论（2026-12-09，用户提出）

| # | 用户提出 | 处理 |
|---|---------|------|
| 1 | 礼花：彩色碎片在屏幕中央偏上由小变大喷出、再自由落下 | 写入 D11 与 4.5 |
| 2 | 质疑"全部集齐代价大"的说法 | 格数是 3 / 15；"几百次"是随机重复导致的期望领养次数。已去掉评价性措辞，只陈述数字 |
| 3 | 领养时优先出现未领养的或领养数量少的 | 给出三种强度的推演数字，用户选"保底不重复"（D12、4.6、6.7、决策 Z） |

### 上手验收后修订（2026-12-10，用户反馈）

| # | 用户反馈 | 处理 |
|---|---------|------|
| 1 | 用孩子账号登录后没看到礼花 | 复现确认礼花有播放（服务端已发奖、真实页面截图可见），但原形态只有约 70 片 6–11px 的碎片、集中在屏幕上方约 1/4 高度、约 2 秒，桌面尺寸下不醒目、容易错过。用户选定改为**双侧礼炮**（D11、4.5、决策 X）。教训：礼花的验收必须看真实页面截图，不能用画布自身像素自证 |
| 2 | 达成成就的通知不要用 toast，不明显 | 改为带确认按钮的弹窗：成就名称（中号字）、得分（单独一行大号粗体）、达成条件说明；点了「收下」才出下一条（D5、D9、4.5、决策 J）。结算响应的 `newlyAchieved` 为此多带 `summary`（§6.6） |
| 3 | 添加成就时「数值」输入框没有和其他输入框水平对齐 | 原因：数值列在输入框下方多了一行「最多 N」，整行是底部对齐，这列更高就把整列顶上去。上限提示挪进标签行（`数值（种） 最多 3`），添加表单与编辑弹窗同步修正；无头浏览器实测各输入框上下沿一致 |
| 4 | 想设置一个成就「集齐多个物种」，当前只能按物种各建一个 | 新增跨物种条件类型 `species_collection_adult` / `species_collection_adopted`（D13、4.1、4.2、§7、决策 AB）；类型直接并入未上线的 0005，不新增迁移 |
| 5 | 点「预览庆祝效果」有弹窗但没礼花，点「收下」也没有 | 根因：Windows「动画效果」关闭，Chrome 报告 `prefers-reduced-motion: reduce`，礼花按原设计跳过（弹窗正常）。用户决定礼花一律播放，`confetti.ts` 去掉该检查（D11、4.5、决策 X） |

### 上手验收后修订（2026-12-11，用户提出）

| # | 用户反馈 | 处理 |
|---|---------|------|
| 1 | 想设「领养了 N 只宠物（数量不分物种变体）」的成就：现有类型里「集齐图鉴（领养到即算）」按「品种·毛色」去重且绑定单一物种，「成年宠物」只数已成年的，都表达不了 | 新增基础条件类型 `adopted_pets`（D14、4.1、4.2、§7、决策 AC）；类型直接并入未上线的 0005，不新增迁移（迁移方式已被同日 #2 取代） |
| 2 | 「需要有新的 migration，0005 已经应用」 | 0005 恢复成已应用的文本（七种类型）；新增 `0006_adopted_pets.sql` 重建 `achievements` 表把 `adopted_pets` 加进 CHECK（§6.2、§7、§9、决策 AD）。记录过 2026-12-10 中间版 0006 的库会跳过它，需重建 |
