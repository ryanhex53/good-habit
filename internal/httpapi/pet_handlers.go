package httpapi

import (
	"database/sql"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"good-habit/internal/ledger"
	"good-habit/internal/pets"
	"good-habit/internal/ratelimit"
	"good-habit/internal/store"
)

// petView 是孩子端宠物视图（设计文档 §6.6，JSON 字段名逐字 camelCase；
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

// Get 读当前宠物视图 + 余额 + 定价。纯内存推导，不 Flush：动作响应自带完整新状态，
// 前端不必立刻重读（15ms 级滞后与账单页一致）。
func (ps *petService) Get(familyID, childID int64) (*petView, int64, petPrices, *APIError) {
	prices := petPricesOf(ps.store.Family(familyID))
	c := ps.store.Child(childID)
	c.Lock()
	bal := c.Balance
	var st *pets.State
	if c.Pet != nil {
		s := *c.Pet
		st = &s
	}
	c.Unlock()
	if st == nil {
		return nil, bal, prices, nil
	}
	v := viewOf(*st, pets.Derive(*st, time.Now().UnixMilli()))
	return &v, bal, prices, nil
}

// Adopt 领养：物种 → 名字 → 加锁 → 一次一只 → 家庭快照在 → 余额够 →
// 抽品种/毛色/性格建档、扣费入队（校验顺序逐字按 brief）；ua 是孩子设备 UA（账单行记录）。
func (ps *petService) Adopt(familyID, childID int64, species, name, ua string) (petView, int64, int64, *APIError) {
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
	if c.Pet != nil {
		return petView{}, 0, 0, &APIError{Status: http.StatusConflict, Code: "pet_exists", Msg: "已经有宠物啦，一次只能养一只"}
	}
	if fc == nil {
		return petView{}, 0, 0, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "家庭配置未加载"}
	}
	cost := fc.PetAdoptCost
	if c.Balance < cost {
		return petView{}, 0, 0, &APIError{Status: http.StatusConflict, Code: "insufficient_points", Msg: "积分不够啦"}
	}

	now := time.Now().UnixMilli()
	br := pets.DrawBreed(sp)
	va := pets.DrawVariant(br)
	pa := pets.DrawPersonality()
	uuid := ledger.NewUUID()
	st := pets.NewState(uuid, sp.Key, br.Key, va.Key, pa.Key, clean, now)
	c.Pet = &st
	c.Balance -= cost
	bal := c.Balance
	ps.enqueue(ledger.PetOp{
		UUID: uuid, Action: "adopt",
		FamilyID: familyID, ChildID: childID,
		Delta: -cost, BalanceAfter: bal,
		UserAgent: ua, Pet: st, CreatedAt: now,
	})
	view := viewOf(*c.Pet, pets.Derive(*c.Pet, now))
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

// Act 照料：限流 → 加锁 → 无宠物 → 家庭快照 → Derive → 前置条件 → 余额 →
// 动作即重锚、扣费入队（校验顺序逐字按 brief）；ua 是孩子设备 UA（账单行记录）。
func (ps *petService) Act(familyID, childID int64, action, ua string) (petView, int64, int64, *APIError) {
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
	if c.Pet == nil {
		return petView{}, 0, 0, &APIError{Status: http.StatusConflict, Code: "no_pet", Msg: "还没有宠物，先去领养一只吧"}
	}
	if fc == nil {
		return petView{}, 0, 0, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "家庭配置未加载"}
	}
	cost := def.cost(fc)
	now := time.Now().UnixMilli()
	st := *c.Pet
	d := pets.Derive(st, now)
	if code, msg := def.block(d); code != "" {
		return petView{}, 0, 0, &APIError{Status: http.StatusConflict, Code: code, Msg: msg}
	}
	if c.Balance < cost {
		return petView{}, 0, 0, &APIError{Status: http.StatusConflict, Code: "insufficient_points", Msg: "积分不够啦"}
	}

	newState := def.apply(st, d, now)
	c.Pet = &newState
	c.Balance -= cost
	bal := c.Balance
	ps.enqueue(ledger.PetOp{
		UUID: ledger.NewUUID(), Action: def.code,
		FamilyID: familyID, ChildID: childID,
		Delta: -cost, BalanceAfter: bal,
		UserAgent: ua, Pet: newState, CreatedAt: now,
	})
	view := viewOf(*c.Pet, pets.Derive(*c.Pet, now))
	return view, bal, -cost, nil
}

