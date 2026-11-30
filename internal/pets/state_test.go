package pets

import "testing"

// A 测试锚点时刻（Unix 毫秒）；msPerH 一小时的毫秒数。
const (
	A      = int64(1_730_000_000_000)
	msPerH = int64(3_600_000)
)

// full 造一个满状态锚点：NewState 之后把饱食 / 清洁手动置 100。
// 性格用空串（未知 key → DefaultProfile）：六个真实性格各改档案一个字段，无一是纯默认值。
func full() State {
	st := NewState("u", "cat", "orange", "common", "", "小白", A)
	st.Satiety = 100
	st.Cleanliness = 100
	return st
}

// anchorDerived 满状态在锚点时刻（或时钟倒退时）应冻结出的推导值。
func anchorDerived() Derived {
	return Derived{Satiety: 100, Cleanliness: 100, Growth: 0, Sick: false,
		Hunger: 0, Dirt: 0, Mood: "happy", Stage: 0}
}

func TestNewState(t *testing.T) {
	st := NewState("u2", "dog", "shiba", "rare", "clingy", "阿黄", A)
	if st.Satiety != 80 || st.Cleanliness != 80 || st.Growth != 0 || st.Sick {
		t.Errorf("NewState 初始值: Satiety=%d Cleanliness=%d Growth=%d Sick=%v, want 80/80/0/false",
			st.Satiety, st.Cleanliness, st.Growth, st.Sick)
	}
	if st.AnchorAt != A || st.AdoptedAt != A {
		t.Errorf("NewState 锚点: AnchorAt=%d AdoptedAt=%d, want 均为 %d", st.AnchorAt, st.AdoptedAt, A)
	}
	if st.UUID != "u2" || st.Species != "dog" || st.Breed != "shiba" || st.Variant != "rare" ||
		st.Personality != "clingy" || st.Name != "阿黄" {
		t.Errorf("NewState 身份字段: %+v", st)
	}
	// 领养一刻即应开心：饱食 / 清洁 80 都在警告线之上，未病、幼崽。
	if d := Derive(st, A); d.Hunger != 0 || d.Dirt != 0 || d.Sick || d.Mood != "happy" || d.Stage != 0 {
		t.Errorf("NewState 锚点 Derive: %+v", d)
	}
}

func TestDeriveAtAnchor(t *testing.T) {
	if got := Derive(full(), A); got != anchorDerived() {
		t.Errorf("Derive(full(), A) = %+v, want %+v", got, anchorDerived())
	}
}

func TestDeriveDecay(t *testing.T) {
	st := full()
	if d := Derive(st, A+24*msPerH); d.Satiety != 50 || d.Cleanliness != 67 {
		t.Errorf("+24h: Satiety=%d Cleanliness=%d, want 50/67", d.Satiety, d.Cleanliness)
	}
	if d := Derive(st, A+48*msPerH); d.Satiety != 0 {
		t.Errorf("+48h: Satiety=%d, want 0", d.Satiety)
	}
	if d := Derive(st, A+72*msPerH); d.Cleanliness != 0 {
		t.Errorf("+72h: Cleanliness=%d, want 0", d.Cleanliness)
	}
	// 十年不看：elapsed*100 不溢出，饱食 / 清洁钳到 0；期间 A+60h 必然生病，
	// 成长停在生病那一刻（healthyMs = 60h → 0 + 60h/2h = 30），不会一路涨满。
	tenYears := 10 * 365 * 24 * msPerH
	d := Derive(st, A+tenYears)
	if d.Satiety != 0 || d.Cleanliness != 0 {
		t.Errorf("+10y: Satiety=%d Cleanliness=%d, want 0/0", d.Satiety, d.Cleanliness)
	}
	if !d.Sick || d.Growth != 30 {
		t.Errorf("+10y: Sick=%v Growth=%d, want true/30", d.Sick, d.Growth)
	}
	// 同一时点把锚点成长垫到 170：被动 +30 触 GrowthMax 封顶，阶段成年。
	st2 := st
	st2.Growth = 170
	if d := Derive(st2, A+tenYears); d.Growth != GrowthMax || d.Stage != 4 {
		t.Errorf("+10y growth=170: Growth=%d Stage=%d, want 180/4", d.Growth, d.Stage)
	}
}

func TestDeriveClockBackwards(t *testing.T) {
	if got := Derive(full(), A-3600_000); got != anchorDerived() {
		t.Errorf("Derive(full(), A-1h) = %+v, want %+v（时钟倒退应冻结在锚点值）", got, anchorDerived())
	}
}

