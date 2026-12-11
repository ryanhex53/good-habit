package httpapi

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"good-habit/internal/auth"
	"good-habit/internal/config"
	"good-habit/internal/ledger"
	"good-habit/internal/pets"
	"good-habit/internal/store"
)

type achChild struct {
	ChildID    int64  `json:"childId"`
	AchievedAt *int64 `json:"achievedAt"`
	Progress   int64  `json:"progress"`
	Applicable bool   `json:"applicable"`
}

type achOne struct {
	ID                 int64      `json:"id"`
	Title              string     `json:"title"`
	ConditionType      string     `json:"conditionType"`
	ConditionValue     int64      `json:"conditionValue"`
	RefRewardItemID    *int64     `json:"refRewardItemId"`
	RefRewardItemTitle *string    `json:"refRewardItemTitle"`
	RefSpecies         *string    `json:"refSpecies"`
	RewardPoints       int64      `json:"rewardPoints"`
	Active             bool       `json:"active"`
	Summary            string     `json:"summary"`
	Children           []achChild `json:"children"`
}

// mkAchievement 建一个成就；非 200 直接 Fatal。
func mkAchievement(t *testing.T, h http.Handler, pc *http.Cookie, body map[string]any) achOne {
	t.Helper()
	rr := doJSON(h, "POST", "/api/achievements", body, pc)
	if rr.Code != 200 {
		t.Fatalf("建成就 = %d %s", rr.Code, rr.Body.String())
	}
	var a achOne
	unmarshalTo(t, rr, &a)
	return a
}

func TestAchievementCRUD(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achcrud")
	pc := parentCookie(p.Token)
	it := mkItem(t, h, pc, "刷牙", 5)

	a := mkAchievement(t, h, pc, map[string]any{
		"title": "刷牙小达人", "conditionType": "item_count",
		"conditionValue": 10, "refRewardItemId": it.ID, "rewardPoints": 20,
	})
	if a.ID == 0 || a.Summary != "累计获得「刷牙」10 次" || a.RefRewardItemID == nil ||
		*a.RefRewardItemID != it.ID || a.RefRewardItemTitle == nil || *a.RefRewardItemTitle != "刷牙" {
		t.Errorf("create 响应不符: %+v", a)
	}
	fc := deps.Store.Family(p.FamilyID)
	if fc == nil || len(fc.Achievements) != 1 || fc.Achievements[0].Title != "刷牙小达人" ||
		fc.Achievements[0].RefRewardItemTitle != "刷牙" || !fc.Achievements[0].Active {
		t.Errorf("快照未载入成就: %+v", fc)
	}

	// 改名称 / N / 奖励：条件不动
	rr := doJSON(h, "PATCH", apiPath("achievements", a.ID), map[string]any{
		"title": "护牙卫士", "conditionValue": 5, "rewardPoints": 30,
	}, pc)
	if rr.Code != 200 {
		t.Fatalf("patch = %d %s", rr.Code, rr.Body.String())
	}
	var b achOne
	unmarshalTo(t, rr, &b)
	if b.Title != "护牙卫士" || b.ConditionValue != 5 || b.RewardPoints != 30 ||
		b.ConditionType != "item_count" || b.Summary != "累计获得「刷牙」5 次" {
		t.Errorf("patch 后不符: %+v", b)
	}

	// 停用 → 软删 → 响应与快照仍是 active=false（行保留）
	doJSON(h, "PATCH", apiPath("achievements", a.ID), map[string]any{"active": false}, pc)
	rr = doJSON(h, "DELETE", apiPath("achievements", a.ID), nil, pc)
	if rr.Code != 200 {
		t.Fatalf("delete = %d %s", rr.Code, rr.Body.String())
	}
	unmarshalTo(t, rr, &b)
	if b.Active {
		t.Errorf("软删后应 active=false: %+v", b)
	}
	if fc := deps.Store.Family(p.FamilyID); fc == nil || len(fc.Achievements) != 1 || fc.Achievements[0].Active {
		t.Errorf("软删后快照应仍含该成就且 Active=false: %+v", fc)
	}

	// 其余四种条件的摘要
	for _, c := range []struct {
		body map[string]any
		want string
	}{
		{map[string]any{"title": "猫", "conditionType": "adult_pets", "conditionValue": 3, "rewardPoints": 1}, "养到成年 3 只"},
		{map[string]any{"title": "分", "conditionType": "total_earn_points", "conditionValue": 200, "rewardPoints": 1}, "累计得分 200 分"},
		{map[string]any{"title": "鸡", "conditionType": "collection_adult", "conditionValue": 3, "refSpecies": "chicken", "rewardPoints": 1}, "把小鸡的全部 3 种都养到成年"},
		{map[string]any{"title": "猫格", "conditionType": "collection_adopted", "conditionValue": 15, "refSpecies": "cat", "rewardPoints": 1}, "集齐小猫的全部 15 种"},
		{map[string]any{"title": "猫格5", "conditionType": "collection_adopted", "conditionValue": 5, "refSpecies": "cat", "rewardPoints": 1}, "集齐小猫的 5 种（领养到即算）"},
		{map[string]any{"title": "多种", "conditionType": "species_collection_adopted", "conditionValue": 4, "rewardPoints": 1}, "集齐全部 4 个物种的图鉴（领养到即算）"},
		{map[string]any{"title": "多种2", "conditionType": "species_collection_adult", "conditionValue": 2, "rewardPoints": 1}, "集齐任意 2 个物种的图鉴（养到成年）"},
		{map[string]any{"title": "领", "conditionType": "adopted_pets", "conditionValue": 3, "rewardPoints": 1}, "领养 3 只"},
	} {
		if got := mkAchievement(t, h, pc, c.body).Summary; got != c.want {
			t.Errorf("summary = %q, want %q", got, c.want)
		}
	}

	// 30 个 emoji 的名称可用（Review Focus 2；31 个与控制字符见校验测试）
	ok := mkAchievement(t, h, pc, map[string]any{
		"title": strings.Repeat("🐶", 30), "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 1,
	})
	if ok.Title != strings.Repeat("🐶", 30) {
		t.Errorf("30 个 emoji 的名称应原样保留: %q", ok.Title)
	}
}

