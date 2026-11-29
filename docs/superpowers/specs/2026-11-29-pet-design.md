# 好习惯 · 宠物养成 · 设计文档

- 日期：2026-11-29
- 状态：**建造者定案**（用户授权：「给小学、初中、高中的孩子玩，激励它们赚积分、消费积分，剩下的你看着办」）
- 评审：独立 builder check 已完成（见文末「评审采纳记录」）

## 0. 已由用户拍板的决策

| 决策点 | 结论 |
|---|---|
| 目标用户 | 小学 / 初中 / 高中的孩子（孩子端玩，家长端只做定价） |
| 目的 | 激励孩子**赚积分、消费积分**：宠物是继转盘之后的第二个长期积分去向 |
| 物种 | 小鸡、小鸭各一种；小猫、小狗**多品种，领养时随机抽** |
| 数量 | **一次只能养一只**（一种小动物） |
| 玩法 | 用积分投喂（**成长过程可见**）、洗澡、生病治疗；其余由建造者补充 |
| 随机特征（2026-11-29 追加） | **同一品种可再次领养，但带随机毛色与随机性格**——"颜色不同、性格不同之类的"，用于提升可玩性、激发再开一只的乐趣 |

其余全部为建造者裁量，已在 §15 逐条列出，审阅时可否决。

## 1. 意图

转盘抽奖是即时满足：花 5 分、转 4 秒、拿一颗糖。它让孩子愿意攒分，但攒和花之间没有"持续"——抽完就结束了。宠物补上这一段：领养要攒一阵子，养大要**每天回来看一眼**，看一眼就需要积分，需要积分就得去做积分项上的事。对初中、高中的孩子，"把图鉴集齐"是比一颗糖更长线的目标；而**每次领养都抽出不同的毛色和性格**，让"再开一只"本身就有开盲盒的期待——哪怕是小鸡，下一次也可能是雪白的。

对系统而言，宠物是转盘之外第二个积分出口，并且把"每天打开 app"变成一种习惯，而不是抽完就走。

## 2. 目标 / 非目标 / 反目标

**目标**
1. 孩子用积分领养一只宠物（鸡 / 鸭 / 猫 / 狗；猫狗品种随机），一次只养一只，给它取名字；**每只带随机毛色（含稀有度）与随机性格**，同品种再领也不重样。
2. 用积分**投喂**、**洗澡**、**治疗**；宠物有饱食度、清洁度、健康三项状态，随时间**自然衰减**， neglected（饿 / 脏持续一段时间）会**生病**，生病要花钱治。
3. **成长可见**：照料与时间都会累积成长值，宠物经历幼崽 → 少年 → 成年三个阶段，外形随阶段变化。
4. 养大后可送去「宠物乐园」，然后领养下一只；养过的宠物进**图鉴 / 纪念册**，未抽到的品种显示为剪影。
5. 宠物上的每一笔积分支出都进积分账单（独立类型 `pet`），账单余额链不变量不受影响。
6. 家长端可调四项价格（领养 / 投喂 / 洗澡 / 治疗）；总览能看到每个孩子的宠物。
7. 桌面与手机都可用；深浅主题；全中文。

**非目标**
- 宠物死亡、逃跑、永久损失（见反目标）。
- 宠物配饰 / 衣服 / 家园装饰、多宠物同养、宠物间互动、成就系统、每日任务、推送提醒。
- 家长代替孩子照料；家长停用 / 开启宠物功能的总开关。
- 宠物图片上传、外部素材、任何运行时第三方依赖。
- 服务端定时任务 / 推送（状态**惰性计算**，见 §6）。

**反目标（做了就算失败）**
- **宠物会死或被永久弄丢**：这是激励功能，惩罚只能到"生病要花钱治"为止。
- 积分可透支；跨家庭数据可见；引入外部中间件 / CGO / 前端运行时依赖。
- 破坏账单不变量：`balance_after[i] = balance_after[i-1] + delta[i]`（按 id 序）与 `users.balance = SUM(ledger)`。
- 用 emoji 当宠物形象：成长阶段与脏 / 饿 / 病无法表达，必须用可参数化的矢量形象。

## 3. 角色

- **child**：领养、取名 / 改名、投喂、洗澡、治疗、送去乐园；全部只能操作自己的宠物。
- **parent**：设定四项价格；在总览查看每个孩子的宠物（只读）。家长不能替孩子照料（与"家长不代抽"一致）。

## 4. 产品行为

### 4.1 物种、品种、毛色与性格（服务端目录为准，`internal/pets/catalog.go`）

**物种与品种**：孩子领养时**选物种**；猫 / 狗的品种由服务端 `crypto/rand` **等概率**抽取。

| key | 名 | 品种（key → 名） |
|---|---|---|
| `chicken` | 小鸡 | `yellow` 小黄鸡 |
| `duck` | 小鸭 | `yellow` 小黄鸭 |
| `cat` | 小猫 | `orange` 橘猫 · `tabby` 狸花猫 · `ragdoll` 布偶猫 · `british` 英短蓝猫 · `calico` 三花猫 |
| `dog` | 小狗 | `shiba` 柴犬 · `corgi` 柯基 · `golden` 金毛 · `husky` 哈士奇 · `poodle` 泰迪 |

**毛色（每个品种 3 种，带稀有度；领养时按权重抽取，与品种独立）**

