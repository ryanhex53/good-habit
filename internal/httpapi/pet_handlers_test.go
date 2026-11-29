package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"good-habit/internal/auth"
	"good-habit/internal/config"
	"good-habit/internal/db"
	"good-habit/internal/ledger"
	"good-habit/internal/pets"
	"good-habit/internal/store"
	"good-habit/migrations"
)

// newPetDeps 同步落盘版依赖：Enqueue 在调用点直接 WithTx 应用（等价“已提交的组提交”），
// Flush 为无等待屏障；auth 共用同一 applier（会话在内存即可，落库无害）。
func newPetDeps(t *testing.T) (Deps, *auth.Service) {
	t.Helper()
	dbs, err := db.Open(filepath.Join(t.TempDir(), "t.db"), 5)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = dbs.Close() })
	if err := dbs.Migrate(migrations.FS); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	st := store.New()
	apply := func(op ledger.Op) { _ = dbs.WithTx(op.Apply) }
	svc := &auth.Service{DBs: dbs, Store: st, Enqueue: apply, LockWindow: time.Minute}
	return Deps{
		Cfg:     config.Config{},
		DBs:     dbs,
		Store:   st,
		Auth:    svc,
		Enqueue: apply,
		Flush:   func() error { return nil },
	}, svc
}

// unmarshalTo 解析响应体；失败直接 Fatal（附原始 body 方便定位）。
func unmarshalTo(t *testing.T, rr *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rr.Body.Bytes(), v); err != nil {
		t.Fatalf("解析响应 %q: %v", rr.Body.String(), err)
	}
}

// petViewT 逐字对齐 petView 的 JSON 字段（camelCase 一个都不能差）。
type petViewT struct {
	UUID            string `json:"uuid"`
	Species         string `json:"species"`
	SpeciesName     string `json:"speciesName"`
	Breed           string `json:"breed"`
	BreedName       string `json:"breedName"`
	Variant         string `json:"variant"`
	VariantName     string `json:"variantName"`
	Rarity          int    `json:"rarity"`
	Personality     string `json:"personality"`
	PersonalityName string `json:"personalityName"`
	PersonalityDesc string `json:"personalityDesc"`
	Name            string `json:"name"`
	Growth          int64  `json:"growth"`
	GrowthMax       int64  `json:"growthMax"`
	Stage           int    `json:"stage"`
	StageName       string `json:"stageName"`
	Satiety         int64  `json:"satiety"`
	Cleanliness     int64  `json:"cleanliness"`
	Sick            bool   `json:"sick"`
	Hunger          int    `json:"hunger"`
	Dirt            int    `json:"dirt"`
	Mood            string `json:"mood"`
	AdoptedAt       int64  `json:"adoptedAt"`
}

type petPricesT struct {
	Adopt int64 `json:"adopt"`
	Feed  int64 `json:"feed"`
	Bath  int64 `json:"bath"`
	Treat int64 `json:"treat"`
}

type petGetT struct {
	Pet     *petViewT  `json:"pet"`
	Balance int64      `json:"balance"`
	Prices  petPricesT `json:"prices"`
}

type petActT struct {
	Pet     petViewT `json:"pet"`
	Balance int64    `json:"balance"`
	Entry   struct {
		Delta        int64  `json:"delta"`
		BalanceAfter int64  `json:"balanceAfter"`
		Kind         string `json:"kind"`
	} `json:"entry"`
}

type petCollVarT struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Rarity     int    `json:"rarity"`
	Discovered bool   `json:"discovered"`
	BestStage  int    `json:"bestStage"`
}

type petCollBreedT struct {
	Key      string        `json:"key"`
	Name     string        `json:"name"`
	Variants []petCollVarT `json:"variants"`
}

type petCollSpeciesT struct {
	Key    string          `json:"key"`
	Name   string          `json:"name"`
	Breeds []petCollBreedT `json:"breeds"`
}

