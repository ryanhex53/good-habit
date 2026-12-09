package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"good-habit/internal/ledger"
	"good-habit/internal/pets"
	"good-habit/internal/ratelimit"
	"good-habit/internal/store"
)

// petView 是孩子端单只宠物视图（JSON 字段名逐字 camelCase；
// 数值全部来自 Derive 的推导值，阈值判定在服务端完成，前端只消费 hunger/dirt/mood/sick）。
type petView struct {
	UUID            string `json:"uuid"`
	Species         string `json:"species"`
	SpeciesName     string `json:"speciesName"`
	Breed           string `json:"breed"`
	BreedName       string `json:"breedName"`
	Variant         string `json:"variant"`
	VariantName     string `json:"variantName"`
	Rarity          int    `json:"rarity"` // 0 普通 / 1 稀有 / 2 超稀有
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
	Hunger          int    `json:"hunger"` // 0 正常 / 1 警告 / 2 严重
	Dirt            int    `json:"dirt"`
	Mood            string `json:"mood"` // sick | hungry | dirty | happy
	AdoptedAt       int64  `json:"adoptedAt"`
}

// petPrices 是孩子端看到的家庭宠物定价。
type petPrices struct {
	Adopt int64 `json:"adopt"`
	Feed  int64 `json:"feed"`
	Bath  int64 `json:"bath"`
	Treat int64 `json:"treat"`
}

// petService 承载孩子端宠物热路径：每孩子限频 + child.mu 内派生/校验/扣费/入队原子完成。
type petService struct {
	store   *store.Store
	enqueue func(ledger.Op)
	limiter *ratelimit.Limiter
}

func newPetService(deps Deps) *petService {
	return &petService{
		store:   deps.Store,
		enqueue: deps.Enqueue,
		limiter: ratelimit.New(time.Minute, 30), // 独立于抽奖限频
	}
}

// petPricesOf 家庭快照 → 定价；未加载回落默认 30/3/2/5（与 handleWheel 的快照缺失语义一致）。
func petPricesOf(fc *store.FamilyConfig) petPrices {
	if fc == nil {
		return petPrices{Adopt: 30, Feed: 3, Bath: 2, Treat: 5}
	}
	return petPrices{Adopt: fc.PetAdoptCost, Feed: fc.PetFeedCost, Bath: fc.PetBathCost, Treat: fc.PetTreatCost}
}

// viewOf 由锚点状态 + 推导值 + 目录名构造视图；目录查不到时展示名留空（不出错——
// 目录是编译期常量，落库值只可能来自同一目录）。
func viewOf(st pets.State, d pets.Derived) petView {
	sp, _ := pets.SpeciesByKey(st.Species)
	br, _ := pets.BreedByKey(st.Species, st.Breed)
	va, _ := pets.VariantByKey(st.Species, st.Breed, st.Variant)
	pa, _ := pets.PersonalityByKey(st.Personality)
	return petView{
		UUID:            st.UUID,
		Species:         st.Species,
		SpeciesName:     sp.Name,
		Breed:           st.Breed,
		BreedName:       br.Name,
		Variant:         st.Variant,
		VariantName:     va.Name,
		Rarity:          va.Rarity,
		Personality:     st.Personality,
		PersonalityName: pa.Name,
		PersonalityDesc: pa.Desc,
		Name:            st.Name,
		Growth:          d.Growth,
		GrowthMax:       pets.GrowthMax,
		Stage:           d.Stage,
		StageName:       pets.StageName(d.Stage),
		Satiety:         d.Satiety,
		Cleanliness:     d.Cleanliness,
		Sick:            d.Sick,
		Hunger:          d.Hunger,
		Dirt:            d.Dirt,
		Mood:            d.Mood,
		AdoptedAt:       st.AdoptedAt,
	}
}

// findPetIndex 在孩子的宠物列表中按 uuid 查找索引；调用方须持有 child.mu。
func findPetIndex(list []pets.State, uuid string) int {
	for i := range list {
		if list[i].UUID == uuid {
			return i
		}
	}
	return -1
}

// Get 读全部宠物视图 + 余额 + 定价。纯内存推导，不 Flush：动作响应自带完整新状态，
// 前端不必立刻重读（15ms 级滞后与账单页一致）。
func (ps *petService) Get(familyID, childID int64) ([]petView, int64, petPrices, *APIError) {
	prices := petPricesOf(ps.store.Family(familyID))
	c := ps.store.Child(childID)
	c.Lock()
	bal := c.Balance
	list := append([]pets.State(nil), c.Pets...)
	c.Unlock()

	views := make([]petView, 0, len(list))
	now := time.Now().UnixMilli()
	for _, st := range list {
		views = append(views, viewOf(st, pets.Derive(st, now)))
	}
	return views, bal, prices, nil
}