| 稀有度 | key | 权重 | 揭晓特效 |
|---|---|---|---|
| 普通 | `common` | 70% | 爱心 |
| 稀有 | `rare` | 25% | 星星 |
| 超稀有 | `ultra` | 5% | 彩虹闪光 + 「✨ 超稀有 ✨」横幅 |

| 品种 | 普通 | 稀有 | 超稀有 |
|---|---|---|---|
| 小黄鸡 | 小黄 | 雪白 | 褐冠 |
| 小黄鸭 | 鹅黄 | 纯白 | 麻灰 |
| 橘猫 | 橘色 | 奶油 | 焦糖 |
| 狸花猫 | 标准狸花 | 银狸花 | 金狸花 |
| 布偶猫 | 海豹重点 | 蓝重点 | 火焰重点 |
| 英短蓝猫 | 蓝猫 | 银渐层 | 乳色 |
| 三花猫 | 三花 | 玳瑁 | 蓝乳三花 |
| 柴犬 | 赤柴 | 黑柴 | 白柴 |
| 柯基 | 红白 | 三色 | 貂色 |
| 金毛 | 金黄 | 奶油 | 枫叶红 |
| 哈士奇 | 黑白 | 灰白 | 纯白 |
| 泰迪 | 棕色 | 灰色 | 香槟 |

**性格（6 种，等概率；每种恰好改一个数值参数，只有好处、没有坏处——不会抽到"废宠"）**

| key | 名 | 效果（默认值） | 给孩子看的一句话 |
|---|---|---|---|
| `glutton` | 贪吃 | 投喂 +60 饱食（40） | 吃得多，一顿顶两顿 |
| `lively` | 活泼 | 被动成长每 90 分钟 +1（120 分钟） | 自己也会长，养大更快 |
| `tidy` | 爱干净 | 清洁度 96 小时才降到 0（72） | 不容易脏，少洗澡 |
| `tough` | 皮实 | 生病宽限 24 小时（12） | 更能扛，不容易病 |
| `clingy` | 粘人 | 投喂 / 洗澡 / 治疗各额外 +2 成长（0） | 多陪它，它长得更快 |
| `calm` | 淡定 | 饱食度 64 小时才降到 0（48） | 不慌不忙，不容易饿 |

- 品种、毛色、性格都在领养那一刻由服务端抽定并**永久记录**（`pets.breed / variant / personality`），进纪念册；改名不改它们。
- 前端只按 `species` / `breed` / `variant` key 画形象（`web/src/components/pet/catalog.ts`），显示名一律取服务端响应，避免两边文案漂移。
- 性格决定台词风格（§5）：贪吃念叨吃的、活泼想玩、粘人想陪……状态台词（饿 / 脏 / 病）优先级更高。

### 4.2 三项状态与时间规则（全部惰性计算，§6）

| 状态 | 范围 | 随时间（默认值；性格可改其一） | 恢复手段 |
|---|---|---|---|
| 饱食度 `satiety` | 0–100 | 48 小时从 100 降到 0（`calm` 64h） | 投喂 +40（上限 100；`glutton` +60） |
| 清洁度 `cleanliness` | 0–100 | 72 小时从 100 降到 0（`tidy` 96h） | 洗澡 → 100 |
| 生病 `sick` | 是 / 否 | 饱食度或清洁度**触及 0 之后再过 12 小时**即生病（确定性，无随机；`tough` 24h） | 治疗 |

- **生病只会由"持续忽视"触发**，且触发前界面上一定早已出现警告。警告阈值（与 `mood` 一样由服务端判定并随响应下发，前端不自行推导）：

  | 级别 | 饱食度 | 清洁度 | 表现 |
  |---|---|---|---|
  | 0 正常 | ≥ 40 | ≥ 40 | 开心 |
  | 1 警告（`hunger`/`dirt` = 1） | 39–15 | 39–15 | 饿 / 脏：半闭眼 + 台词、身上污渍；首页状态点亮黄点 |
  | 2 严重（= 2） | < 15 | < 15 | 饿扁 / 脏兮兮：更强的叠加（「咕噜…」气泡、异味波纹） |

  - `mood` 优先级：`sick` > `hungry`（饱食 < 40）> `dirty`（清洁 < 40）> `happy`。
  - 正常时钟下，从出现 1 级警告到生病至少 **31 小时**（饿：19.2h 到 0 + 12h 宽限；脏：40.8h）。
  - **时钟例外（如实声明）**：服务器时钟被大幅**向前**校准时，衰减会被"压缩"，可能跳过警告直接生病——服务端无法区分真实时间流逝与时钟跳变，孩子治疗即可；时钟**向后**校准（锚点落在未来）期间宠物冻结（`elapsed = 0`），不衰减、不生病，直到时钟追上锚点。两者都不做钳制：钳制解决不了问题，只会让状态更难推理。
- 生病期间投喂 / 洗澡照常可用（治本），但**只有治疗能解除生病**；治疗时若饱食度仍为 0，12 小时后会再次生病（自然的后果）。
- 领养初始：饱食度 80、清洁度 80、成长 0、未生病——第二天回来看它饿了但没事，两天不管才会生病。

### 4.3 成长（成长值 0–180）

| 来源 | 成长值 |
|---|---|
| 投喂一次 | +4 |
| 洗澡一次 | +3 |
| 治疗一次 | +2 |
| 时间流逝（未生病时） | 每 2 小时 +1（惰性结算；`lively` 每 90 分钟） |
| 生病期间 | **停止** |