func TestAchievementValidation(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achval")
	pc := parentCookie(p.Token)
	it := mkItem(t, h, pc, "刷牙", 5)
	off := mkItem(t, h, pc, "已停项", 5)
	doJSON(h, "PATCH", apiPath("reward-items", off.ID), map[string]any{"active": false}, pc)
	other := regParent(t, svc, "achvalx")
	foreign := mkItem(t, h, parentCookie(other.Token), "别家的项", 5)

	body := func(kv map[string]any) map[string]any {
		m := map[string]any{"title": "名称", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 1}
		maps.Copy(m, kv)
		return m
	}
	for _, c := range []struct {
		name string
		body map[string]any
		code string
	}{
		{"空名称", body(map[string]any{"title": "  "}), "invalid_title"},
		{"31 字", body(map[string]any{"title": strings.Repeat("字", 31)}), "invalid_title"},
		{"含换行", body(map[string]any{"title": "刷\n牙"}), "invalid_title"},
		{"奖励为 0", body(map[string]any{"rewardPoints": 0}), "invalid_reward_points"},
		{"奖励超 10 万", body(map[string]any{"rewardPoints": 100001}), "invalid_reward_points"},
		{"未知类型", body(map[string]any{"conditionType": "bogus"}), "invalid_condition_type"},
		{"N 为 0", body(map[string]any{"conditionValue": 0}), "invalid_condition_value"},
		{"积分项类缺积分项", body(map[string]any{"conditionType": "item_count"}), "invalid_condition"},
		{"积分项类带物种", body(map[string]any{"conditionType": "item_count", "refRewardItemId": it.ID, "refSpecies": "cat"}), "invalid_species"},
		{"成年宠物类带积分项", body(map[string]any{"refRewardItemId": it.ID}), "invalid_condition"},
		{"成年宠物类带物种", body(map[string]any{"refSpecies": "cat"}), "invalid_species"},
		{"收集类缺物种", body(map[string]any{"conditionType": "collection_adult"}), "invalid_species"},
		{"收集类物种非法", body(map[string]any{"conditionType": "collection_adopted", "refSpecies": "dragon"}), "invalid_species"},
		{"集齐数超物种格数", body(map[string]any{"conditionType": "collection_adopted", "refSpecies": "chicken", "conditionValue": 4}), "invalid_condition_value"},
		{"跨物种类带物种", body(map[string]any{"conditionType": "species_collection_adopted", "refSpecies": "chicken"}), "invalid_species"},
		{"跨物种数超物种数", body(map[string]any{"conditionType": "species_collection_adult", "conditionValue": 5}), "invalid_condition_value"},
		{"领养宠物类带物种", body(map[string]any{"conditionType": "adopted_pets", "refSpecies": "chicken"}), "invalid_species"},
		{"领养数超上限", body(map[string]any{"conditionType": "adopted_pets", "conditionValue": 1000001}), "invalid_condition_value"},
		{"目标积分项已停用", body(map[string]any{"conditionType": "item_count", "refRewardItemId": off.ID}), "item_inactive"},
	} {
		rr := doJSON(h, "POST", "/api/achievements", c.body, pc)
		if rr.Code != 422 || errCode(t, rr) != c.code {
			t.Errorf("%s = %d %s, want 422 %s", c.name, rr.Code, rr.Body.String(), c.code)
		}
	}
	// 跨家庭：目标积分项 / PATCH / DELETE 一律 404
	rr := doJSON(h, "POST", "/api/achievements", body(map[string]any{
		"conditionType": "item_count", "refRewardItemId": foreign.ID,
	}), pc)
	if rr.Code != 404 {
		t.Errorf("跨家庭积分项 = %d, want 404", rr.Code)
	}
	a := mkAchievement(t, h, pc, body(map[string]any{"conditionValue": 2, "rewardPoints": 5}))
	for _, locked := range []map[string]any{
		{"conditionType": "total_earn_points"}, {"refSpecies": "cat"}, {"refRewardItemId": it.ID},
	} {
		rr = doJSON(h, "PATCH", apiPath("achievements", a.ID), locked, pc)
		if rr.Code != 422 || errCode(t, rr) != "condition_locked" {
			t.Errorf("PATCH %v = %d %s, want 422 condition_locked", locked, rr.Code, rr.Body.String())
		}
	}
	if rr = doJSON(h, "PATCH", apiPath("achievements", a.ID), map[string]any{"title": "改"}, parentCookie(other.Token)); rr.Code != 404 {
		t.Errorf("跨家庭 PATCH = %d, want 404", rr.Code)
	}
	if rr = doJSON(h, "DELETE", apiPath("achievements", a.ID), nil, parentCookie(other.Token)); rr.Code != 404 {
		t.Errorf("跨家庭 DELETE = %d, want 404", rr.Code)
	}
	// 422 / 404 不得半写：快照里只有 mkAchievement 建的那一个
	if fc := deps.Store.Family(p.FamilyID); fc == nil || len(fc.Achievements) != 1 {
		t.Errorf("校验失败后快照成就数 = %d, want 1", len(fc.Achievements))
	}
}