type petAlbumT struct {
	UUID            string `json:"uuid"`
	Name            string `json:"name"`
	Species         string `json:"species"`
	SpeciesName     string `json:"speciesName"`
	Breed           string `json:"breed"`
	BreedName       string `json:"breedName"`
	Variant         string `json:"variant"`
	VariantName     string `json:"variantName"`
	Rarity          int    `json:"rarity"`
	Personality     string `json:"personality"`
	PersonalityName string `json:"personalityName"`
	Growth          int64  `json:"growth"`
	Stage           int    `json:"stage"`
	StageName       string `json:"stageName"`
	AdoptedAt       int64  `json:"adoptedAt"`
	ReleasedAt      int64  `json:"releasedAt"`
}

type petCollT struct {
	Catalog []petCollSpeciesT `json:"catalog"`
	Album   []petAlbumT       `json:"album"`
}

// TestPetJourney 走完领养 → 照料 → 生病 → 治疗 → 改名 → 送去乐园 → 图鉴的全程
// （brief 的 13 步；第 13 步角色检查留到 Task 7 的测试里）。
func TestPetJourney(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "petdad1")
	pc := parentCookie(p.Token)
	child := mkChild(t, h, pc, "petkid1", "小宠")

	// ---- 1. 启动资金 50 + 孩子登录 ----
	if rr := doJSON(h, "POST", "/api/adjustments", map[string]any{
		"childId": child.ID, "delta": int64(50), "note": "启动",
	}, pc); rr.Code != 200 {
		t.Fatalf("调整 = %d %s", rr.Code, rr.Body.String())
	}
	// 生产语义是启动时 LoadAll：家庭快照（默认宠物定价 30/3/2/5）在此重建
	if err := deps.Store.LoadAll(deps.DBs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	kc := loginAs(t, h, "petkid1", "password8")

	// ---- 2. 无宠物 GET：pet null + 余额 + 默认定价 ----
	rr := doJSON(h, "GET", "/api/pet", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("GET /api/pet = %d %s", rr.Code, rr.Body.String())
	}
	var g petGetT
	unmarshalTo(t, rr, &g)
	if g.Pet != nil {
		t.Errorf("无宠物时 pet = %+v, want null", g.Pet)
	}
	if g.Balance != 50 {
		t.Errorf("余额 = %d, want 50", g.Balance)
	}
	if g.Prices != (petPricesT{Adopt: 30, Feed: 3, Bath: 2, Treat: 5}) {
		t.Errorf("默认定价 = %+v, want {30 3 2 5}", g.Prices)
	}

	// ---- 3. 领养小鸡「小白」（带自定义 UA 头，验证账单行记录孩子设备） ----
	rr = doJSONUA(h, "POST", "/api/pet/adopt", "pet-test-ua", map[string]any{"species": "chicken", "name": "  小白  "}, kc)
	if rr.Code != 200 {
		t.Fatalf("adopt = %d %s", rr.Code, rr.Body.String())
	}
	var a petActT
	unmarshalTo(t, rr, &a)
	// chicken/yellow 的三档毛色名（目录逐字），variant 与 rarity 必须对得上
	wantVarName := map[string]string{"common": "小黄", "rare": "雪白", "ultra": "褐冠"}
	if _, ok := wantVarName[a.Pet.Variant]; !ok {
		t.Errorf("variant = %q, want common|rare|ultra", a.Pet.Variant)
	}
	va, _ := pets.VariantByKey("chicken", "yellow", a.Pet.Variant)
	if a.Pet.VariantName != wantVarName[a.Pet.Variant] || a.Pet.Rarity != va.Rarity {
		t.Errorf("毛色不符: variant=%s variantName=%q rarity=%d, want name %q rarity %d",
			a.Pet.Variant, a.Pet.VariantName, a.Pet.Rarity, wantVarName[a.Pet.Variant], va.Rarity)
	}
	switch a.Pet.Personality {
	case "glutton", "lively", "tidy", "tough", "clingy", "calm":
	default:
		t.Errorf("personality = %q, want 六个 key 之一", a.Pet.Personality)
	}
	if a.Pet.Name != "小白" || a.Pet.SpeciesName != "小鸡" || a.Pet.Breed != "yellow" ||
		a.Pet.PersonalityName == "" || a.Pet.PersonalityDesc == "" ||
		a.Pet.Satiety != 80 || a.Pet.Cleanliness != 80 ||
		a.Pet.Growth != 0 || a.Pet.Stage != 0 || a.Pet.StageName != "幼崽" ||
		a.Pet.Hunger != 0 || a.Pet.Dirt != 0 || a.Pet.Mood != "happy" || a.Pet.GrowthMax != 180 {
		t.Errorf("领养视图不符: %+v", a.Pet)
	}
	if a.Pet.UUID == "" || a.Pet.AdoptedAt <= 0 {
		t.Errorf("领养视图缺身份字段: %+v", a.Pet)
	}
	if a.Balance != 20 || a.Entry.Delta != -30 || a.Entry.BalanceAfter != 20 || a.Entry.Kind != "pet" {
		t.Errorf("领养扣费不符: balance=%d entry=%+v", a.Balance, a.Entry)
	}
	a3Variant := a.Pet.Variant
	// 同步 applier 已落盘：adopt 账单行的 user_agent 应为请求头里的 UA（§4.5 孩子设备）
	var adoptUA string
	if err := deps.DBs.Read.QueryRow(
		"SELECT user_agent FROM ledger WHERE kind='pet' AND pet_action='adopt'",
	).Scan(&adoptUA); err != nil || adoptUA != "pet-test-ua" {
		t.Errorf("adopt 账单行 UA = %q err=%v, want pet-test-ua", adoptUA, err)
	}

	// ---- 4. 冲突前置：再领养 / 满仓喂 / 全净洗 / 无病治 ----
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "cat", "name": "再养"}, kc)
	if rr.Code != 409 || errCode(t, rr) != "pet_exists" {
		t.Errorf("再领养 = %d %s, want 409 pet_exists", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/feed", nil, kc)
	if rr.Code != 409 || errCode(t, rr) != "already_full" {
		t.Errorf("满仓喂 = %d %s, want 409 already_full", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/bath", nil, kc)
	if rr.Code != 409 || errCode(t, rr) != "already_clean" {
		t.Errorf("全净洗 = %d %s, want 409 already_clean", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/treat", nil, kc)
	if rr.Code != 409 || errCode(t, rr) != "not_sick" {
		t.Errorf("无病治 = %d %s, want 409 not_sick", rr.Code, rr.Body.String())
	}

	// ---- 5. 回拨锚点 60h（饱食清零过宽限）→ 生病视图 ----
	c := deps.Store.Child(child.ID)
	c.Lock()
	c.Pet.Satiety = 0
	c.Pet.AnchorAt -= 60 * 3600_000
	c.Unlock()
	rr = doJSON(h, "GET", "/api/pet", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("回拨后 GET = %d %s", rr.Code, rr.Body.String())
	}
	unmarshalTo(t, rr, &g)
	if g.Pet == nil || !g.Pet.Sick || g.Pet.Hunger != 2 || g.Pet.Mood != "sick" {
		t.Errorf("回拨后视图 = %+v, want sick=true hunger=2 mood=sick", g.Pet)
	}

	// ---- 6. 生病时投喂不治病；治疗才解，成长 +2 起 ----
	rr = doJSON(h, "POST", "/api/pet/feed", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("生病喂 = %d %s", rr.Code, rr.Body.String())
	}
	unmarshalTo(t, rr, &a)
	if a.Pet.Satiety != 40 && a.Pet.Satiety != 60 {
		t.Errorf("喂后饱食 = %d, want 40|60（取决于性格）", a.Pet.Satiety)
	}
	if !a.Pet.Sick || a.Pet.Growth < 4 {
		t.Errorf("喂后仍应生病且成长 ≥4: sick=%v growth=%d", a.Pet.Sick, a.Pet.Growth)
	}
	if a.Balance != 17 {
		t.Errorf("喂后余额 = %d, want 17", a.Balance)
	}
	// 无 UA 头的请求（doJSON 默认不带）：feed 行 user_agent 落空串（NOT NULL 列允许 ''）
	var feedUA string
	if err := deps.DBs.Read.QueryRow(
		"SELECT user_agent FROM ledger WHERE kind='pet' AND pet_action='feed'",
	).Scan(&feedUA); err != nil || feedUA != "" {
		t.Errorf("feed 账单行 UA = %q err=%v, want 空串", feedUA, err)
	}
	fedGrowth := a.Pet.Growth
	rr = doJSON(h, "POST", "/api/pet/treat", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("治疗 = %d %s", rr.Code, rr.Body.String())
	}
	unmarshalTo(t, rr, &a)
	if a.Pet.Sick {
		t.Errorf("治疗后仍病: %+v", a.Pet)
	}
	if a.Pet.Growth < fedGrowth+2 {
		t.Errorf("治疗后成长 %d, want ≥ %d+2", a.Pet.Growth, fedGrowth)
	}
	if a.Balance != 12 {
		t.Errorf("治疗后余额 = %d, want 12", a.Balance)
	}

	// ---- 7. 改名：合法 / 空白 / 9 个汉字 ----
	rr = doJSON(h, "PATCH", "/api/pet", map[string]any{"name": "  大白 "}, kc)
	if rr.Code != 200 {
		t.Fatalf("改名 = %d %s", rr.Code, rr.Body.String())
	}
	var rn struct {
		Pet petViewT `json:"pet"`
	}
	unmarshalTo(t, rr, &rn)
	if rn.Pet.Name != "大白" {
		t.Errorf("改名后 = %q, want 大白", rn.Pet.Name)
	}
	rr = doJSON(h, "PATCH", "/api/pet", map[string]any{"name": "   "}, kc)
	if rr.Code != 422 || errCode(t, rr) != "invalid_name" {
		t.Errorf("空白名 = %d %s, want 422 invalid_name", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "PATCH", "/api/pet", map[string]any{"name": "一二三四五六七八九"}, kc)
	if rr.Code != 422 || errCode(t, rr) != "invalid_name" {
		t.Errorf("9 字名 = %d %s, want 422 invalid_name", rr.Code, rr.Body.String())
	}

	// ---- 8. 送去乐园 + 图鉴 / 纪念册 ----
	rr = doJSON(h, "POST", "/api/pet/release", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("release = %d %s", rr.Code, rr.Body.String())
	}
	var rel struct {
		Pet     *petViewT `json:"pet"`
		Balance int64     `json:"balance"`
	}
	unmarshalTo(t, rr, &rel)
	if rel.Pet != nil || rel.Balance != 12 {
		t.Errorf("release 响应 = pet:%+v balance:%d, want null/12", rel.Pet, rel.Balance)
	}

	rr = doJSON(h, "GET", "/api/pet/collection", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("collection = %d %s", rr.Code, rr.Body.String())
	}
	var coll petCollT
	unmarshalTo(t, rr, &coll)
	total, discovered := 0, 0
	for _, sp := range coll.Catalog {
		for _, br := range sp.Breeds {
			for _, v := range br.Variants {
				total++
				if !v.Discovered {
					continue
				}
				discovered++
				if sp.Key != "chicken" || br.Key != "yellow" || v.Key != a3Variant {
					t.Errorf("不该发现的格子: %s/%s/%s", sp.Key, br.Key, v.Key)
				}
				if v.BestStage < 0 {
					t.Errorf("bestStage = %d, want ≥ 0", v.BestStage)
				}
			}
		}
	}
	if total != 36 {
		t.Errorf("目录格子数 = %d, want 36", total)
	}
	if discovered != 1 {
		t.Errorf("discovered 数 = %d, want 1", discovered)
	}
	if len(coll.Album) != 1 {
		t.Fatalf("纪念册 = %d 条, want 恰 1 条", len(coll.Album))
	}
	al := coll.Album[0]
	if al.Name != "大白" || al.Variant != a3Variant || al.VariantName == "" ||
		al.PersonalityName == "" || al.ReleasedAt <= 0 || al.StageName == "" {
		t.Errorf("纪念册条目不符: %+v", al)
	}

	// ---- 9. 再领养猫 → 送去乐园 → 非法物种 / 非法名字 ----
	// brief 计划漏项（controller 已认可）：余额链到此处剩 12，不够 30 的领养价，先补一笔启动资金；
	// 各显式余额断言（步骤 2/3/6/8）保持 brief 原值不变。
	if rr := doJSON(h, "POST", "/api/adjustments", map[string]any{
		"childId": child.ID, "delta": int64(50), "note": "图鉴补充",
	}, pc); rr.Code != 200 {
		t.Fatalf("补充 = %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "cat", "name": "咪"}, kc)
	if rr.Code != 200 {
		t.Fatalf("领养猫 = %d %s", rr.Code, rr.Body.String())
	}
	unmarshalTo(t, rr, &a)
	switch a.Pet.Breed {
	case "orange", "tabby", "ragdoll", "british", "calico":
	default:
		t.Errorf("猫 breed = %q, want 五品种之一", a.Pet.Breed)
	}
	rr = doJSON(h, "POST", "/api/pet/release", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("送走猫 = %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "dragon", "name": "x"}, kc)
	if rr.Code != 422 || errCode(t, rr) != "bad_species" {
		t.Errorf("dragon = %d %s, want 422 bad_species", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "cat", "name": "一二三四五六七八九"}, kc)
	if rr.Code != 422 || errCode(t, rr) != "invalid_name" {
		t.Errorf("9 字名领养 = %d %s, want 422 invalid_name", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "GET", "/api/pet", nil, kc)
	unmarshalTo(t, rr, &g)
	if g.Pet != nil {
		t.Errorf("失败领养后 pet = %+v, want null", g.Pet)
	}

	// ---- 10. 0 分孩子领养 → insufficient_points，无账单行 ----
	mkChild(t, h, pc, "petkid2", "小二")
	kc2 := loginAs(t, h, "petkid2", "password8")
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "cat", "name": "咪咪"}, kc2)
	if rr.Code != 409 || errCode(t, rr) != "insufficient_points" {
		t.Errorf("0 分领养 = %d %s, want 409 insufficient_points", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "GET", "/api/ledger", nil, kc2)
	if rr.Code != 200 {
		t.Fatalf("账单 = %d %s", rr.Code, rr.Body.String())
	}
	var lg struct {
		Rows []map[string]any `json:"rows"`
	}
	unmarshalTo(t, rr, &lg)
	if len(lg.Rows) != 0 {
		t.Errorf("失败领养不应写账单: %d 行", len(lg.Rows))
	}

	// ---- 11. 无宠物动作：feed / rename / release 均 no_pet ----
	probes := map[string]func() *httptest.ResponseRecorder{
		"feed": func() *httptest.ResponseRecorder { return doJSON(h, "POST", "/api/pet/feed", nil, kc2) },
		"rename": func() *httptest.ResponseRecorder {
			return doJSON(h, "PATCH", "/api/pet", map[string]any{"name": "某"}, kc2)
		},
		"release": func() *httptest.ResponseRecorder { return doJSON(h, "POST", "/api/pet/release", nil, kc2) },
	}
	for name, do := range probes {
		rr := do()
		if rr.Code != 409 || errCode(t, rr) != "no_pet" {
			t.Errorf("%s 无宠物 = %d %s, want 409 no_pet", name, rr.Code, rr.Body.String())
		}
	}

	// ---- 12. 家庭快照缺失：直接调服务层 → 500 internal ----
	deps2, _ := newPetDeps(t)
	_ = deps2.Store.Child(4242) // 未加载家庭的空账户
	_, _, _, e := newPetService(deps2).Adopt(9999, 4242, "cat", "x", "")
	if e == nil || e.Status != 500 || e.Code != "internal" {
		t.Errorf("快照缺失 adopt = %+v, want 500 internal", e)
	}

	// 全程账单余额链自洽（§9.1 不变量；也兜底验证每个算子真的落了盘）
	assertLedgerChain(t, deps.DBs, child.ID)
}

// petConfigT 是 /api/pet-config 的请求 / 响应形状（逐字 camelCase）。
type petConfigT struct {
	Adopt int64 `json:"adopt"`
	Feed  int64 `json:"feed"`
	Bath  int64 `json:"bath"`
	Treat int64 `json:"treat"`
}

// overviewPetT / ovChildT 逐字对齐总览里孩子卡与宠物摘要的 JSON 字段。
type overviewPetT struct {
	Name            string `json:"name"`
	Species         string `json:"species"`
	SpeciesName     string `json:"speciesName"`
	Breed           string `json:"breed"`
	Variant         string `json:"variant"`
	VariantName     string `json:"variantName"`
	Rarity          int    `json:"rarity"`
	PersonalityName string `json:"personalityName"`
	Stage           int    `json:"stage"`
	StageName       string `json:"stageName"`
	Sick            bool   `json:"sick"`
}

type ovChildT struct {
	ID          int64         `json:"id"`
	DisplayName string        `json:"displayName"`
	Pet         *overviewPetT `json:"pet"`
}

type overviewT struct {
	Children []ovChildT `json:"children"`
}

// petLedgerRowT 只取本测试关心的账单列（复用包内既有 ledgerRowT 会与 read_handlers_test 重复）。
type petLedgerRowT struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	PetAction string `json:"petAction"`
	Note      string `json:"note"`
}

type petLedgerT struct {
	Rows []petLedgerRowT `json:"rows"`
}

// TestPetConfigOverviewLedger 家长端宠物定价（GET 默认 → 非法 PUT → 合法 PUT → 回读 →
// 快照与孩子端生效）→ 总览宠物摘要（有宠 / 无宠）→ 账单 petAction → 双向角色检查。
func TestPetConfigOverviewLedger(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "petcfgdad")
	pc := parentCookie(p.Token)
	c1 := mkChild(t, h, pc, "petcfgkid1", "老大")
	c2 := mkChild(t, h, pc, "petcfgkid2", "老二")
	// 生产语义是启动时 LoadAll：家庭快照（默认宠物定价 30/3/2/5）在此重建
	if err := deps.Store.LoadAll(deps.DBs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}

	// ---- 1. GET 默认定价 30/3/2/5 ----
	rr := doJSON(h, "GET", "/api/pet-config", nil, pc)
	if rr.Code != 200 {
		t.Fatalf("GET /api/pet-config = %d %s", rr.Code, rr.Body.String())
	}
	var cfg petConfigT
	unmarshalTo(t, rr, &cfg)
	if cfg != (petConfigT{Adopt: 30, Feed: 3, Bath: 2, Treat: 5}) {
		t.Errorf("默认定价 = %+v, want {30 3 2 5}", cfg)
	}

	// ---- 2. 三个非法 PUT：0 / 1000 / 0 → 422 invalid_cost ----
	for i, bad := range []petConfigT{
		{Adopt: 0, Feed: 3, Bath: 2, Treat: 5},
		{Adopt: 31, Feed: 4, Bath: 3, Treat: 1000},
		{Adopt: 31, Feed: 4, Bath: 0, Treat: 6},
	} {
		rr = doJSON(h, "PUT", "/api/pet-config", bad, pc)
		if rr.Code != 422 || errCode(t, rr) != "invalid_cost" {
			t.Errorf("非法 PUT #%d = %d %s, want 422 invalid_cost", i, rr.Code, rr.Body.String())
		}
	}

	// ---- 3. 合法 PUT 31/4/3/6 → 200 回显；GET 回读一致 ----
	rr = doJSON(h, "PUT", "/api/pet-config", petConfigT{Adopt: 31, Feed: 4, Bath: 3, Treat: 6}, pc)
	if rr.Code != 200 {
		t.Fatalf("PUT /api/pet-config = %d %s", rr.Code, rr.Body.String())
	}
	var echoed petConfigT
	unmarshalTo(t, rr, &echoed)
	if echoed != (petConfigT{Adopt: 31, Feed: 4, Bath: 3, Treat: 6}) {
		t.Errorf("PUT 回显 = %+v, want {31 4 3 6}", echoed)
	}
	rr = doJSON(h, "GET", "/api/pet-config", nil, pc)
	unmarshalTo(t, rr, &cfg)
	if cfg != (petConfigT{Adopt: 31, Feed: 4, Bath: 3, Treat: 6}) {
		t.Errorf("回读定价 = %+v, want {31 4 3 6}", cfg)
	}

	// ---- 4. 家庭快照已随 reloadFamily 生效 ----
	if fc := deps.Store.Family(p.FamilyID); fc == nil || fc.PetAdoptCost != 31 {
		t.Errorf("快照领养价不符: %+v, want PetAdoptCost=31", fc)
	}

	// ---- 5. 孩子端 GET /api/pet 的 prices.adopt == 31 ----
	kc1 := loginAs(t, h, "petcfgkid1", "password8")
	rr = doJSON(h, "GET", "/api/pet", nil, kc1)
	if rr.Code != 200 {
		t.Fatalf("孩子 GET /api/pet = %d %s", rr.Code, rr.Body.String())
	}
	var g petGetT
	unmarshalTo(t, rr, &g)
	if g.Prices.Adopt != 31 {
		t.Errorf("孩子看到领养价 = %d, want 31", g.Prices.Adopt)
	}

	// ---- 6. 补启动资金后领养小鸡「团团」（按新价 31 扣） ----
	if rr := doJSON(h, "POST", "/api/adjustments", map[string]any{
		"childId": c1.ID, "delta": int64(50), "note": "启动",
	}, pc); rr.Code != 200 {
		t.Fatalf("调整 = %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "chicken", "name": "团团"}, kc1)
	if rr.Code != 200 {
		t.Fatalf("领养 = %d %s", rr.Code, rr.Body.String())
	}

	// ---- 7. 家长总览：老大有宠物摘要，老二 pet == null ----
	rr = doJSON(h, "GET", "/api/overview", nil, pc)
	if rr.Code != 200 {
		t.Fatalf("overview = %d %s", rr.Code, rr.Body.String())
	}
	var ov overviewT
	unmarshalTo(t, rr, &ov)
	byID := map[int64]*ovChildT{}
	for i := range ov.Children {
		byID[ov.Children[i].ID] = &ov.Children[i]
	}
	kid1, kid2 := byID[c1.ID], byID[c2.ID]
	if kid1 == nil || kid2 == nil {
		t.Fatalf("overview 缺孩子: %+v", ov.Children)
	}
	if kid1.Pet == nil {
		t.Fatalf("老大 pet = nil, want 宠物摘要")
	}
	if kid1.Pet.Name != "团团" || kid1.Pet.SpeciesName != "小鸡" ||
		kid1.Pet.StageName != "幼崽" || kid1.Pet.Sick {
		t.Errorf("老大宠物摘要不符: %+v", kid1.Pet)
	}
	if kid1.Pet.Stage != 0 || kid1.Pet.Species != "chicken" || kid1.Pet.Breed == "" ||
		kid1.Pet.Variant == "" || kid1.Pet.VariantName == "" ||
		kid1.Pet.Rarity < 0 || kid1.Pet.Rarity > 2 || kid1.Pet.PersonalityName == "" {
		t.Errorf("老大宠物摘要其余字段不符: %+v", kid1.Pet)
	}
	if kid2.Pet != nil {
		t.Errorf("老二 pet = %+v, want null", kid2.Pet)
	}

	// ---- 8. 账单：pet 行 petAction=adopt 且 note=宠物名；非 pet 行 petAction 为空串 ----
	rr = doJSON(h, "GET", "/api/ledger", nil, kc1)
	if rr.Code != 200 {
		t.Fatalf("ledger = %d %s", rr.Code, rr.Body.String())
	}
	var lg petLedgerT
	unmarshalTo(t, rr, &lg)
	petRows := 0
	for _, row := range lg.Rows {
		if row.Kind == "pet" {
			petRows++
			if row.PetAction != "adopt" || row.Note != "团团" {
				t.Errorf("pet 行 petAction=%q note=%q, want adopt / 团团", row.PetAction, row.Note)
			}
		} else if row.PetAction != "" {
			t.Errorf("非 pet 行（kind=%s）petAction=%q, want 空串", row.Kind, row.PetAction)
		}
	}
	if petRows != 1 {
		t.Errorf("pet 行数 = %d, want 1", petRows)
	}

	// ---- 9. 角色检查：孩子改定价 403 / 家长看宠物 403 ----
	rr = doJSON(h, "PUT", "/api/pet-config", petConfigT{Adopt: 50, Feed: 4, Bath: 3, Treat: 6}, kc1)
	if rr.Code != 403 {
		t.Errorf("孩子 PUT /api/pet-config = %d %s, want 403", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "GET", "/api/pet", nil, pc)
	if rr.Code != 403 {
		t.Errorf("家长 GET /api/pet = %d %s, want 403", rr.Code, rr.Body.String())
	}

	// 全程账单余额链自洽（§9.1 不变量；也兜底验证调整与领养都落了盘）
	assertLedgerChain(t, deps.DBs, c1.ID)
}