- `clingy` 性格：上表三种照料各**额外 +2**。

| 阶段 `stage` | 成长值 | 名 |
|---|---|---|
| 0 | 0–59 | 幼崽 |
| 1 | 60–179 | 少年 |
| 2 | 180 | 成年（封顶，不再累积） |

- 勤快的孩子约 7–10 天养到成年；只保证不饿不死约 15 天。阶段变化时孩子端弹庆祝提示。
- 外形随阶段变化：幼崽头大身小，成年身体拉长、特征（鸡冠、尾羽、耳朵）更明显。

### 4.4 动作与前置条件（全部在孩子的 `child.mu` 内原子完成：校验 → 扣分 → 改状态 → 入队）

| 动作 | 默认价 | 前置条件（否则 409） | 效果 |
|---|---|---|---|
| 领养 `adopt` | 30 | 当前无宠物（`pet_exists`）；余额够；物种合法；名字合法 | 建档；猫狗抽品种；**按权重抽毛色（70/25/5）、等概率抽性格** |
| 投喂 `feed` | 3 | 有宠物（`no_pet`）；饱食度 ≤ 60（`already_full`）；余额够 | 饱食 +40（`glutton` +60）、成长 +4（`clingy` +2） |
| 洗澡 `bath` | 2 | 有宠物；清洁度 ≤ 60（`already_clean`）；余额够 | 清洁 = 100、成长 +3（`clingy` +2） |
| 治疗 `treat` | 5 | 有宠物；正在生病（`not_sick`）；余额够 | 解除生病、成长 +2（`clingy` +2） |
| 改名 `rename` | 免费 | 有宠物；名字合法 | 无账单行 |
| 送去乐园 `release` | 免费 | 有宠物 | 宠物归档进图鉴；可领养下一只；无账单行 |

- 投喂 / 洗澡的上限条件（≤ 60 才能做）防止"花钱刷成长"：吃饱了就是吃不下了。
- 名字：去首尾空白后 **1–8 个字符**（按 Unicode 码点计），不允许控制字符。
- 每孩子宠物动作限频 30 次 / 分钟：与抽奖限流器**同类型、独立实例**（投喂不占抽奖额度）。防连点。
- **页面新鲜度**：前端不做客户端衰减插值（避免把 `Derive` 的常量复制到 TS）。宠物页在 `visibilitychange`（回到可见）与窗口重新获得焦点时重新 `GET /api/pet`；按钮可用性以最近一次快照为准，服务端 409 时 toast 并重取（与转盘页一致）。
- 「送去乐园」任何阶段都可以做（领养费本身就是换一只的成本）；前端二次确认。纪念册记录它到达的阶段。

### 4.5 账单

- 领养 / 投喂 / 洗澡 / 治疗各写一条 `kind='pet'` 账单行：`delta = -价格`、`pet_action`、`note = 宠物当时的名字`、`user_agent = 孩子设备`（账单上的"设备"列因此显示孩子用的手机 / 电脑）。
- 改名 / 送去乐园不产生账单行。
- 账单行展示：图标 🐾，文案「领养宠物 · 小白」「投喂 · 小白」「洗澡 · 小白」「治疗 · 小白」，负分颜色与抽奖 / 手动调整一致。

### 4.6 图鉴与纪念册

- **图鉴按「品种 × 毛色」收集（12 品种 × 3 毛色 = 36 格）**，按品种分行、每行三个毛色槽：该孩子养过（含正在养）的毛色显示形象与毛色名，否则显示暗色剪影与「???」；超稀有槽带 ✨ 角标。每个毛色记录该孩子所有个体到达过的**最高阶段**（`bestStage`）：养到过成年的加「养到成年」小标记——这是"任何阶段都可送走"之下保留"养大"动力的方式（2026-11-29 用户确认此规则）。
- **纪念册**：已送去乐园的宠物，按送走时间倒序：名字、物种（品种 · 毛色 · 稀有度）、性格、到达阶段、一共养了几天。

### 4.7 家长端

- 「奖品与定价」页新增「宠物定价」区：领养 / 投喂 / 洗澡 / 治疗四个输入框，各 1–999，保存即生效（内存快照整体替换）。
- 总览每个孩子卡增加一行：宠物小图 + 「小白 · 少年」，或「还没领养宠物」。

## 5. 界面清单

**孩子端 `/kid/pet`（新增底部 Tab「宠物」，四格）**

- **无宠物**：顶部积分行；四张物种卡（形象 + 名 + 领养价；猫狗卡标「随机品种」并列出可能抽到的品种名；所有卡都标「随机毛色 · 随机性格」），余额不够的卡片置灰。点卡 → 取名弹窗 → 纸箱摇动约 1.2 秒 → 打开揭晓：形象 + 「是 {品种名} · {毛色名}！」，按稀有度出特效（爱心 / 星星 / 彩虹闪光 + 「✨ 超稀有 ✨」）→ 再展示性格卡「{性格名}：{一句话}」。
- **有宠物**：
  - 顶部积分行（与转盘页同款，扣分时飘出 −N）。
  - 舞台：暖色渐变纸面 + 草地弧线，宠物形象居中（约 220px，按 `breed + variant` 配色），上方气泡显示状态台词；**点一下宠物**有随机回应 + 爱心（纯前端，不请求服务端）。
  - 名字 + 阶段（「小白 · 少年」）+ 品种小字（「赤柴 · 稀有」）；名字旁可改名；**性格胶囊**「活泼 · 自己也会长」。
  - 三条进度条：饱食、清洁、成长（成长条标出三个阶段刻度）。生病时舞台上方出现醒目的「生病了」提示条。
  - 动作区：投喂 / 洗澡 / 治疗 三个大按钮（显示价格；前置条件不满足时禁用并在下方说明，如「吃饱啦」）。
  - 底部小按钮：「图鉴」「送去宠物乐园」。