type achList struct {
	Achievements []achOne `json:"achievements"`
	Species      []struct {
		Key   string `json:"key"`
		Name  string `json:"name"`
		Total int    `json:"total"`
	} `json:"species"`
}

func listAchievements(t *testing.T, h http.Handler, pc *http.Cookie) achList {
	t.Helper()
	rr := doJSON(h, "GET", "/api/achievements", nil, pc)
	if rr.Code != 200 {
		t.Fatalf("列表 = %d %s", rr.Code, rr.Body.String())
	}
	var l achList
	unmarshalTo(t, rr, &l)
	return l
}

func TestAchievementListProgress(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achlist")
	pc := parentCookie(p.Token)
	jia := mkChild(t, h, pc, "achlistjia", "甲")
	yi := mkChild(t, h, pc, "achlistyi", "乙")
	onlyA := mkScopedItem(t, h, pc, "只给甲", 3, jia.ID)
	ach := mkAchievement(t, h, pc, map[string]any{
		"title": "只给甲的成就", "conditionType": "item_count",
		"conditionValue": 5, "refRewardItemId": onlyA.ID, "rewardPoints": 10,
	})
	for i := 0; i < 2; i++ {
		doJSON(h, "POST", "/api/earnings", map[string]any{"childId": jia.ID, "rewardItemId": onlyA.ID}, pc)
	}

	byChild := func(children []achChild, id int64) achChild {
		t.Helper()
		for _, c := range children {
			if c.ChildID == id {
				return c
			}
		}
		t.Fatalf("进度里没有孩子 %d: %+v", id, children)
		return achChild{}
	}
	l := listAchievements(t, h, pc)
	if len(l.Achievements) != 1 || l.Achievements[0].ID != ach.ID {
		t.Fatalf("列表不符: %+v", l.Achievements)
	}
	got := l.Achievements[0]
	if len(got.Children) != 2 {
		t.Fatalf("应有两个孩子的进度: %+v", got.Children)
	}
	if a := byChild(got.Children, jia.ID); a.Progress != 2 || !a.Applicable || a.AchievedAt != nil {
		t.Errorf("甲的进度 = %+v, want 2 适用 未达成", a)
	}
	if b := byChild(got.Children, yi.ID); b.Progress != 0 || b.Applicable {
		t.Errorf("乙的进度 = %+v, want 0 不适用", b)
	}
	wantSpecies := []struct {
		Key   string
		Name  string
		Total int
	}{{"chicken", "小鸡", 3}, {"duck", "小鸭", 3}, {"cat", "小猫", 15}, {"dog", "小狗", 15}}
	if len(l.Species) != len(wantSpecies) {
		t.Fatalf("species = %+v", l.Species)
	}
	for i, w := range wantSpecies {
		if l.Species[i].Key != w.Key || l.Species[i].Name != w.Name || l.Species[i].Total != w.Total {
			t.Errorf("species[%d] = %+v, want %+v", i, l.Species[i], w)
		}
	}

	// 目标积分项被软删：列表照常带出标题与摘要，不报错（Review Focus 1）
	doJSON(h, "DELETE", apiPath("reward-items", onlyA.ID), nil, pc)
	l = listAchievements(t, h, pc)
	got = l.Achievements[0]
	if got.RefRewardItemTitle == nil || *got.RefRewardItemTitle != "只给甲" ||
		got.Summary != "累计获得「只给甲」5 次" || len(got.Children) != 2 {
		t.Errorf("积分项软删后列表项不符: %+v", got)
	}

	// 有历史的孩子不打「不适用」：乙先在「两人项」记过 2 笔，家长再把范围收窄到甲（Review Focus 2）
	both := mkScopedItem(t, h, pc, "两人项", 3, jia.ID, yi.ID)
	for i := 0; i < 2; i++ {
		doJSON(h, "POST", "/api/earnings", map[string]any{"childId": yi.ID, "rewardItemId": both.ID}, pc)
	}
	ach2 := mkAchievement(t, h, pc, map[string]any{
		"title": "两人项成就", "conditionType": "item_count",
		"conditionValue": 5, "refRewardItemId": both.ID, "rewardPoints": 1,
	})
	if rr := doJSON(h, "PATCH", apiPath("reward-items", both.ID), map[string]any{"childIds": []int64{jia.ID}}, pc); rr.Code != 200 {
		t.Fatalf("收窄适用范围 = %d %s", rr.Code, rr.Body.String())
	}
	l = listAchievements(t, h, pc)
	var got2 achOne
	found := false
	for _, a := range l.Achievements {
		if a.ID == ach2.ID {
			got2, found = a, true
		}
	}
	if !found {
		t.Fatalf("列表里没有成就 %d: %+v", ach2.ID, l.Achievements)
	}
	if len(got2.Children) != 2 {
		t.Fatalf("收窄后应仍有两个孩子的进度: %+v", got2.Children)
	}
	if b := byChild(got2.Children, yi.ID); b.Progress != 2 || !b.Applicable {
		t.Errorf("收窄后乙的进度 = %+v, want 2 适用（有历史不打不适用）", b)
	}
	if a := byChild(got2.Children, jia.ID); a.Progress != 0 || !a.Applicable {
		t.Errorf("收窄后甲的进度 = %+v, want 0 适用", a)
	}
}