func TestSickWindow(t *testing.T) {
	// 满状态：饱食 48h 触 0，加 12h 宽限 → A+60h 生病。
	if d := Derive(full(), A+60*msPerH-1); d.Sick {
		t.Errorf("A+60h-1: Sick=true, want false")
	}
	if d := Derive(full(), A+60*msPerH); !d.Sick {
		t.Errorf("A+60h: Sick=false, want true")
	}
	// 锚点即饱食 0：宽限 12h → A+12h 生病。
	st := full()
	st.Satiety = 0
	if d := Derive(st, A+12*msPerH-1); d.Sick {
		t.Errorf("satiety=0, A+12h-1: Sick=true, want false")
	}
	if d := Derive(st, A+12*msPerH); !d.Sick {
		t.Errorf("satiety=0, A+12h: Sick=false, want true")
	}
	// 锚点即清洁 0：同样 12h。
	st = full()
	st.Cleanliness = 0
	if d := Derive(st, A+12*msPerH-1); d.Sick {
		t.Errorf("cleanliness=0, A+12h-1: Sick=true, want false")
	}
	if d := Derive(st, A+12*msPerH); !d.Sick {
		t.Errorf("cleanliness=0, A+12h: Sick=false, want true")
	}
}

func TestSickStickyAndNoPassive(t *testing.T) {
	st := full()
	st.Sick = true
	d := Derive(st, A+10*msPerH)
	if !d.Sick {
		t.Errorf("Sick 列为 true 时派生 Sick 仍应 true")
	}
	if d.Growth != st.Growth {
		t.Errorf("生病期间成长应停在锚点值：got %d, want %d", d.Growth, st.Growth)
	}
	if d.Mood != "sick" {
		t.Errorf("Mood=%q, want sick", d.Mood)
	}
}

func TestGrowthPauseOnMidSickness(t *testing.T) {
	st := full()
	st.Satiety = 50
	st.Cleanliness = 100
	// 饱食 50 → 24h 触 0，加 12h 宽限 → A+36h 生病。
	if d := Derive(st, A+12*msPerH); d.Growth != 6 {
		t.Errorf("A+12h: Growth=%d, want 6（尚未生病，正常被动成长）", d.Growth)
	}
	if d := Derive(st, A+48*msPerH); d.Growth != 18 || !d.Sick {
		t.Errorf("A+48h: Growth=%d Sick=%v, want 18/true（healthyMs=T-A=36h）", d.Growth, d.Sick)
	}
}

func TestStageLevelsMood(t *testing.T) {
	for _, tc := range []struct {
		growth int64
		want   int
	}{{35, 0}, {36, 1}, {71, 1}, {72, 2}, {119, 2}, {120, 3}, {167, 3}, {168, 4}, {180, 4}} {
		if got := StageOf(tc.growth); got != tc.want {
			t.Errorf("StageOf(%d)=%d, want %d", tc.growth, got, tc.want)
		}
	}
	for stage, want := range []string{"幼崽", "幼年", "少年", "青年", "成年"} {
		if got := StageName(stage); got != want {
			t.Errorf("StageName(%d)=%q, want %q", stage, got, want)
		}
	}
	for _, tc := range []struct {
		v    int64
		want int
	}{{40, 0}, {39, 1}, {15, 1}, {14, 2}} {
		if got := LevelOf(tc.v); got != tc.want {
			t.Errorf("LevelOf(%d)=%d, want %d", tc.v, got, tc.want)
		}
	}
	// 饿优先于脏。
	st := full()
	st.Satiety = 30
	st.Cleanliness = 20
	if d := Derive(st, A); d.Mood != "hungry" {
		t.Errorf("satiety=30 clean=20: Mood=%q, want hungry", d.Mood)
	}
	// 只脏 → dirty。
	st = full()
	st.Satiety = 80
	st.Cleanliness = 20
	if d := Derive(st, A); d.Mood != "dirty" {
		t.Errorf("satiety=80 clean=20: Mood=%q, want dirty", d.Mood)
	}
	// 病优先于饿 / 脏。
	st = full()
	st.Satiety = 30
	st.Cleanliness = 20
	st.Sick = true
	if d := Derive(st, A); d.Mood != "sick" {
		t.Errorf("sick 时 Mood=%q, want sick", d.Mood)
	}
}