// reanchorTo 无数值效果的动作（改名 / 送去乐园）也按“动作即重锚”物化推导值：
// 身份字段原样保留，数值字段取 d，锚点更新为 now（与 pets.reanchor 同构）。
func reanchorTo(st pets.State, d pets.Derived, now int64) pets.State {
	st.Growth, st.Satiety, st.Cleanliness, st.Sick = d.Growth, d.Satiety, d.Cleanliness, d.Sick
	st.AnchorAt = now
	return st
}

// Rename 改名：限流 → 名字 → 无宠物 → 重锚入队（Delta 0，不写账单行）。
func (ps *petService) Rename(familyID, childID int64, name string) (petView, *APIError) {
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
	if c.Pet == nil {
		return petView{}, &APIError{Status: http.StatusConflict, Code: "no_pet", Msg: "还没有宠物，先去领养一只吧"}
	}
	now := time.Now().UnixMilli()
	newState := reanchorTo(*c.Pet, pets.Derive(*c.Pet, now), now)
	newState.Name = clean
	c.Pet = &newState
	ps.enqueue(ledger.PetOp{
		UUID: ledger.NewUUID(), Action: "rename",
		FamilyID: familyID, ChildID: childID,
		BalanceAfter: c.Balance,
		Pet:          newState, CreatedAt: now,
	})
	view := viewOf(*c.Pet, pets.Derive(*c.Pet, now))
	return view, nil
}

// Release 送去宠物乐园：限流 → 无宠物 → 物化推导值归档入队、清空当前宠物
// （免费、任何阶段可做；前端随后重取 collection，故响应后由 handler 做 Flush 屏障）。
func (ps *petService) Release(familyID, childID int64) (int64, *APIError) {
	if !ps.limiter.Allow(strconv.FormatInt(childID, 10)) {
		return 0, &APIError{Status: http.StatusTooManyRequests, Code: "rate_limited", Msg: "动作太频繁啦，歇一口气"}
	}

	c := ps.store.Child(childID)
	c.Lock()
	defer c.Unlock()
	if c.Pet == nil {
		return 0, &APIError{Status: http.StatusConflict, Code: "no_pet", Msg: "还没有宠物，先去领养一只吧"}
	}
	now := time.Now().UnixMilli()
	newState := reanchorTo(*c.Pet, pets.Derive(*c.Pet, now), now)
	ps.enqueue(ledger.PetOp{
		UUID: ledger.NewUUID(), Action: "release",
		FamilyID: familyID, ChildID: childID,
		BalanceAfter: c.Balance,
		Pet:          newState, ReleasedAt: now, CreatedAt: now,
	})
	c.Pet = nil
	return c.Balance, nil
}

// writePetActResp 领养 / 照料的统一响应：新视图 + 余额 + 账单摘要。
func writePetActResp(w http.ResponseWriter, view petView, bal, delta int64) {
	writeJSON(w, http.StatusOK, map[string]any{
		"pet": view, "balance": bal,
		"entry": map[string]any{"delta": delta, "balanceAfter": bal, "kind": "pet"},
	})
}

