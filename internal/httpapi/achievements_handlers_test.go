package httpapi

import (
	"maps"
	"net/http"
	"strings"
	"testing"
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
