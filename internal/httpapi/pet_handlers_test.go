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
	Pets    []petViewT `json:"pets"`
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

type petCollT struct {
	Catalog []petCollSpeciesT `json:"catalog"`
}

// TestPetJourney 走完多宠领养 → 独立照料/生病/治疗 → 改名 → 图鉴 → 隔离与非法校验的全程。
func TestPetJourney(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "petdad1")
	pc := parentCookie(p.Token)
	child := mkChild(t, h, pc, "petkid1", "小宠")

	// ---- 1. 启动资金 100 + 孩子登录 ----
	if rr := doJSON(h, "POST", "/api/adjustments", map[string]any{
		"childId": child.ID, "delta": int64(100), "note": "启动",
	}, pc); rr.Code != 200 {
		t.Fatalf("调整 = %d %s", rr.Code, rr.Body.String())
	}
	if err := deps.Store.LoadAll(deps.DBs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	kc := loginAs(t, h, "petkid1", "password8")

	// ---- 2. 无宠物 GET：pets 空切片 + 余额 + 默认定价 ----
	rr := doJSON(h, "GET", "/api/pet", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("GET /api/pet = %d %s", rr.Code, rr.Body.String())
	}
	var g petGetT
	unmarshalTo(t, rr, &g)
	if g.Pets == nil || len(g.Pets) != 0 {
		t.Errorf("无宠物时 pets = %+v, want []", g.Pets)
	}
	if g.Balance != 100 {
		t.Errorf("余额 = %d, want 100", g.Balance)
	}
	if g.Prices != (petPricesT{Adopt: 30, Feed: 3, Bath: 2, Treat: 5}) {
		t.Errorf("默认定价 = %+v, want {30 3 2 5}", g.Prices)
	}

	// ---- 3. 领养第一只：小鸡「小白」（带自定义 UA 头，验证账单行记录孩子设备） ----
	rr = doJSONUA(h, "POST", "/api/pet/adopt", "pet-test-ua", map[string]any{"species": "chicken", "name": "  小白  "}, kc)
	if rr.Code != 200 {
		t.Fatalf("adopt1 = %d %s", rr.Code, rr.Body.String())
	}
	var a1 petActT
	unmarshalTo(t, rr, &a1)
	wantVarName := map[string]string{"common": "小黄", "rare": "雪白", "ultra": "褐冠"}
	if _, ok := wantVarName[a1.Pet.Variant]; !ok {
		t.Errorf("variant = %q, want common|rare|ultra", a1.Pet.Variant)
	}
	va, _ := pets.VariantByKey("chicken", "yellow", a1.Pet.Variant)
	if a1.Pet.VariantName != wantVarName[a1.Pet.Variant] || a1.Pet.Rarity != va.Rarity {
		t.Errorf("毛色不符: variant=%s variantName=%q rarity=%d, want name %q rarity %d",
			a1.Pet.Variant, a1.Pet.VariantName, a1.Pet.Rarity, wantVarName[a1.Pet.Variant], va.Rarity)
	}
	switch a1.Pet.Personality {
	case "glutton", "lively", "tidy", "tough", "clingy", "calm":
	default:
		t.Errorf("personality = %q, want 六个 key 之一", a1.Pet.Personality)
	}
	if a1.Pet.Name != "小白" || a1.Pet.SpeciesName != "小鸡" || a1.Pet.Breed != "yellow" ||
		a1.Pet.PersonalityName == "" || a1.Pet.PersonalityDesc == "" ||
		a1.Pet.Satiety != 80 || a1.Pet.Cleanliness != 80 ||
		a1.Pet.Growth != 0 || a1.Pet.Stage != 0 || a1.Pet.StageName != "幼崽" ||
		a1.Pet.Hunger != 0 || a1.Pet.Dirt != 0 || a1.Pet.Mood != "happy" || a1.Pet.GrowthMax != 180 {
		t.Errorf("领养视图不符: %+v", a1.Pet)
	}
	if a1.Pet.UUID == "" || a1.Pet.AdoptedAt <= 0 {
		t.Errorf("领养视图缺身份字段: %+v", a1.Pet)
	}
	if a1.Balance != 70 || a1.Entry.Delta != -30 || a1.Entry.BalanceAfter != 70 || a1.Entry.Kind != "pet" {
		t.Errorf("领养扣费不符: balance=%d entry=%+v", a1.Balance, a1.Entry)
	}
	var adoptUA string
	if err := deps.DBs.Read.QueryRow(
		"SELECT user_agent FROM ledger WHERE kind='pet' AND pet_action='adopt'",
	).Scan(&adoptUA); err != nil || adoptUA != "pet-test-ua" {
		t.Errorf("adopt 账单行 UA = %q err=%v, want pet-test-ua", adoptUA, err)
	}

	// ---- 4. 直接领养第二只：小猫「咪咪」（不再受限于一次一只） ----
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "cat", "name": "咪咪"}, kc)
	if rr.Code != 200 {
		t.Fatalf("adopt2 = %d %s", rr.Code, rr.Body.String())
	}
	var a2 petActT
	unmarshalTo(t, rr, &a2)
	switch a2.Pet.Breed {
	case "orange", "tabby", "ragdoll", "british", "calico":
	default:
		t.Errorf("猫 breed = %q, want 五品种之一", a2.Pet.Breed)
	}
	if a2.Balance != 40 || a2.Pet.UUID == "" || a2.Pet.UUID == a1.Pet.UUID {
		t.Errorf("第二只领养不符: balance=%d uuid=%s", a2.Balance, a2.Pet.UUID)
	}

	// GET /api/pet 返回两只宠物（按领养序）
	rr = doJSON(h, "GET", "/api/pet", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("GET /api/pet = %d %s", rr.Code, rr.Body.String())
	}
	unmarshalTo(t, rr, &g)
	if len(g.Pets) != 2 || g.Pets[0].UUID != a1.Pet.UUID || g.Pets[1].UUID != a2.Pet.UUID {
		t.Fatalf("两只宠物列表不符: %+v", g.Pets)
	}

	// ---- 5. 冲突前置：满仓喂 / 全净洗 / 无病治 ----
	rr = doJSON(h, "POST", "/api/pet/"+a1.Pet.UUID+"/feed", nil, kc)
	if rr.Code != 409 || errCode(t, rr) != "already_full" {
		t.Errorf("满仓喂 = %d %s, want 409 already_full", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/"+a1.Pet.UUID+"/bath", nil, kc)
	if rr.Code != 409 || errCode(t, rr) != "already_clean" {
		t.Errorf("全净洗 = %d %s, want 409 already_clean", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/"+a1.Pet.UUID+"/treat", nil, kc)
	if rr.Code != 409 || errCode(t, rr) != "not_sick" {
		t.Errorf("无病治 = %d %s, want 409 not_sick", rr.Code, rr.Body.String())
	}

	// ---- 6. 仅回拨第一只的锚点 60h → 第一只生病，第二只仍然健康 ----
	c := deps.Store.Child(child.ID)
	c.Lock()
	c.Pets[0].Satiety = 0
	c.Pets[0].AnchorAt -= 60 * 3600_000
	c.Unlock()
	rr = doJSON(h, "GET", "/api/pet", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("回拨后 GET = %d %s", rr.Code, rr.Body.String())
	}
	unmarshalTo(t, rr, &g)
	if len(g.Pets) != 2 || !g.Pets[0].Sick || g.Pets[0].Hunger != 2 || g.Pets[0].Mood != "sick" {
		t.Errorf("第一只回拨后视图 = %+v, want sick=true hunger=2 mood=sick", g.Pets)
	}
	if g.Pets[1].Sick || g.Pets[1].Mood != "happy" {
		t.Errorf("第二只应保持健康开心: %+v", g.Pets[1])
	}

	// ---- 7. 对第一只投喂不治病；治疗才解，成长 +2 起 ----
	rr = doJSON(h, "POST", "/api/pet/"+a1.Pet.UUID+"/feed", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("生病喂 = %d %s", rr.Code, rr.Body.String())
	}
	var a petActT
	unmarshalTo(t, rr, &a)
	if a.Pet.Satiety != 40 && a.Pet.Satiety != 60 {
		t.Errorf("喂后饱食 = %d, want 40|60（取决于性格）", a.Pet.Satiety)
	}
	if !a.Pet.Sick || a.Pet.Growth < 4 {
		t.Errorf("喂后仍应生病且成长 ≥4: sick=%v growth=%d", a.Pet.Sick, a.Pet.Growth)
	}
	if a.Balance != 37 {
		t.Errorf("喂后余额 = %d, want 37", a.Balance)
	}
	var feedUA string
	if err := deps.DBs.Read.QueryRow(
		"SELECT user_agent FROM ledger WHERE kind='pet' AND pet_action='feed'",
	).Scan(&feedUA); err != nil || feedUA != "" {
		t.Errorf("feed 账单行 UA = %q err=%v, want 空串", feedUA, err)
	}
	fedGrowth := a.Pet.Growth
	rr = doJSON(h, "POST", "/api/pet/"+a1.Pet.UUID+"/treat", nil, kc)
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
	if a.Balance != 32 {
		t.Errorf("治疗后余额 = %d, want 32", a.Balance)
	}

	// ---- 8. 改名指定宠物：合法 / 空白 / 9 个汉字（不影响另一只） ----
	rr = doJSON(h, "PATCH", "/api/pet/"+a1.Pet.UUID, map[string]any{"name": "  大白 "}, kc)
	if rr.Code != 200 {
		t.Fatalf("改名 = %d %s", rr.Code, rr.Body.String())
	}
	var rn struct {
		Pet petViewT `json:"pet"`
	}
	unmarshalTo(t, rr, &rn)
	if rn.Pet.Name != "大白" || rn.Pet.UUID != a1.Pet.UUID {
		t.Errorf("改名后 = %+v, want 大白", rn.Pet)
	}
	rr = doJSON(h, "PATCH", "/api/pet/"+a1.Pet.UUID, map[string]any{"name": "   "}, kc)
	if rr.Code != 422 || errCode(t, rr) != "invalid_name" {
		t.Errorf("空白名 = %d %s, want 422 invalid_name", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "PATCH", "/api/pet/"+a1.Pet.UUID, map[string]any{"name": "一二三四五六七八九"}, kc)
	if rr.Code != 422 || errCode(t, rr) != "invalid_name" {
		t.Errorf("9 字名 = %d %s, want 422 invalid_name", rr.Code, rr.Body.String())
	}

	// ---- 9. 送去乐园路由已移除 ----
	rr = doJSON(h, "POST", "/api/pet/release", nil, kc)
	if rr.Code != 404 && rr.Code != 405 {
		t.Errorf("POST /api/pet/release 应已移除，got %d %s", rr.Code, rr.Body.String())
	}

	// ---- 10. 图鉴：含两只已领养宠物的格子，且不再返回 album 字段 ----
	rr = doJSON(h, "GET", "/api/pet/collection", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("collection = %d %s", rr.Code, rr.Body.String())
	}
	var rawColl map[string]any
	unmarshalTo(t, rr, &rawColl)
	if _, hasAlbum := rawColl["album"]; hasAlbum {
		t.Errorf("图鉴响应不应再含 album 字段: %s", rr.Body.String())
	}
	var coll petCollT
	unmarshalTo(t, rr, &coll)
	wantDisc := map[string]bool{
		"chicken|yellow|" + a1.Pet.Variant:         true,
		"cat|" + a2.Pet.Breed + "|" + a2.Pet.Variant: true,
	}
	total, discovered := 0, 0
	for _, sp := range coll.Catalog {
		for _, br := range sp.Breeds {
			for _, v := range br.Variants {
				total++
				k := sp.Key + "|" + br.Key + "|" + v.Key
				if v.Discovered {
					discovered++
					if !wantDisc[k] {
						t.Errorf("不该发现的格子: %s", k)
					}
					if v.BestStage < 0 {
						t.Errorf("bestStage = %d, want ≥ 0", v.BestStage)
					}
				} else if wantDisc[k] {
					t.Errorf("已领养格子未标记 discovered: %s", k)
				}
			}
		}
	}
	if total != 36 {
		t.Errorf("目录格子数 = %d, want 36", total)
	}
	if discovered != len(wantDisc) {
		t.Errorf("discovered 数 = %d, want %d", discovered, len(wantDisc))
	}

	// ---- 11. 非法物种 / 非法名字领养 ----
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "dragon", "name": "x"}, kc)
	if rr.Code != 422 || errCode(t, rr) != "bad_species" {
		t.Errorf("dragon = %d %s, want 422 bad_species", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "cat", "name": "一二三四五六七八九"}, kc)
	if rr.Code != 422 || errCode(t, rr) != "invalid_name" {
		t.Errorf("9 字名领养 = %d %s, want 422 invalid_name", rr.Code, rr.Body.String())
	}

	// ---- 12. 0 分孩子领养 → insufficient_points；跨孩子 / 不存在 uuid → 404 pet_not_found ----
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

	probes := map[string]func() *httptest.ResponseRecorder{
		"cross_feed": func() *httptest.ResponseRecorder {
			return doJSON(h, "POST", "/api/pet/"+a1.Pet.UUID+"/feed", nil, kc2)
		},
		"cross_rename": func() *httptest.ResponseRecorder {
			return doJSON(h, "PATCH", "/api/pet/"+a1.Pet.UUID, map[string]any{"name": "偷改"}, kc2)
		},
		"missing_feed": func() *httptest.ResponseRecorder {
			return doJSON(h, "POST", "/api/pet/nonexistent-uuid/feed", nil, kc)
		},
		"missing_rename": func() *httptest.ResponseRecorder {
			return doJSON(h, "PATCH", "/api/pet/nonexistent-uuid", map[string]any{"name": "某"}, kc)
		},
	}
	for name, do := range probes {
		rr := do()
		if rr.Code != 404 || errCode(t, rr) != "pet_not_found" {
			t.Errorf("%s = %d %s, want 404 pet_not_found", name, rr.Code, rr.Body.String())
		}
	}

	// ---- 13. 家庭快照缺失：直接调服务层 → 500 internal ----
	deps2, _ := newPetDeps(t)
	_ = deps2.Store.Child(4242)
	_, _, _, e := newPetService(deps2).Adopt(9999, 4242, "cat", "x", "")
	if e == nil || e.Status != 500 || e.Code != "internal" {
		t.Errorf("快照缺失 adopt = %+v, want 500 internal", e)
	}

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
	UUID            string `json:"uuid"`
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
	ID          int64          `json:"id"`
	DisplayName string         `json:"displayName"`
	Pets        []overviewPetT `json:"pets"`
}

type overviewT struct {
	Children []ovChildT `json:"children"`
}

type petLedgerRowT struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	PetAction string `json:"petAction"`
	Note      string `json:"note"`
}

type petLedgerT struct {
	Rows []petLedgerRowT `json:"rows"`
}

// TestPetConfigOverviewLedger 家长端宠物定价 → 总览多宠摘要（多宠 / 无宠）→ 账单 petAction → 双向角色检查。
func TestPetConfigOverviewLedger(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "petcfgdad")
	pc := parentCookie(p.Token)
	c1 := mkChild(t, h, pc, "petcfgkid1", "老大")
	c2 := mkChild(t, h, pc, "petcfgkid2", "老二")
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

	// ---- 6. 补启动资金后领养两只宠物（按新价 31 × 2 扣） ----
	if rr := doJSON(h, "POST", "/api/adjustments", map[string]any{
		"childId": c1.ID, "delta": int64(100), "note": "启动",
	}, pc); rr.Code != 200 {
		t.Fatalf("调整 = %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "chicken", "name": "团团"}, kc1)
	if rr.Code != 200 {
		t.Fatalf("领养1 = %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "POST", "/api/pet/adopt", map[string]any{"species": "dog", "name": "旺财"}, kc1)
	if rr.Code != 200 {
		t.Fatalf("领养2 = %d %s", rr.Code, rr.Body.String())
	}

	// ---- 7. 家长总览：老大有两只宠物摘要，老二 pets == [] ----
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
	if len(kid1.Pets) != 2 {
		t.Fatalf("老大 pets 数 = %d, want 2", len(kid1.Pets))
	}
	if kid1.Pets[0].UUID == "" || kid1.Pets[0].Name != "团团" || kid1.Pets[0].SpeciesName != "小鸡" ||
		kid1.Pets[0].StageName != "幼崽" || kid1.Pets[0].Sick {
		t.Errorf("老大第一只宠物摘要不符: %+v", kid1.Pets[0])
	}
	if kid1.Pets[0].Stage != 0 || kid1.Pets[0].Species != "chicken" || kid1.Pets[0].Breed == "" ||
		kid1.Pets[0].Variant == "" || kid1.Pets[0].VariantName == "" ||
		kid1.Pets[0].Rarity < 0 || kid1.Pets[0].Rarity > 2 || kid1.Pets[0].PersonalityName == "" {
		t.Errorf("老大第一只宠物摘要其余字段不符: %+v", kid1.Pets[0])
	}
	if kid1.Pets[1].UUID == "" || kid1.Pets[1].Name != "旺财" || kid1.Pets[1].Species != "dog" {
		t.Errorf("老大第二只宠物摘要不符: %+v", kid1.Pets[1])
	}
	if kid2.Pets == nil || len(kid2.Pets) != 0 {
		t.Errorf("老二 pets = %+v, want []", kid2.Pets)
	}

	// ---- 8. 账单：两条 pet 行均为 adopt ----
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
			if row.PetAction != "adopt" || (row.Note != "团团" && row.Note != "旺财") {
				t.Errorf("pet 行 petAction=%q note=%q, want adopt / 团团|旺财", row.PetAction, row.Note)
			}
		} else if row.PetAction != "" {
			t.Errorf("非 pet 行（kind=%s）petAction=%q, want 空串", row.Kind, row.PetAction)
		}
	}
	if petRows != 2 {
		t.Errorf("pet 行数 = %d, want 2", petRows)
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

	assertLedgerChain(t, deps.DBs, c1.ID)
}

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
