package seed

import "testing"

func TestData(t *testing.T) {
	items, prizes := Data()

	want := map[string]int64{
		"托管课写完作业": 7,
		"上喜课经过审核": 5,
		"额外作业":     10,
		"被老师表扬":    5,
		"考试单科第一":   10,
		"1个鸡蛋":     5,
		"1盒牛奶":     5,
		"720完成起床":  5,
		"早读10分钟":   5,
		"945上床睡觉":  5,
		"背诵1篇英语短文": 5,
	}
	if len(items) != len(want) {
		t.Fatalf("积分项数量 = %d, want %d", len(items), len(want))
	}
	for _, it := range items {
		if p, ok := want[it.Title]; !ok || p != it.Points {
			t.Errorf("积分项 %q 分值 = %d, want %v", it.Title, it.Points, want[it.Title])
		}
	}

	wantPrizes := map[string]string{
		"水果糖1颗":  "🍬",
		"巧克力1颗":  "🍫",
		"自选零食1袋": "🥨",
	}
	if len(prizes) != len(wantPrizes) {
		t.Fatalf("奖品数量 = %d, want %d", len(prizes), len(wantPrizes))
	}
	for _, pz := range prizes {
		if e, ok := wantPrizes[pz.Name]; !ok || e != pz.Emoji {
			t.Errorf("奖品 %q emoji = %q, want %v", pz.Name, pz.Emoji, wantPrizes[pz.Name])
		}
	}

	achs := Achievements()
	if len(achs) != 8 {
		t.Fatalf("默认成就数量 = %d, want 8", len(achs))
	}
	itemTitles := map[string]bool{}
	for _, it := range items {
		itemTitles[it.Title] = true
	}
	for _, a := range achs {
		if a.Title == "" || a.ConditionValue <= 0 || a.RewardPoints <= 0 {
			t.Errorf("成就字段不合法: %+v", a)
		}
		if a.ConditionType == "item_count" && !itemTitles[a.RefRewardItemTitle] {
			t.Errorf("成就 %q 引用的积分项 %q 不在默认列表", a.Title, a.RefRewardItemTitle)
		}
	}
}