- **状态台词**（按优先级：生病 > 饿 > 脏 > 开心），带物种口癖（鸡「叽叽」、鸭「嘎嘎」、猫「喵～」、狗「汪汪」）与**性格风格**（贪吃念叨吃的、活泼想玩、爱干净在意毛、皮实不怕、粘人想陪、淡定慢悠悠）。
- **首页**：余额卡下方增加宠物卡——有宠物：小图 + 名字阶段 + 状态点（饿 / 脏 / 病）→ 点进宠物页；无宠物：四只小形象 + 「领养一只宠物吧 · 30 分」。
- **成长里程碑**：任一动作响应里阶段提升 → toast「🎉 小白 长成少年啦！」+ 形象爱心动画。

**家长端**：奖品页加宠物定价区；总览孩子卡加宠物行；账单行识别 `pet` 类型。

**形象（`PetSprite.vue`，内联 SVG）**：扁平圆角风格，四个物种共用"头 + 身 + 眼 + 腮红"骨架，按品种换耳形 / 尾形 / 花纹，按 `breed + variant` 换配色（每品种三套调色板：体色 / 肚色 / 花纹色 / 耳内色），按阶段改头身比。状态叠加：脏 → 身上污渍块（很脏再加异味波纹）；饿 → 半闭眼 + 「咕噜…」气泡；病 → 眼睛变"><"、汗滴、整体降饱和；开心 / 被点 → "^^" 眼 + 飘爱心。待机呼吸、眨眼为 CSS 动画，受 `prefers-reduced-motion` 压制（全局已有）。

## 6. 架构

### 6.1 状态模型：锚点 + 惰性推导

宠物行只存**锚点**：`growth, satiety, cleanliness, sick, anchor_at`（品种 / 毛色 / 性格为固定属性）。任意时刻 `t` 的状态由纯函数 `pets.Derive(state, t)` 推导（`internal/pets`，无 IO，全部单测）；衰减速度、投喂量、被动成长间隔、生病宽限、照料加成来自**性格档案** `Profile`（默认值 + 性格覆盖其一）：

```
elapsed      = max(0, t - anchor_at)
satiety(t)   = max(0, satiety - elapsed*100/SatietyDecayMs)      // 默认 48h；整除向下取整
clean(t)     = max(0, cleanliness - elapsed*100/CleanDecayMs)    // 默认 72h
tz_s         = anchor_at + satiety*SatietyDecayMs/100            // 饱食触 0 的时刻
tz_c         = anchor_at + cleanliness*CleanDecayMs/100          // 清洁触 0 的时刻
T            = min(tz_s, tz_c) + SickGraceMs                      // 生病时刻，默认 12h
sick(t)      = sick || (anchor_at < T <= t)
healthyMs    = sick ? 0 : sick(t) ? T - anchor_at : elapsed
growth(t)    = min(180, growth + healthyMs/PassiveMs)             // PassiveMs 默认 2h
stage        = growth(t) >= 180 ? 2 : growth(t) >= 60 ? 1 : 0
hunger       = satiety(t) < 15 ? 2 : satiety(t) < 40 ? 1 : 0     // dirt 同理按 clean(t)
mood         = sick ? "sick" : hunger>0 ? "hungry" : dirt>0 ? "dirty" : "happy"
```

- **读不写库**：`GET /api/pet` 纯计算。**动作即重锚**：每个动作在 `child.mu` 内先 `Derive(now)`，校验、扣分、应用效果，然后把推导值 + 效果写回为新的锚点（`anchor_at = now`），再入队落盘。
- **生病为何能惰性**：触发时刻 `T` 只依赖锚点；任何动作发生时一定会先 `Derive`，所以 `T ≤ now` 的触发一定会在那次动作被物化进 `sick` 列；只有治疗能把它清零。读取时的 `sick(t)` 是"列里的 sick ∨ 锚点之后新触发的"。
- 时钟倒退（`t < anchor_at`）：`elapsed = 0`，不会出现负衰减或误判生病。
- 无后台协程、无定时器、无服务端推送。

### 6.2 内存态（`internal/store`）

- `ChildAcct` 新增 `Pet *pets.State`（nil = 当前无宠物）。与 `PendingUUID` 同级：**在 `child.mu` 内读写**。
- `FamilyConfig` 新增 `PetAdoptCost / PetFeedCost / PetBathCost / PetTreatCost`，随家庭快照整体替换（与转盘定价同机制）。
- `LoadAll` 新增：加载所有 `released_at IS NULL` 的宠物到对应孩子（active 孩子）。

### 6.3 落盘：`ledger.PetOp`（走组提交队列，**不得**同步写）