// GET /api/pet（child）：当前宠物 + 余额 + 定价（首页宠物卡与宠物页共用）。
func (s *server) handlePetGet(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	pet, bal, prices, apiErr := s.pet.Get(sess.FamilyID, sess.UserID)
	if apiErr != nil {
		s.writeAPIErr(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pet": pet, "balance": bal, "prices": prices})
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

// handlePetAct 照料动作共用 handler（feed | bath | treat，无 body）。
func (s *server) handlePetAct(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := SessionFrom(r)
		view, bal, delta, apiErr := s.pet.Act(sess.FamilyID, sess.UserID, action, requestUserAgent(r))
		if apiErr != nil {
			s.writeAPIErr(w, apiErr)
			return
		}
		writePetActResp(w, view, bal, delta)
	}
}

// PATCH /api/pet（child）：{name} 改名 → {pet}。
func (s *server) handlePetRename(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	var body struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	view, apiErr := s.pet.Rename(sess.FamilyID, sess.UserID, body.Name)
	if apiErr != nil {
		s.writeAPIErr(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pet": view})
}

// POST /api/pet/release（child）：送去乐园 → {pet: null, balance}。
// 响应前先 Flush 屏障：前端随后重取 collection，必须立刻看到刚入队的归档行。
func (s *server) handlePetRelease(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	bal, apiErr := s.pet.Release(sess.FamilyID, sess.UserID)
	if apiErr != nil {
		s.writeAPIErr(w, apiErr)
		return
	}
	if s.deps.Flush != nil {
		if err := s.deps.Flush(); err != nil {
			slog.Warn("release Flush 失败", "err", err, "child_id", sess.UserID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"pet": nil, "balance": bal})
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

// albumItem 是纪念册一条（§6.6 形状；毛色 / 性格展示名从目录补齐）。
type albumItem struct {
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

// petCollection 图鉴 + 纪念册（ReadDB 只读，不持孩子锁查库）。
// bestStage 按格取 max(StageOf(growth))；正在养的那只 DB 行停在动作锚点，
// 成长值改用内存推导值（持 child.mu 读 Pet），图鉴进度才跟得上被动成长。
func (s *server) petCollection(childID int64) (any, *APIError) {
	var curGrowth int64
	c := s.deps.Store.Child(childID)
	c.Lock()
	if c.Pet != nil {
		curGrowth = pets.Derive(*c.Pet, time.Now().UnixMilli()).Growth
	}
	c.Unlock()

	// key = species|breed|variant → 养到的最高阶段；map 里有 key 即 discovered
	best := map[string]int{}
	rows, err := s.deps.DBs.Read.Query(
		"SELECT species, breed, variant, growth, released_at FROM pets WHERE child_id=? ORDER BY id", childID)
	if err != nil {
		return nil, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "查图鉴失败"}
	}
	for rows.Next() {
		var species, breed, variant string
		var growth int64
		var released sql.NullInt64
		if err := rows.Scan(&species, &breed, &variant, &growth, &released); err != nil {
			rows.Close()
			return nil, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "读图鉴失败"}
		}
		if !released.Valid {
			growth = curGrowth // 未归档那只：用内存推导值
		}
		k := species + "|" + breed + "|" + variant
		// 有行即 discovered：阶段为 0 也要把 key 放进 map（不能只比大小——读缺失 key 得 0 不会写入）
		st := pets.StageOf(growth)
		if cur, ok := best[k]; !ok || st > cur {
			best[k] = st
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "读图鉴失败"}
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

	album := []albumItem{}
	arows, err := s.deps.DBs.Read.Query(
		`SELECT uuid, name, species, breed, variant, personality, growth, adopted_at, released_at
		 FROM pets WHERE child_id=? AND released_at IS NOT NULL
		 ORDER BY released_at DESC, id DESC LIMIT 200`, childID)
	if err != nil {
		return nil, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "查纪念册失败"}
	}
	for arows.Next() {
		var it albumItem
		var species, breed, variant, personality string
		if err := arows.Scan(&it.UUID, &it.Name, &species, &breed, &variant, &personality,
			&it.Growth, &it.AdoptedAt, &it.ReleasedAt); err != nil {
			arows.Close()
			return nil, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "读纪念册失败"}
		}
		sp, _ := pets.SpeciesByKey(species)
		br, _ := pets.BreedByKey(species, breed)
		va, _ := pets.VariantByKey(species, breed, variant)
		pa, _ := pets.PersonalityByKey(personality)
		it.Species, it.SpeciesName = species, sp.Name
		it.Breed, it.BreedName = breed, br.Name
		it.Variant, it.VariantName, it.Rarity = variant, va.Name, va.Rarity
		it.Personality, it.PersonalityName = personality, pa.Name
		it.Stage = pets.StageOf(it.Growth)
		it.StageName = pets.StageName(it.Stage)
		album = append(album, it)
	}
	arows.Close()
	if err := arows.Err(); err != nil {
		return nil, &APIError{Status: http.StatusInternalServerError, Code: "internal", Msg: "读纪念册失败"}
	}

	return map[string]any{"catalog": catalog, "album": album}, nil
}

// GET /api/pet/collection（child）：图鉴 + 纪念册（图鉴弹窗与送走后调用）。
func (s *server) handlePetCollection(w http.ResponseWriter, r *http.Request) {
	sess, _ := SessionFrom(r)
	res, apiErr := s.petCollection(sess.UserID)
	if apiErr != nil {
		s.writeAPIErr(w, apiErr)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