// Adopt 领养（无数量上限）：限流 → 物种 → 名字 → 加锁 → 家庭快照在 → 余额够 →
// 保底抽图鉴格、追加到 Pets、扣费入队；ua 是孩子设备 UA（账单行记录）。
func (ps *petService) Adopt(familyID, childID int64, species, name, ua string) (petView, int64, int64, *APIError) {
	if !ps.limiter.Allow(strconv.FormatInt(childID, 10)) {
		return petView{}, 0, 0, &APIError{Status: http.StatusTooManyRequests, Code: "rate_limited", Msg: "动作太频繁啦，歇一口气"}
	}
	sp, ok := pets.SpeciesByKey(species)
	if !ok {
		return petView{}, 0, 0, &APIError{Status: http.StatusUnprocessableEntity, Code: "bad_species", Msg: "物种只能是 chicken、duck、cat 或 dog"}
	}
	clean, ok := pets.ValidateName(name)
	if !ok {
		return petView{}, 0, 0, &APIError{Status: http.StatusUnprocessableEntity, Code: "invalid_name", Msg: "名字需 1-8 个字，不能含控制字符"}
	}

	fc := ps.store.Family(familyID)
	c := ps.store.Child(childID)
	c.Lock()
	defer c.Unlock()
	if fc == nil {
		return petView{}, 0, 0, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "家庭配置未加载"}
	}
	cost := fc.PetAdoptCost
	if c.Balance < cost {
		return petView{}, 0, 0, &APIError{Status: http.StatusConflict, Code: "insufficient_points", Msg: "积分不够啦"}
	}

	now := time.Now().UnixMilli()
	br, va, ok := pets.DrawCell(sp, pets.CellWeights(sp, pets.CellCounts(sp, c.Pets)))
	if !ok {
		return petView{}, 0, 0, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "抽取图鉴格失败"}
	}
	pa := pets.DrawPersonality()
	uuid := ledger.NewUUID()
	st := pets.NewState(uuid, sp.Key, br.Key, va.Key, pa.Key, clean, now)
	c.Pets = append(c.Pets, st)
	c.Balance -= cost
	bal := c.Balance
	ps.enqueue(ledger.PetOp{
		UUID: uuid, Action: "adopt",
		FamilyID: familyID, ChildID: childID,
		Delta: -cost, BalanceAfter: bal,
		UserAgent: ua, Pet: st, CreatedAt: now,
	})
	view := viewOf(st, pets.Derive(st, now))
	return view, bal, -cost, nil
}

// actDef 一种照料动作的定价 / 前置拦截 / 应用函数。
type actDef struct {
	code  string // 落盘 pet_action
	cost  func(*store.FamilyConfig) int64
	apply func(pets.State, pets.Derived, int64) pets.State
	block func(pets.Derived) (string, string) // 返回非空 code = 409 拦截（already_full / already_clean / not_sick）
}

// actDefs 三种照料：投喂仅当饱食 ≤ 60、洗澡仅当清洁 ≤ 60、治疗仅当生病（防刷成长）。
var actDefs = map[string]actDef{
	"feed": {
		code:  "feed",
		cost:  func(fc *store.FamilyConfig) int64 { return fc.PetFeedCost },
		apply: pets.ApplyFeed,
		block: func(d pets.Derived) (string, string) {
			if d.Satiety > 60 {
				return "already_full", "它吃饱啦，饿了再喂"
			}
			return "", ""
		},
	},
	"bath": {
		code:  "bath",
		cost:  func(fc *store.FamilyConfig) int64 { return fc.PetBathCost },
		apply: pets.ApplyBath,
		block: func(d pets.Derived) (string, string) {
			if d.Cleanliness > 60 {
				return "already_clean", "它很干净，不用洗"
			}
			return "", ""
		},
	},
	"treat": {
		code:  "treat",
		cost:  func(fc *store.FamilyConfig) int64 { return fc.PetTreatCost },
		apply: pets.ApplyTreat,
		block: func(d pets.Derived) (string, string) {
			if !d.Sick {
				return "not_sick", "它没生病，不用治"
			}
			return "", ""
		},
	},
}