- 所有宠物写入（含改名 / 送去乐园）都经 `Enqueue` 进同一条 FIFO 队列：同一孩子的账单行因此保持入队顺序，`balance_after` 链不会乱序。**禁止**对宠物用同步 `WithTx` 写账单。
- `PetOp.Apply(tx)`：`adopt` → `INSERT pets`；其余 → `UPDATE pets SET name, growth, satiety, cleanliness, sick, anchor_at, released_at WHERE uuid=?`；若 `Delta != 0` → `INSERT ledger(kind='pet', pet_action, note=名字)`；最后 `setBalance`。
- **`UPDATE` 影响行数 ≠ 1 必须返回错误**（与 `setBalance` 同款严格）。这样当早先的 `adopt` 算子被写协程的失败隔离路径丢掉后，后续同一宠物的算子全部失败、全部被丢弃——不会出现"扣了分、写了账单、却没有宠物"的账实不符；重启后从 DB 重建，孩子的积分回到领养前（与 `kill -9` 丢失窗口同一语义：操作回退，而不是单边扣费）。`release` 被丢 + 后续 `adopt` 撞部分唯一索引 → 该 `adopt` 整体失败（账单行也不写），同样自洽。内存态在重启前可能领先 DB，这是现有架构已声明的性质。
- 宠物以 `uuid` 为主标识（INSERT 时即可知，后续 UPDATE 不依赖自增 id）。

### 6.4 迁移 `0004_pets.sql`

1. `families` 加四列价格（`ALTER TABLE ... ADD COLUMN ... NOT NULL DEFAULT`）。
2. 建 `pets` 表 + **部分唯一索引** `(child_id) WHERE released_at IS NULL`（数据库层兜底"一次一只"）。
3. **重建 `ledger`**：SQLite 不能改 CHECK，需新建 `ledger_new`（`kind IN ('earn','draw','adjust','pet')`，新增 `pet_action TEXT NOT NULL DEFAULT ''`，保留 `user_agent`）→ `INSERT ... SELECT` 全量复制 → `DROP TABLE ledger` → `RENAME` → 重建两个索引。自增 id 原样复制，`sqlite_sequence` 随之推进，游标分页 `before=<id>` 不受影响。迁移在 `WithTx` 内，失败整体回滚。
   - 迁移测试要覆盖：按 0003 列清单铺旧行 → 升级 → 旧行 id/uuid/user_agent 原样、`kind='pet'` 可写、`pet_action` 默认 `''`、新插入 id 继续递增。

### 6.5 HTTP（`internal/httpapi/pet_handlers.go`，`petService` 仿 `drawService`）

| 方法 | 路径 | 角色 | 说明 |
|---|---|---|---|
| GET | `/api/pet` | child | **轻量**：当前宠物视图 + 余额 + 价格；无宠物时 `pet: null`。首页宠物卡与宠物页共用 |
| GET | `/api/pet/collection` | child | 图鉴（含 `discovered` / `bestStage`）+ 纪念册；图鉴弹窗与送走后调用 |
| POST | `/api/pet/adopt` | child | `{species, name}` → 新宠物视图 + entry |
| POST | `/api/pet/feed` `/bath` `/treat` | child | 无 body → 更新后视图 + entry |
| PATCH | `/api/pet` | child | `{name}` 改名 → `{pet}` |
| POST | `/api/pet/release` | child | 无 body → 先 `Flush` 屏障再响应 `{pet: null, balance}`（前端随后重取 collection，确保看到刚入队的归档） |
| GET / PUT | `/api/pet-config` | parent | `{adopt, feed, bath, treat}`，各 1–999；PUT 后 `reloadFamily` |
| GET | `/api/overview` | parent | 每个孩子增加 `pet: {name, species, breed, variant, variantName, rarity, personalityName, stage, stageName, sick} \| null` |
| GET | `/api/ledger` | 双角色 | 行增加 `petAction` |

- 错误码：`pet_exists` `no_pet` `already_full` `already_clean` `not_sick` `invalid_name` `bad_species` `invalid_cost`，复用 `insufficient_points` `rate_limited`。
- 纪念册与图鉴 discovered / bestStage 从 ReadDB 查（`pets WHERE child_id=?`，含已归档；bestStage 由 growth 换算，正在养的那只取推导后的当前值）。`GET /api/pet` 不做 Flush：动作响应自带完整新状态，前端不必立刻重读；15ms 级滞后与账单页一致。

### 6.6 响应形状

```jsonc
// PetView（阈值判定全部在服务端；前端只按 hunger/dirt 级别叠加外观）
{ "uuid", "species", "speciesName", "breed", "breedName",
  "variant", "variantName", "rarity": 0,           // rarity 0 普通 / 1 稀有 / 2 超稀有
  "personality", "personalityName", "personalityDesc",
  "name", "growth", "growthMax": 180, "stage", "stageName",
  "satiety", "cleanliness", "sick",
  "hunger": 0, "dirt": 0,            // 0 正常 / 1 警告(<40) / 2 严重(<15)
  "mood": "sick|hungry|dirty|happy", // 优先级 sick > hungry > dirty > happy
  "adoptedAt" }

// GET /api/pet
{ "pet": PetView | null, "balance", "prices": { "adopt", "feed", "bath", "treat" } }

// GET /api/pet/collection
{ "catalog": [ { "key": "cat", "name": "小猫",
                 "breeds": [ { "key": "shiba", "name": "柴犬",
                               "variants": [ { "key": "common", "name": "赤柴", "rarity": 0,
                                               "discovered": true, "bestStage": 2 } ] } ] } ],
  "album": [ { "uuid", "name", "species", "speciesName", "breed", "breedName",
               "variant", "variantName", "rarity", "personality", "personalityName",
               "growth", "stage", "stageName", "adoptedAt", "releasedAt" } ] }

// POST /api/pet/{adopt,feed,bath,treat}
{ "pet": PetView, "balance", "entry": { "delta", "balanceAfter", "kind": "pet" } }

// PATCH /api/pet            → { "pet": PetView }
// POST /api/pet/release     → { "pet": null, "balance" }
```