// addPet 直接往内存里放一只宠物（growth 为锚点成长值；168 = 成年）。
func addPet(deps Deps, childID int64, species, breed, variant string, growth int64) {
	st := pets.NewState(
		species+"|"+breed+"|"+variant+"|"+fmt.Sprint(growth)+"|"+fmt.Sprint(time.Now().UnixNano()),
		species, breed, variant, "calm", "宠", time.Now().UnixMilli())
	st.Growth = growth
	c := deps.Store.Child(childID)
	c.Lock()
	c.Pets = append(c.Pets, st)
	c.Unlock()
}

type settleResp struct {
	NewlyAchieved []award `json:"newlyAchieved"`
}

func settle(t *testing.T, h http.Handler, kc *http.Cookie) settleResp {
	t.Helper()
	rr := doJSON(h, "POST", "/api/achievements/settle", nil, kc)
	if rr.Code != 200 {
		t.Fatalf("settle = %d %s", rr.Code, rr.Body.String())
	}
	var resp settleResp
	unmarshalTo(t, rr, &resp)
	return resp
}

func TestAchievementSettleAwardsOnce(t *testing.T) {
	deps, svc := newPetDeps(t) // 同步落盘：Enqueue 当场 WithTx
	h := New(deps)
	p := regParent(t, svc, "achset1")
	pc := parentCookie(p.Token)
	it := mkItem(t, h, pc, "刷牙", 5)
	child := mkChild(t, h, pc, "achset1kid", "娃")
	kc := loginAs(t, h, "achset1kid", "password8")
	ach := mkAchievement(t, h, pc, map[string]any{
		"title": "刷牙小达人", "conditionType": "item_count",
		"conditionValue": 3, "refRewardItemId": it.ID, "rewardPoints": 20,
	})
	earn := func() {
		doJSON(h, "POST", "/api/earnings", map[string]any{"childId": child.ID, "rewardItemId": it.ID}, pc)
	}

	earn()
	earn()
	// 孩子账户是懒创建的零值账户（标记 map 为 nil）：结算不得崩
	if resp := settle(t, h, kc); resp.NewlyAchieved == nil || len(resp.NewlyAchieved) != 0 {
		t.Fatalf("未达标结算应为空数组（不是 null）: %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 10 {
		t.Errorf("未达标余额 = %d, want 10", got)
	}

	earn()
	resp := settle(t, h, kc)
	if len(resp.NewlyAchieved) != 1 || resp.NewlyAchieved[0].AchievementID != ach.ID ||
		resp.NewlyAchieved[0].Title != "刷牙小达人" || resp.NewlyAchieved[0].RewardPoints != 20 ||
		resp.NewlyAchieved[0].AchievedAt <= 0 || resp.NewlyAchieved[0].Summary != "累计获得「刷牙」3 次" {
		t.Errorf("达标结算 = %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 35 {
		t.Errorf("发奖后余额 = %d, want 35", got)
	}
	var kind, note string
	var delta, refAch int64
	if err := deps.DBs.Read.QueryRow(
		"SELECT kind, delta, note, ref_achievement_id FROM ledger WHERE child_id=? AND kind='achievement'", child.ID).
		Scan(&kind, &delta, &note, &refAch); err != nil {
		t.Fatalf("查账单: %v", err)
	}
	if delta != 20 || note != "达成成就「刷牙小达人」" || refAch != ach.ID {
		t.Errorf("🏆 行不符: %s %d %q ref=%d", kind, delta, note, refAch)
	}
	var stateN int64
	deps.DBs.Read.QueryRow(
		"SELECT COUNT(*) FROM achievement_state WHERE achievement_id=? AND child_id=?", ach.ID, child.ID).Scan(&stateN)
	if stateN != 1 {
		t.Errorf("achievement_state 行数 = %d, want 1", stateN)
	}
	assertLedgerChain(t, deps.DBs, child.ID)

	// 再结算：不重发
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Errorf("重复结算不应再发奖: %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 35 {
		t.Errorf("重复结算后余额 = %d, want 35", got)
	}

	// 目标积分项被软删后：按历史流水照常达成（Review Focus 1）
	mkAchievement(t, h, pc, map[string]any{
		"title": "护牙卫士", "conditionType": "item_count",
		"conditionValue": 3, "refRewardItemId": it.ID, "rewardPoints": 1,
	})
	doJSON(h, "DELETE", apiPath("reward-items", it.ID), nil, pc)
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 1 || resp.NewlyAchieved[0].RewardPoints != 1 {
		t.Errorf("积分项软删后应按历史达成: %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 36 {
		t.Errorf("余额 = %d, want 36", got)
	}
}

func TestAchievementSettleAllTypes(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achset2")
	pc := parentCookie(p.Token)
	it := mkItem(t, h, pc, "五分项", 5)
	child := mkChild(t, h, pc, "achset2kid", "娃")
	doJSON(h, "POST", "/api/adjustments", map[string]any{"childId": child.ID, "delta": 1000, "note": "启动"}, pc)
	kc := loginAs(t, h, "achset2kid", "password8")
	earn := func() {
		doJSON(h, "POST", "/api/earnings", map[string]any{"childId": child.ID, "rewardItemId": it.ID}, pc)
	}
	achTotal := mkAchievement(t, h, pc, map[string]any{"title": "得分", "conditionType": "total_earn_points", "conditionValue": 12, "rewardPoints": 1})
	achAdult := mkAchievement(t, h, pc, map[string]any{"title": "成年", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 2})
	achColA := mkAchievement(t, h, pc, map[string]any{"title": "鸡齐", "conditionType": "collection_adult", "conditionValue": 2, "refSpecies": "chicken", "rewardPoints": 3})
	achColO := mkAchievement(t, h, pc, map[string]any{"title": "猫齐", "conditionType": "collection_adopted", "conditionValue": 2, "refSpecies": "cat", "rewardPoints": 4})

	// 得分 10 + 手动调整 50：调整不计入累计得分 → 都不达成
	earn()
	earn()
	doJSON(h, "POST", "/api/adjustments", map[string]any{"childId": child.ID, "delta": 50, "note": "不算"}, pc)
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Fatalf("尚无成就应达成: %+v", resp.NewlyAchieved)
	}

	// 得分到 15（≥12）；一只成年小鸡；一只幼年小猫 → 达成「得分」「成年」，两个收集类各 1/2
	earn()
	addPet(deps, child.ID, "chicken", "yellow", "common", 168)
	addPet(deps, child.ID, "cat", "orange", "common", 0)
	resp := settle(t, h, kc)
	if len(resp.NewlyAchieved) != 2 || resp.NewlyAchieved[0].AchievementID != achTotal.ID ||
		resp.NewlyAchieved[1].AchievementID != achAdult.ID {
		t.Errorf("第二轮结算 = %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 1068 {
		t.Errorf("余额 = %d, want 1068", got)
	}

	// 第二格成年小鸡 + 第二种小猫 → 两个收集类达成
	addPet(deps, child.ID, "chicken", "yellow", "rare", 168)
	addPet(deps, child.ID, "cat", "tabby", "common", 0)
	resp = settle(t, h, kc)
	if len(resp.NewlyAchieved) != 2 || resp.NewlyAchieved[0].AchievementID != achColA.ID ||
		resp.NewlyAchieved[1].AchievementID != achColO.ID {
		t.Errorf("第三轮结算 = %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 1075 {
		t.Errorf("余额 = %d, want 1075", got)
	}
	assertLedgerChain(t, deps.DBs, child.ID)
}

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

func TestAchievementSettleConcurrent(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achset3")
	pc := parentCookie(p.Token)
	child := mkChild(t, h, pc, "achset3kid", "娃")
	kc := loginAs(t, h, "achset3kid", "password8")
	mkAchievement(t, h, pc, map[string]any{"title": "一", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 7})
	addPet(deps, child.ID, "duck", "yellow", "common", 168)

	var wg sync.WaitGroup
	var hits int32
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rr := doJSON(h, "POST", "/api/achievements/settle", nil, kc)
			if strings.Contains(rr.Body.String(), `"achievementId"`) {
				atomic.AddInt32(&hits, 1)
			}
		}()
	}
	wg.Wait()
	if hits != 1 {
		t.Errorf("并发结算发奖次数 = %d, want 1", hits)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 7 {
		t.Errorf("余额 = %d, want 7", got)
	}
	var n int64
	deps.DBs.Read.QueryRow("SELECT COUNT(*) FROM ledger WHERE child_id=? AND kind='achievement'", child.ID).Scan(&n)
	if n != 1 {
		t.Errorf("achievement 账单行 = %d, want 1", n)
	}
}

func TestAchievementSettleSelfHeals(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achset4")
	pc := parentCookie(p.Token)
	child := mkChild(t, h, pc, "achset4kid", "娃")
	kc := loginAs(t, h, "achset4kid", "password8")
	ach := mkAchievement(t, h, pc, map[string]any{"title": "一", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 7})
	addPet(deps, child.ID, "dog", "shiba", "common", 168)
	settle(t, h, kc)

	// 模拟内存标记漏载（DB 仍有标记）：只补内存，不发奖
	c := deps.Store.Child(child.ID)
	c.Lock()
	delete(c.Achievements, ach.ID)
	c.Unlock()
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Errorf("内存漏载时不应重发: %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 7 {
		t.Errorf("余额 = %d, want 7", got)
	}
	if done, _ := c.AchievementSnapshot(); done[ach.ID] == 0 {
		t.Error("漏载的标记应被补回内存")
	}
}

func TestAchievementSettleRoleAndInactive(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achset5")
	pc := parentCookie(p.Token)
	child := mkChild(t, h, pc, "achset5kid", "娃")
	kc := loginAs(t, h, "achset5kid", "password8")
	off := mkAchievement(t, h, pc, map[string]any{"title": "停用", "conditionType": "adult_pets", "conditionValue": 1, "rewardPoints": 9})
	doJSON(h, "PATCH", apiPath("achievements", off.ID), map[string]any{"active": false}, pc)
	addPet(deps, child.ID, "dog", "shiba", "common", 168)

	if rr := doJSON(h, "POST", "/api/achievements/settle", nil, pc); rr.Code != 403 {
		t.Errorf("家长结算 = %d, want 403", rr.Code)
	}
	if rr := doJSON(h, "POST", "/api/achievements/settle", nil); rr.Code != 401 {
		t.Errorf("未登录结算 = %d, want 401", rr.Code)
	}
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Errorf("停用的成就不应判定: %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 0 {
		t.Errorf("余额 = %d, want 0", got)
	}
}

func TestAchievementReactivationKeepsMarker(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achreact")
	pc := parentCookie(p.Token)
	it := mkItem(t, h, pc, "一次", 5)
	child := mkChild(t, h, pc, "achreactkid", "娃")
	kc := loginAs(t, h, "achreactkid", "password8")
	mkAchievement(t, h, pc, map[string]any{"title": "一", "conditionType": "item_count", "conditionValue": 1, "refRewardItemId": it.ID, "rewardPoints": 20})
	doJSON(h, "POST", "/api/earnings", map[string]any{"childId": child.ID, "rewardItemId": it.ID}, pc)
	settle(t, h, kc)

	// 停用 → 模拟重启（全新 store，只载启用中的孩子）→ 恢复启用
	doJSON(h, "PATCH", apiPath("children", child.ID), map[string]any{"active": false}, pc)
	apply := func(op ledger.Op) { _ = deps.DBs.WithTx(op.Apply) }
	st2 := store.New()
	if err := st2.LoadAll(deps.DBs); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	h2 := New(Deps{
		Cfg: config.Config{}, DBs: deps.DBs, Store: st2,
		Auth:    &auth.Service{DBs: deps.DBs, Store: st2, Enqueue: apply, LockWindow: time.Minute},
		Enqueue: apply, Flush: func() error { return nil },
	})
	putSession(t, st2, p.Token, "parent")
	if rr := doJSON(h2, "PATCH", apiPath("children", child.ID), map[string]any{"active": true}, parentCookie(p.Token)); rr.Code != 200 {
		t.Fatalf("恢复启用 = %d %s", rr.Code, rr.Body.String())
	}
	kc2 := loginAs(t, h2, "achreactkid", "password8")
	if resp := settle(t, h2, kc2); len(resp.NewlyAchieved) != 0 {
		t.Errorf("恢复启用后不应重发: %+v", resp.NewlyAchieved)
	}
	if got := st2.Child(child.ID).Bal(); got != 25 {
		t.Errorf("恢复后余额 = %d, want 25", got)
	}
	var n int64
	deps.DBs.Read.QueryRow("SELECT COUNT(*) FROM ledger WHERE child_id=? AND kind='achievement'", child.ID).Scan(&n)
	if n != 1 {
		t.Errorf("achievement 账单行 = %d, want 1", n)
	}
}

// TestAchievementSettleNoFamilySnapshot 全新 store 一个家庭快照都没载过：结算返回 200 + 空数组（不是 null）。
func TestAchievementSettleNoFamilySnapshot(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achset6")
	pc := parentCookie(p.Token)
	mkChild(t, h, pc, "achset6kid", "娃")

	// 照 TestAchievementReactivationKeepsMarker：全新 store 装配 handler（不 LoadAll，无任何家庭快照）
	st2 := store.New()
	apply := func(op ledger.Op) { _ = deps.DBs.WithTx(op.Apply) }
	h2 := New(Deps{
		Cfg: config.Config{}, DBs: deps.DBs, Store: st2,
		Auth:    &auth.Service{DBs: deps.DBs, Store: st2, Enqueue: apply, LockWindow: time.Minute},
		Enqueue: apply, Flush: func() error { return nil },
	})
	kc := loginAs(t, h2, "achset6kid", "password8")
	if resp := settle(t, h2, kc); resp.NewlyAchieved == nil || len(resp.NewlyAchieved) != 0 {
		t.Errorf("无家庭快照的结算应返回空数组（不是 null）: %+v", resp.NewlyAchieved)
	}
}

// TestAchievementSettleAfterLoweringTarget 家长把 N 调低到已登记次数：下次结算发奖一次，再结算不重发。
func TestAchievementSettleAfterLoweringTarget(t *testing.T) {
	deps, svc := newPetDeps(t)
	h := New(deps)
	p := regParent(t, svc, "achset7")
	pc := parentCookie(p.Token)
	it := mkItem(t, h, pc, "刷牙", 5)
	child := mkChild(t, h, pc, "achset7kid", "娃")
	kc := loginAs(t, h, "achset7kid", "password8")
	ach := mkAchievement(t, h, pc, map[string]any{
		"title": "刷牙小达人", "conditionType": "item_count",
		"conditionValue": 3, "refRewardItemId": it.ID, "rewardPoints": 20,
	})
	earn := func() {
		doJSON(h, "POST", "/api/earnings", map[string]any{"childId": child.ID, "rewardItemId": it.ID}, pc)
	}
	earn()
	earn()
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Fatalf("未达 N=3 不应发奖: %+v", resp.NewlyAchieved)
	}

	// N: 3 → 2，已登记的 2 次即达标
	if rr := doJSON(h, "PATCH", apiPath("achievements", ach.ID), map[string]any{"conditionValue": 2}, pc); rr.Code != 200 {
		t.Fatalf("调低 N = %d %s", rr.Code, rr.Body.String())
	}
	resp := settle(t, h, kc)
	if len(resp.NewlyAchieved) != 1 || resp.NewlyAchieved[0].AchievementID != ach.ID ||
		resp.NewlyAchieved[0].RewardPoints != 20 || resp.NewlyAchieved[0].AchievedAt <= 0 {
		t.Errorf("调低 N 后结算 = %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 30 { // 2 × 5 分 + 奖励 20
		t.Errorf("发奖后余额 = %d, want 30", got)
	}
	var n int64
	deps.DBs.Read.QueryRow(
		"SELECT COUNT(*) FROM achievement_state WHERE achievement_id=? AND child_id=?", ach.ID, child.ID).Scan(&n)
	if n != 1 {
		t.Errorf("achievement_state 行数 = %d, want 1", n)
	}
	assertLedgerChain(t, deps.DBs, child.ID)

	// 再结算：不重发
	if resp := settle(t, h, kc); len(resp.NewlyAchieved) != 0 {
		t.Errorf("重复结算不应再发奖: %+v", resp.NewlyAchieved)
	}
	if got := deps.Store.Child(child.ID).Bal(); got != 30 {
		t.Errorf("重复结算后余额 = %d, want 30", got)
	}
}