// Act 照料指定宠物：限流 → 加锁 → 查目标宠物 → 家庭快照 → Derive → 前置条件 → 余额 →
// 动作即重锚、扣费入队；ua 是孩子设备 UA（账单行记录）。
func (ps *petService) Act(familyID, childID int64, petUUID, action, ua string) (petView, int64, int64, *APIError) {
	def, ok := actDefs[action]
	if !ok {
		return petView{}, 0, 0, &APIError{Status: http.StatusUnprocessableEntity, Code: "bad_action", Msg: "未知照料动作"}
	}
	if !ps.limiter.Allow(strconv.FormatInt(childID, 10)) {
		return petView{}, 0, 0, &APIError{Status: http.StatusTooManyRequests, Code: "rate_limited", Msg: "动作太频繁啦，歇一口气"}
	}

	fc := ps.store.Family(familyID)
	c := ps.store.Child(childID)
	c.Lock()
	defer c.Unlock()
	idx := findPetIndex(c.Pets, petUUID)
	if idx < 0 {
		return petView{}, 0, 0, &APIError{Status: http.StatusNotFound, Code: "pet_not_found", Msg: "找不到这只宠物"}
	}
	if fc == nil {
		return petView{}, 0, 0, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "家庭配置未加载"}
	}
	cost := def.cost(fc)
	now := time.Now().UnixMilli()
	st := c.Pets[idx]
	d := pets.Derive(st, now)
	if code, msg := def.block(d); code != "" {
		return petView{}, 0, 0, &APIError{Status: http.StatusConflict, Code: code, Msg: msg}
	}
	if c.Balance < cost {
		return petView{}, 0, 0, &APIError{Status: http.StatusConflict, Code: "insufficient_points", Msg: "积分不够啦"}
	}

	newState := def.apply(st, d, now)
	c.Pets[idx] = newState
	c.Balance -= cost
	bal := c.Balance
	ps.enqueue(ledger.PetOp{
		UUID: ledger.NewUUID(), Action: def.code,
		FamilyID: familyID, ChildID: childID,
		Delta: -cost, BalanceAfter: bal,
		UserAgent: ua, Pet: newState, CreatedAt: now,
	})
	view := viewOf(newState, pets.Derive(newState, now))
	return view, bal, -cost, nil
}

// reanchorTo 无数值效果的动作（改名）也按“动作即重锚”物化推导值：
// 身份字段原样保留，数值字段取 d，锚点更新为 now（与 pets.reanchor 同构）。
func reanchorTo(st pets.State, d pets.Derived, now int64) pets.State {
	st.Growth, st.Satiety, st.Cleanliness, st.Sick = d.Growth, d.Satiety, d.Cleanliness, d.Sick
	st.AnchorAt = now
	return st
}

// Rename 改名指定宠物：限流 → 名字 → 查目标宠物 → 重锚入队（Delta 0，不写账单行）。
func (ps *petService) Rename(familyID, childID int64, petUUID, name string) (petView, *APIError) {
	if !ps.limiter.Allow(strconv.FormatInt(childID, 10)) {
		return petView{}, &APIError{Status: http.StatusTooManyRequests, Code: "rate_limited", Msg: "动作太频繁啦，歇一口气"}
	}
	clean, ok := pets.ValidateName(name)
	if !ok {
		return petView{}, &APIError{Status: http.StatusUnprocessableEntity, Code: "invalid_name", Msg: "名字需 1-8 个字，不能含控制字符"}
	}

	c := ps.store.Child(childID)
	c.Lock()
	defer c.Unlock()
	idx := findPetIndex(c.Pets, petUUID)
	if idx < 0 {
		return petView{}, &APIError{Status: http.StatusNotFound, Code: "pet_not_found", Msg: "找不到这只宠物"}
	}
	now := time.Now().UnixMilli()
	newState := reanchorTo(c.Pets[idx], pets.Derive(c.Pets[idx], now), now)
	newState.Name = clean
	c.Pets[idx] = newState
	ps.enqueue(ledger.PetOp{
		UUID: ledger.NewUUID(), Action: "rename",
		FamilyID: familyID, ChildID: childID,
		BalanceAfter: c.Balance,
		Pet:          newState, CreatedAt: now,
	})
	view := viewOf(newState, pets.Derive(newState, now))
	return view, nil
}