## 7. 数据模型（`0004_pets.sql`，DDL 摘要）

```sql
ALTER TABLE families ADD COLUMN pet_adopt_cost INTEGER NOT NULL DEFAULT 30;
ALTER TABLE families ADD COLUMN pet_feed_cost  INTEGER NOT NULL DEFAULT 3;
ALTER TABLE families ADD COLUMN pet_bath_cost  INTEGER NOT NULL DEFAULT 2;
ALTER TABLE families ADD COLUMN pet_treat_cost INTEGER NOT NULL DEFAULT 5;

CREATE TABLE pets (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  uuid TEXT NOT NULL UNIQUE,
  family_id INTEGER NOT NULL REFERENCES families(id),
  child_id INTEGER NOT NULL REFERENCES users(id),
  species TEXT NOT NULL CHECK (species IN ('chicken','duck','cat','dog')),
  breed TEXT NOT NULL,
  variant TEXT NOT NULL,                  -- 毛色 key：common / rare / ultra
  personality TEXT NOT NULL,              -- 性格 key（§4.1 六种）
  name TEXT NOT NULL,
  growth INTEGER NOT NULL DEFAULT 0,       -- 锚点时刻的成长值
  satiety INTEGER NOT NULL DEFAULT 80,     -- 锚点时刻的饱食度 0–100
  cleanliness INTEGER NOT NULL DEFAULT 80, -- 锚点时刻的清洁度 0–100
  sick INTEGER NOT NULL DEFAULT 0,         -- 锚点时刻已物化的生病态
  anchor_at INTEGER NOT NULL,              -- 上述数值的锚点（Unix 毫秒）
  adopted_at INTEGER NOT NULL,
  released_at INTEGER,                     -- 非 NULL = 已送去宠物乐园
  created_at INTEGER NOT NULL
);
CREATE UNIQUE INDEX idx_pets_current ON pets(child_id) WHERE released_at IS NULL;
CREATE INDEX idx_pets_child ON pets(child_id, id);

-- ledger 重建（见 §6.4）：kind 增加 'pet'；新增 pet_action TEXT NOT NULL DEFAULT ''；其余列与索引原样。
```

## 8. 一致性与不变量

**新增不变量（测试覆盖）**
1. 每个孩子 `released_at IS NULL` 的宠物至多一行（部分唯一索引 + 内存 `Pet` 单指针）。
2. 每条 `kind='pet'` 账单行对应一次成功的领养 / 投喂 / 洗澡 / 治疗，`delta = -当时价格`。
3. 原有四条不变量（余额链、`users.balance = SUM`、余额 ≥ 0、completed draw 恰一条账单）继续成立——宠物算子与 DrawOp 同构。
4. `Derive` 对时间单调：饱食 / 清洁非增、成长非减；`t = anchor_at` 时推导值等于锚点值。

**丢失窗口**：与现有架构一致——`kill -9` 最多丢一个组提交窗口内已返回的操作（含刚花的积分和刚做的照料），重启以 DB 为准。宠物动作频率低，可接受；文档如实声明。

## 9. 测试策略