func TestApplyEffects(t *testing.T) {
	// 默认性格（空串）：投喂 +40 饱食 +4 成长，其余数值取 d，锚点更新，身份字段原样。
	got := ApplyFeed(full(), Derived{Satiety: 30, Growth: 10, Cleanliness: 55}, A+1)
	if got.Satiety != 70 || got.Growth != 14 || got.Cleanliness != 55 {
		t.Errorf("ApplyFeed 默认: Satiety=%d Growth=%d Cleanliness=%d, want 70/14/55",
			got.Satiety, got.Growth, got.Cleanliness)
	}
	if got.AnchorAt != A+1 {
		t.Errorf("ApplyFeed 后 AnchorAt=%d, want %d", got.AnchorAt, A+1)
	}
	if got.UUID != "u" || got.Name != "小白" || got.Species != "cat" || got.Breed != "orange" ||
		got.Variant != "common" || got.Personality != "" || got.AdoptedAt != A {
		t.Errorf("ApplyFeed 应原样保留身份字段: %+v", got)
	}
	// glutton：投喂 +60。
	st := full()
	st.Personality = "glutton"
	if got := ApplyFeed(st, Derived{Satiety: 30, Growth: 10}, A+1); got.Satiety != 90 {
		t.Errorf("ApplyFeed glutton: Satiety=%d, want 90", got.Satiety)
	}
	// clingy：照料额外 +2。
	st = full()
	st.Personality = "clingy"
	if got := ApplyFeed(st, Derived{Satiety: 30, Growth: 10}, A+1); got.Growth != 16 {
		t.Errorf("ApplyFeed clingy: Growth=%d, want 16", got.Growth)
	}
	// 洗澡：清洁 → 100、成长 +3。
	if got := ApplyBath(full(), Derived{Satiety: 30, Growth: 10}, A+1); got.Cleanliness != 100 || got.Growth != 13 {
		t.Errorf("ApplyBath 默认: Cleanliness=%d Growth=%d, want 100/13", got.Cleanliness, got.Growth)
	}
	st = full()
	st.Personality = "clingy"
	if got := ApplyBath(st, Derived{Satiety: 30, Growth: 10}, A+1); got.Growth != 15 {
		t.Errorf("ApplyBath clingy: Growth=%d, want 15", got.Growth)
	}
	// 治疗：解除生病、成长 +2。
	st = full()
	st.Sick = true
	if got := ApplyTreat(st, Derived{Satiety: 30, Growth: 10}, A+1); got.Sick || got.Growth != 12 {
		t.Errorf("ApplyTreat 默认: Sick=%v Growth=%d, want false/12", got.Sick, got.Growth)
	}
	st = full()
	st.Personality = "clingy"
	st.Sick = true
	if got := ApplyTreat(st, Derived{Satiety: 30, Growth: 10}, A+1); got.Sick || got.Growth != 14 {
		t.Errorf("ApplyTreat clingy: Sick=%v Growth=%d, want false/14", got.Sick, got.Growth)
	}
}

func TestPersonalityDerive(t *testing.T) {
	// calm：饱食 64h 衰减——48h 处 100−48/64×100=25，32h 处 50。
	st := full()
	st.Personality = "calm"
	if d := Derive(st, A+48*msPerH); d.Satiety != 25 {
		t.Errorf("calm +48h: Satiety=%d, want 25", d.Satiety)
	}
	if d := Derive(st, A+32*msPerH); d.Satiety != 50 {
		t.Errorf("calm +32h: Satiety=%d, want 50", d.Satiety)
	}
	// tough：宽限 24h——饱食 0 锚点在 A+24h 生病。
	st = full()
	st.Personality = "tough"
	st.Satiety = 0
	if d := Derive(st, A+24*msPerH-1); d.Sick {
		t.Errorf("tough A+24h-1: Sick=true, want false")
	}
	if d := Derive(st, A+24*msPerH); !d.Sick {
		t.Errorf("tough A+24h: Sick=false, want true")
	}
	// tidy：清洁 96h——72h 处 100−72/96×100=25。
	st = full()
	st.Personality = "tidy"
	if d := Derive(st, A+72*msPerH); d.Cleanliness != 25 {
		t.Errorf("tidy +72h: Cleanliness=%d, want 25", d.Cleanliness)
	}
	// lively：被动每 90min——A+90min 成长 +1。
	st = full()
	st.Personality = "lively"
	if d := Derive(st, A+90*60_000); d.Growth != 1 {
		t.Errorf("lively +90min: Growth=%d, want 1", d.Growth)
	}
}