// writePetActResp 领养 / 照料的统一响应：新视图 + 余额 + 账单摘要。
func writePetActResp(w http.ResponseWriter, view petView, bal, delta int64) {
	writeJSON(w, http.StatusOK, map[string]any{
		"pet": view, "balance": bal,
		"entry": map[string]any{"delta": delta, "balanceAfter": bal, "kind": "pet"},
	})
}

// GET /api/pet（child）：全部宠物列表 + 余额 + 定价（首页宠物卡与宠物页共用）。
func (s *server) handlePetGet(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	list, bal, prices, apiErr := s.pet.Get(sess.FamilyID, sess.UserID)
	if apiErr != nil {
		s.writeAPIErr(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pets": list, "balance": bal, "prices": prices})
}

// POST /api/pet/adopt（child）：{species, name} → 新宠物视图 + entry。
func (s *server) handlePetAdopt(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		Species string `json:"species"`
		Name    string `json:"name"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	view, bal, delta, apiErr := s.pet.Adopt(sess.FamilyID, sess.UserID, body.Species, body.Name, requestUserAgent(r))
	if apiErr != nil {
		s.writeAPIErr(w, apiErr)
		return
	}
	writePetActResp(w, view, bal, delta)
}

// handlePetAct 照料动作共用 handler（feed | bath | treat，目标宠物来自路径 {uuid}）。
func (s *server) handlePetAct(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := SessionFrom(r)
		view, bal, delta, apiErr := s.pet.Act(sess.FamilyID, sess.UserID, r.PathValue("uuid"), action, requestUserAgent(r))
		if apiErr != nil {
			s.writeAPIErr(w, apiErr)
			return
		}
		writePetActResp(w, view, bal, delta)
	}
}

// PATCH /api/pet/{uuid}（child）：{name} 改名 → {pet}。
func (s *server) handlePetRename(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	view, apiErr := s.pet.Rename(sess.FamilyID, sess.UserID, r.PathValue("uuid"), body.Name)
	if apiErr != nil {
		s.writeAPIErr(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pet": view})
}

// collectionVariant / collectionBreed / collectionSpecies 是图鉴骨架：
// 目录 36 格常驻，未发现的 discovered=false、bestStage=0。
type collectionVariant struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Rarity     int    `json:"rarity"`
	Discovered bool   `json:"discovered"`
	BestStage  int    `json:"bestStage"`
}

type collectionBreed struct {
	Key      string              `json:"key"`
	Name     string              `json:"name"`
	Variants []collectionVariant `json:"variants"`
}

type collectionSpecies struct {
	Key    string            `json:"key"`
	Name   string            `json:"name"`
	Breeds []collectionBreed `json:"breeds"`
}

// petCollection 图鉴（直接基于内存全部宠物实时推导，无需读库也没有 15ms 落盘滞后）。
// bestStage 按格取 max(StageOf(Derive(st, now).Growth))。
func (s *server) petCollection(childID int64) (any, *APIError) {
	c := s.deps.Store.Child(childID)
	c.Lock()
	list := append([]pets.State(nil), c.Pets...)
	c.Unlock()

	now := time.Now().UnixMilli()
	// key = species|breed|variant → 养到的最高阶段；map 里有 key 即 discovered
	best := map[string]int{}
	for _, st := range list {
		k := st.Species + "|" + st.Breed + "|" + st.Variant
		stg := pets.StageOf(pets.Derive(st, now).Growth)
		if cur, ok := best[k]; !ok || stg > cur {
			best[k] = stg
		}
	}

	catalog := []collectionSpecies{}
	for _, sp := range pets.Catalog() {
		node := collectionSpecies{Key: sp.Key, Name: sp.Name, Breeds: []collectionBreed{}}
		for _, br := range sp.Breeds {
			bn := collectionBreed{Key: br.Key, Name: br.Name, Variants: []collectionVariant{}}
			for _, v := range br.Variants {
				stg, ok := best[sp.Key+"|"+br.Key+"|"+v.Key]
				bn.Variants = append(bn.Variants, collectionVariant{
					Key: v.Key, Name: v.Name, Rarity: v.Rarity,
					Discovered: ok, BestStage: stg,
				})
			}
			node.Breeds = append(node.Breeds, bn)
		}
		catalog = append(catalog, node)
	}

	return map[string]any{"catalog": catalog}, nil
}

// GET /api/pet/collection（child）：36 格图鉴。
func (s *server) handlePetCollection(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	res, apiErr := s.petCollection(sess.UserID)
	if apiErr != nil {
		s.writeAPIErr(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