- **`internal/pets`（纯函数）**：衰减取整与 0 下限；时钟倒退；生病窗口边界（`T-1ms` 未病 / `T` 病）；锚点已 0 时的 `T = anchor+12h`；生病期间被动成长停止、窗口内中途生病的 `healthyMs = T - anchor`；成长封顶 180 与阶段切换点；`hunger` / `dirt` / `mood` 阈值。**性格档案**：六种各恰好覆盖一个参数、其余等于默认；每种性格至少一条 `Derive` 断言证明其效果（如 `calm` 64h 后饱食才归零、`tough` 24h 宽限、`lively` 90 分钟 +1）。**目录**：每物种 ≥ 1 品种、鸡鸭恰 1、猫狗 ≥ 2；每品种恰 3 个毛色且稀有度恰为 0/1/2；6 种性格；所有 key 唯一。**抽取**：`DrawVariant` 10 000 次的超稀有占比在 5% ± 1.5%；`DrawBreed` / `DrawPersonality` 每种都出现。名字校验（空白 / 9 字 / 控制字符 / emoji 码点计 1）。
- **`internal/ledger`**：`PetOp` adopt 插入与 UPDATE 路径；账单行 `kind/pet_action/note/user_agent`；改名 / 送去乐园不写账单行；**UPDATE 影响 0 行必须返回错误**（§6.3）。
- **`internal/db`**：迁移计数 3 → 4（改既有三处断言）；新增"旧行存活重建"测试（§6.4，含自增 id 继续递增）；**部分唯一索引**：同一孩子两只未归档宠物 → 约束错误，归档一只后可再插入。另用仓库根目录的真实 `good-habit.db` 副本跑一次升级冒烟（手工，不入库）。注意 `app.go` 实际是先 `db.Open` 再 `Migrate`（与原设计 §6.7 的描述不同），测试不要假设读池在迁移之后才打开。
- **`internal/store`**：`LoadAll` 恢复 `Pet` 与四项价格。
- **`internal/httpapi` / `internal/app` 旅程**：无宠物 GET → 领养鸡（扣分、账单 `pet`；响应的 `breed`/`variant`/`personality` 均在目录内）→ 再领养 409 `pet_exists` → 投喂 → 再投喂 409 `already_full` → 洗澡 409 `already_clean` → 治疗 409 `not_sick` → 改名 → 送去乐园 → GET collection：图鉴按品种 × 毛色 discovered/bestStage 正确、纪念册 1 条含毛色与性格 → 领养猫品种 ∈ 目录 → `Shutdown` 后 `New` 重启 GET 仍在；家长 `PUT /api/pet-config` 校验与生效；总览含 `pet`；账单 GET 含 `petAction`；余额链与 SUM 不变量全程断言。
- **真实生病路径（端到端）**：领养后在测试里把内存锚点回拨 60h（持 `child.mu` 改 `Pet.AnchorAt`）→ GET 显示 `sick`、`hunger=2` → 投喂**不**解除生病 → 治疗解除、成长 +2、账单一行 → 再把锚点回拨 12h+（饱食仍 0）→ 再次生病。
- **算子丢弃自洽**：`PetOp` 对不存在的 uuid 返回错误；用真实 `writer` 注入一个必失败算子后跟一个 feed 算子 → Flush 后 ledger 无 feed 行、`users.balance` 未扣。
- **混合并发**：同一孩子上 earn / draw / pet 动作并发（`-race` 在 Linux/CI 跑，Windows 本地不带 race 也跑）→ Flush 后账单链自洽、`SUM = users.balance = 内存余额`、宠物状态锚点单调前进。
- **前端**：`cd web && npm run build`（vue-tsc + vite）；用 `.superpowers/verify` 套件在浏览器里走一遍领养 → 照料 → 图鉴 → 送去乐园，并截图核对四个物种 × 三个阶段 × 脏 / 饿 / 病的形象（饿 / 病状态用直接改验证库 `anchor_at` 再重启的方式模拟）。

## 10. 文档

- README「功能一览」加宠物一条；「目录结构」加 `pets/`。
- 本设计文档入库；实施计划 `docs/superpowers/plans/2026-11-29-pet.md`。

## 11. 后续可选（本次不做，留给用户决定）

配饰 / 衣服（第二个积分去向 + 个性化）、随机**花纹标记**（在毛色之上再叠一层：白袜子、星形斑等）、每日「陪玩」（低成本日常仪式）、宠物技能 / 小游戏、成就与称号、多孩子宠物互访、家长"奖励零食"道具。每一项都能在现有锚点模型上增量叠加。

## 16. 增补（2026-11-30）：Rive 动画化（用户决定，取代手绘 SVG 形象）

用户决定：宠物形象与动画改用 **Rive** 实现——生病 / 饥饿 / 开心 / 睡觉等状态动画、**至少 5 个成长阶段**、每个物种**不同的生活环境**、四种物种画风一致；画稿由子 agent **手写 RML**（Rive CLI 免费本地构建，不用 `rive illustrate`、不消耗 Rive 账号额度）。取代 §5 的手绘 SVG 形象方案；`PetSprite.vue` 的 props 契约保留（调用方不变），内部换成 Rive 渲染。

**16.1 成长阶段：3 → 5**

| 阶段 `stage` | 成长值 | 名 |
|---|---|---|
| 0 | 0–35 | 幼崽 |
| 1 | 36–71 | 幼年 |
| 2 | 72–119 | 少年 |
| 3 | 120–167 | 青年 |
| 4 | 168–180 | 成年（168 即视为成年；180 封顶不变） |

- 影响：`pets.StageOf`（阈值 36/72/120/168）、阶段名、图鉴「养到成年」= `bestStage ≥ 4`、进度条刻度、`growth_max` 不变（180）。已存数据的 growth 值无需迁移（阈值是纯函数）。
- 勤快的孩子约 9–12 天成年（每 2h +1 被动 + 照料加成，节奏与原 3 阶段相近）。

**16.2 状态动画（Rive 状态机，输入由前端驱动）**

每个物种一个 `.riv`，内含状态机 `pet`，输入：`stage`（number 0–4）、`mood`（number 0=开心 1=饿 2=脏 3=病）、`sleep`（boolean）、`pet`（trigger，点一下的反应）、`act`（trigger，投喂/洗澡/治疗的即时反应）。动画集：idle 呼吸循环 ×5 阶段、eat / bath / treat 短动画、happy 跳动、hungry 找吃的、sick 蔫、sleep 闭眼打盹 + Zzz、tap 反应。

**16.3 睡觉（纯表现层，不改数值）**：本地时间 21:00–07:00 前端置 `sleep = true`：闭眼打盹、呼吸起伏、Zzz 气泡；点击会先睁眼伸懒腰（tap 反应）再继续睡。饱食/清洁衰减、生病判定照旧——半夜不管它和白天不管它后果相同。

**16.4 生活环境（每物种一个背景，画进同一个 .riv）**

