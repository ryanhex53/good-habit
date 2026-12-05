package pets

// State 宠物锚点状态：DB pets 行与内存 ChildAcct.Pets 共用的形状。
// 只存锚点（growth/satiety/cleanliness/sick/anchor_at），任意时刻状态由 Derive 惰性推导（设计文档 §6.1）。
type State struct {
	UUID, Species, Breed, Variant, Personality, Name string
	Growth, Satiety, Cleanliness                     int64
	Sick                                             bool
	AnchorAt, AdoptedAt                              int64 // Unix 毫秒
}

// Derived 是 Derive 在某一时刻算出的全部展示 / 结算值，JSON 视图只消费这些。
type Derived struct {
	Satiety, Cleanliness, Growth int64
	Sick                         bool
	Hunger, Dirt                 int    // 0 正常 / 1 警告 / 2 严重
	Mood                         string // sick | hungry | dirty | happy
	Stage                        int    // 0 幼崽 / 1 幼年 / 2 少年 / 3 青年 / 4 成年
}

// 阈值常量（设计文档 §4.2/§4.3；阶段 5 档见 §16.1）。
const (
	GrowthMax int64 = 180 // 成长封顶
	Stage1    int64 = 36  // ≥36 进幼年
	Stage2    int64 = 72  // ≥72 进少年
	Stage3    int64 = 120 // ≥120 进青年
	Stage4    int64 = 168 // ≥168 进成年

	WarnLevel   int64 = 40 // 低于此值出 1 级警告
	SevereLevel int64 = 15 // 低于此值出 2 级严重
)

// ProfileOf 性格 → 结算档案；未知 key（含空串）一律回落默认档案。
func ProfileOf(personality string) Profile {
	if p, ok := PersonalityByKey(personality); ok {
		return p.Profile
	}
	return DefaultProfile()
}

// NewState 领养建档：饱食 80、清洁 80、成长 0、未生病，锚点即领养时刻。
func NewState(uuid, species, breed, variant, personality, name string, now int64) State {
	return State{
		UUID:        uuid,
		Species:     species,
		Breed:       breed,
		Variant:     variant,
		Personality: personality,
		Name:        name,
		Satiety:     80,
		Cleanliness: 80,
		AnchorAt:    now,
		AdoptedAt:   now,
	}
}

// Derive 按锚点推导 now 时刻的全部状态（设计文档 §6.1 公式逐字实现）。
// 全程 int64 整除向下取整；时钟倒退（now < AnchorAt）时 elapsed=0，状态冻结在锚点值。
// 生病触发时刻 T 只依赖锚点：饱食 / 清洁谁先触 0，再加宽限期。
func Derive(st State, now int64) Derived {
	p := ProfileOf(st.Personality)
	elapsed := now - st.AnchorAt
	if elapsed < 0 {
		elapsed = 0
	}
	satiety := st.Satiety - elapsed*100/p.SatietyDecayMs
	if satiety < 0 {
		satiety = 0
	}
	clean := st.Cleanliness - elapsed*100/p.CleanDecayMs
	if clean < 0 {
		clean = 0
	}
	tzSatiety := st.AnchorAt + st.Satiety*p.SatietyDecayMs/100
	tzClean := st.AnchorAt + st.Cleanliness*p.CleanDecayMs/100
	tZero := tzSatiety
	if tzClean < tZero {
		tZero = tzClean
	}
	tSick := tZero + p.SickGraceMs
	sick := st.Sick || (st.AnchorAt < tSick && tSick <= now)
	// 健康时长：列里已病 → 0；本窗口内才病到 → 只算到生病那一刻；一直健康 → 全部 elapsed。
	healthyMs := int64(0)
	switch {
	case st.Sick:
		healthyMs = 0
	case sick:
		healthyMs = tSick - st.AnchorAt
	default:
		healthyMs = elapsed
	}
	growth := min(st.Growth+healthyMs/p.PassiveMs, GrowthMax)
	hunger := LevelOf(satiety)
	dirt := LevelOf(clean)
	mood := "happy"
	switch {
	case sick:
		mood = "sick"
	case hunger > 0:
		mood = "hungry"
	case dirt > 0:
		mood = "dirty"
	}
	return Derived{
		Satiety:     satiety,
		Cleanliness: clean,
		Growth:      growth,
		Sick:        sick,
		Hunger:      hunger,
		Dirt:        dirt,
		Mood:        mood,
		Stage:       StageOf(growth),
	}
}

// StageOf 成长值 → 阶段：≥168 成年、≥120 青年、≥72 少年、≥36 幼年、否则幼崽。
func StageOf(growth int64) int {
	switch {
	case growth >= Stage4:
		return 4
	case growth >= Stage3:
		return 3
	case growth >= Stage2:
		return 2
	case growth >= Stage1:
		return 1
	default:
		return 0
	}
}

// StageName 阶段展示名；未知值返回空串。
func StageName(stage int) string {
	switch stage {
	case 0:
		return "幼崽"
	case 1:
		return "幼年"
	case 2:
		return "少年"
	case 3:
		return "青年"
	case 4:
		return "成年"
	default:
		return ""
	}
}

// LevelOf 数值 → 警告级别：<15 严重、<40 警告、否则正常。
func LevelOf(v int64) int {
	switch {
	case v < SevereLevel:
		return 2
	case v < WarnLevel:
		return 1
	default:
		return 0
	}
}

// reanchor 动作即重锚：身份字段原样保留，数值字段取应用效果后的 d，锚点更新为 now。
func reanchor(st State, d Derived, now int64) State {
	return State{
		UUID:        st.UUID,
		Species:     st.Species,
		Breed:       st.Breed,
		Variant:     st.Variant,
		Personality: st.Personality,
		Name:        st.Name,
		Growth:      d.Growth,
		Satiety:     d.Satiety,
		Cleanliness: d.Cleanliness,
		Sick:        d.Sick,
		AnchorAt:    now,
		AdoptedAt:   st.AdoptedAt,
	}
}

// ApplyFeed 投喂：饱食 min(100, d.Satiety+FeedGain)、成长 min(180, d.Growth+4+CareGrowth)，其余取 d。
func ApplyFeed(st State, d Derived, now int64) State {
	p := ProfileOf(st.Personality)
	d.Satiety = min(d.Satiety+p.FeedGain, 100)
	d.Growth = min(d.Growth+4+p.CareGrowth, GrowthMax)
	return reanchor(st, d, now)
}

// ApplyBath 洗澡：清洁 → 100、成长 min(180, d.Growth+3+CareGrowth)，其余取 d。
func ApplyBath(st State, d Derived, now int64) State {
	p := ProfileOf(st.Personality)
	d.Cleanliness = 100
	d.Growth = min(d.Growth+3+p.CareGrowth, GrowthMax)
	return reanchor(st, d, now)
}

// ApplyTreat 治疗：解除生病、成长 min(180, d.Growth+2+CareGrowth)，其余取 d。
func ApplyTreat(st State, d Derived, now int64) State {
	p := ProfileOf(st.Personality)
	d.Sick = false
	d.Growth = min(d.Growth+2+p.CareGrowth, GrowthMax)
	return reanchor(st, d, now)
}
