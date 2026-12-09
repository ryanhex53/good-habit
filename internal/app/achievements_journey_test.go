package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestAchievementJourneyRestart：登记得分 → 达成 → 结算发奖 → 优雅停机 → 冻结库核对 →
// 重启后再次结算不重发（达成标记从 DB 水合）。
func TestAchievementJourneyRestart(t *testing.T) {
	cfg, dbPath := newCfg(t)
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	h := a.Handler()

	rr := postJSON(h, "/api/auth/register", map[string]any{"username": "achvparent", "password": "password8"})
	if rr.Code != 200 {
		t.Fatalf("注册家长 = %d %s", rr.Code, rr.Body.String())
	}
	pc := cookieOf(rr)
	rr = postJSON(h, "/api/children", map[string]any{"username": "achvkid", "password": "password8", "displayName": "娃"}, pc)
	var kid struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal(rr.Body.Bytes(), &kid)
	rr = postJSON(h, "/api/reward-items", map[string]any{"title": "早读", "points": 5}, pc)
	var item struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal(rr.Body.Bytes(), &item)
	for i := 0; i < 3; i++ {
		if rr = postJSON(h, "/api/earnings", map[string]any{"childId": kid.ID, "rewardItemId": item.ID}, pc); rr.Code != 200 {
			t.Fatalf("登记得分 = %d %s", rr.Code, rr.Body.String())
		}
	}
	rr = postJSON(h, "/api/achievements", map[string]any{
		"title": "早读小达人", "conditionType": "item_count",
		"conditionValue": 3, "refRewardItemId": item.ID, "rewardPoints": 20,
	}, pc)
	if rr.Code != 200 {
		t.Fatalf("建成就 = %d %s", rr.Code, rr.Body.String())
	}
	cc := loginCookie(t, h, "achvkid", "password8")

	type settleJSON struct {
		NewlyAchieved []struct {
			Title        string `json:"title"`
			RewardPoints int64  `json:"rewardPoints"`
		} `json:"newlyAchieved"`
	}
	rr = postJSON(h, "/api/achievements/settle", nil, cc)
	var first settleJSON
	json.Unmarshal(rr.Body.Bytes(), &first)
	if rr.Code != 200 || len(first.NewlyAchieved) != 1 ||
		first.NewlyAchieved[0].Title != "早读小达人" || first.NewlyAchieved[0].RewardPoints != 20 {
		t.Fatalf("结算 = %d %s", rr.Code, rr.Body.String())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// 冻结库核对：3 笔 earn + 1 笔 achievement，余额链自洽，SUM == users.balance == 35
	probe, err := openProbe(dbPath)
	if err != nil {
		t.Fatalf("openProbe: %v", err)
	}
	defer probe.Close()
	rows, err := probe.Read.Query(
		"SELECT delta, balance_after, kind, COALESCE(note, '') FROM ledger WHERE child_id=? ORDER BY id", kid.ID)
	if err != nil {
		t.Fatalf("查链: %v", err)
	}
	prev := int64(0)
	i := 0
	for rows.Next() {
		var d, b int64
		var kind, note string
		if err := rows.Scan(&d, &b, &kind, &note); err != nil {
			rows.Close()
			t.Fatalf("scan 链: %v", err)
		}
		if prev+d != b {
			t.Errorf("第 %d 行 (delta=%d bal=%d) 不自洽（前值 %d）", i+1, d, b, prev)
		}
		prev = b
		i++
	}
	rows.Close()
	if i != 4 {
		t.Errorf("链行数 = %d, want 4", i)
	}
	var kind, note string
	var delta, bal int64
	probe.Read.QueryRow(
		"SELECT kind, delta, balance_after, note FROM ledger WHERE child_id=? AND kind='achievement'", kid.ID).
		Scan(&kind, &delta, &bal, &note)
	if delta != 20 || bal != 35 || note != "达成成就「早读小达人」" {
		t.Errorf("achievement 行 = %s %d %d %q", kind, delta, bal, note)
	}
	var sum, dbBal, stateN int64
	probe.Read.QueryRow("SELECT COALESCE(SUM(delta),0) FROM ledger WHERE child_id=?", kid.ID).Scan(&sum)
	probe.Read.QueryRow("SELECT balance FROM users WHERE id=?", kid.ID).Scan(&dbBal)
	probe.Read.QueryRow("SELECT COUNT(*) FROM achievement_state WHERE child_id=?", kid.ID).Scan(&stateN)
	if sum != 35 || dbBal != 35 || stateN != 1 {
		t.Errorf("SUM/DB/标记行 = %d/%d/%d, want 35/35/1", sum, dbBal, stateN)
	}

	// 重启恢复：再结算不重发，余额不变
	a2, err := New(cfg)
	if err != nil {
		t.Fatalf("二次 New: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = a2.Shutdown(ctx)
	}()
	rr = postJSON(a2.Handler(), "/api/achievements/settle", nil, cc)
	var again settleJSON
	json.Unmarshal(rr.Body.Bytes(), &again)
	if rr.Code != 200 || again.NewlyAchieved == nil || len(again.NewlyAchieved) != 0 {
		t.Errorf("重启后结算不应重发: %d %s", rr.Code, rr.Body.String())
	}
	if got := a2.store.Child(kid.ID).Bal(); got != 35 {
		t.Errorf("重启后余额 = %d, want 35", got)
	}
}