| 物种 | 环境 | 元素 |
|---|---|---|
| 小鸡 | 农场院落 | 木栅栏、干草堆、向日葵、泥地色 |
| 小鸭 | 池塘 | 水面波纹、芦苇、蜻蜓、石头 |
| 小猫 | 客厅窗台 | 窗户与天色、坐垫、毛线球、绿植 |
| 小狗 | 公园草地 | 草地、树、云、小球、远处长椅 |

背景有轻量环境动画（云飘、水波、Zzz、蜻蜓/蝴蝶），受 Rive 文件的 reduced-motion 语义控制。

**16.5 Rive 用在哪（画风单一来源）**

- **实时动画**：宠物页舞台（约 320×220 的 canvas）、开箱揭晓弹窗。
- **静态缩略图**：图鉴 36 格、首页卡、总览卡、物种选择卡——用**离屏 canvas 渲一帧**导出 PNG dataURL 并按 `species:breed:variant:stage` 缓存，避免同一页开几十个 Rive 实例。
- **毛色**：同一画稿，数据绑定/输入切换 3 套配色（机制以《Rive 编写指南》实测结论为准）。
- 静态兜底：Rive 运行时加载失败时显示表情符号占位（🐔🐳🐱🐶 + 名字），不阻塞页面。

**16.6 交付结构**

- 素材源码：`web/pets/<species>/`（Rive CLI 项目：`rive.yaml` + `scene.rml`），构建产物 `web/public/pets/<species>.riv`（本地构建不含 Luau 脚本，web 运行时可加载；`.gitignore` 加 `web/pets/*/build/`）。
- 运行时依赖：`@rive-app/canvas`（新增唯一前端运行时依赖，替换"无第三方运行时依赖"约束中针对图形库的部分；Rive 运行时 MIT、无版税）。
- 组件：`PetStage.vue`（实时动画舞台，替代宠物页舞台里的 SVG）、`petThumbnail()`（缩略图渲染 + 缓存）；`PetSprite.vue` 移除。

**16.7 四种物种画风一致**

统一规范（四个素材 agent 共同遵守，整合 agent 验收）：同一画布尺寸（如 500×500）、同一头身比刻度（5 阶段共用一组比例参数）、同一眼睛/腮红/描边风格（圆眼 + 高光、圆腮红、无描边或统一 2px 同色系深色描边）、同一配色明度带（低饱和暖色系，毛色 3 套仍按目录表）、同一动画帧率与缓动（60fps，缓出为主的呼吸/摆动）。环境元素同样遵循（圆角、扁平、低细节）。

## 15. 决策归属清单

**用户已定**：见 §0。

**建造者裁量（本文档已选默认）**
1. 宠物**不死、不丢**，上限惩罚是生病要花钱治（反目标）。
2. 状态惰性计算（锚点 + 纯函数），无后台协程。
3. 衰减 48h / 72h，生病宽限 12h，确定性触发（无随机）。
4. 成长来源与数值（§4.3），三阶段阈值 60 / 180，约 7–15 天成年。
5. 默认价格 30 / 3 / 2 / 5，家长可调 1–999。
6. 投喂 / 洗澡前置上限 60，防刷成长。
7. 猫狗各 5 个品种（§4.1），鸡鸭各 1。
8. **随机特征**（用户 2026-11-29 追加）：每品种 3 种毛色，权重 70 / 25 / 5；6 种性格等概率，每种只改一个数值参数、只有好处；图鉴按品种 × 毛色 36 格收集。
9. 送去乐园任何阶段可做（用户 2026-11-29 确认）；图鉴 + 纪念册作为长线目标，图鉴以 `bestStage` 标记「养到成年」。
10. 宠物写入全部走组提交队列；以 uuid 为主标识。
11. 重建 ledger 表以增加 `pet` 类型与 `pet_action` 列。
12. 家长端定价放在「奖品与定价」页；不做功能总开关。
13. 形象用手绘参数化 SVG（`PetSprite.vue`），不用 emoji、不用位图。
14. 孩子端第四个底部 Tab「宠物」；首页加宠物卡。

## 评审采纳记录（2026-11-29 builder check，8 项全部定案）

| # | 问题 | 定案 |
|---|---|---|
| 1 | `mood` / 警告阈值没有数字 | 阈值 40 / 15，全部在服务端判定并随 `PetView` 下发 `hunger` / `dirt` / `mood`（§4.2、§6.6） |
| 2 | `PetOp` 的 UPDATE 影响 0 行怎么办 | 视为错误 → 算子被丢弃 → 重启自洽（§6.3） |
| 3 | 两次读取之间前端如何保持真实 | 不插值；`visibilitychange` / 聚焦重取；409 时重取（§4.4） |
| 4 | 测试缺口 | 补：真实生病、算子丢弃、混合并发、部分唯一索引（§9） |
| 5 | 时钟跳变 | 向前校准可能跳过警告（如实声明）；向后校准期间冻结；不钳制（§4.2） |
| 6 | `PATCH` / `release` 响应形状 | `{pet}` / `{pet:null, balance}`（§6.6） |
| 7 | 首页宠物卡数据来源 | `GET /api/pet` 拆成轻量端点；图鉴 / 纪念册走 `/api/pet/collection`（§6.5） |
| 8 | 限流器是否与抽奖共用 | 同类型、独立实例（§4.4） |

迁移评审确认：连接串未开启 `foreign_keys`，`DROP TABLE ledger` 无 FK 风险；`INSERT ... SELECT` 必须写显式列清单；保留"自增 id 继续递增"断言。
