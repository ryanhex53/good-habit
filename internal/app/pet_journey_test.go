// 宠物旅程应用层测试：全部走真实 app.New + 组提交 writer，
// 验证四个最容易出错的性质——多宠重启恢复、真实衰减生病、算子丢弃自洽、混合并发。
// 组提交每 15ms / 64 条一批：任何 openProbe / a.dbs 直读前必须先 a.writer.Flush() 关闭提交窗口。

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"
)

// wantRow 是账单链一行的期望（delta / balance_after / kind / pet_action）。
type wantRow struct {
	delta, bal int64
	kind, act  string
}

// petSeed 注册家长、建孩子、充值 fund 分、孩子登录，返回家长 cookie、孩子 cookie 与孩子 id。
func petSeed(t *testing.T, h http.Handler, tag string, fund int64) (pc, cc *http.Cookie, childID int64) {
	t.Helper()
	rr := postJSON(h, "/api/auth/register", map[string]any{
		"username": "parent" + tag, "password": "password8",
	})
	if rr.Code != 200 {
		t.Fatalf("注册家长 = %d %s", rr.Code, rr.Body.String())
	}
	pc = cookieOf(rr)

	rr = postJSON(h, "/api/children", map[string]any{
		"username": "kid" + tag, "password": "password8", "displayName": "娃",
	}, pc)
	if rr.Code != 200 {
		t.Fatalf("建孩子 = %d %s", rr.Code, rr.Body.String())
	}
	var child struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal(rr.Body.Bytes(), &child)

	rr = postJSON(h, "/api/adjustments", map[string]any{
		"childId": child.ID, "delta": fund, "note": "宠物旅程充值",
	}, pc)
	if rr.Code != 200 {
		t.Fatalf("充值 = %d %s", rr.Code, rr.Body.String())
	}

	cc = loginCookie(t, h, "kid"+tag, "password8")
	return pc, cc, child.ID
}

// rewindAnchor 回拨指定宠物的内存锚点制造真实衰减（持孩子锁；只改内存、不入队落盘）：
// 锚点前移 60h、饱食/清洁锚点值归零 → Derive 立即推得 0，
// 生病触发时刻 tZero + 宽限期（12h，tough 24h）也已走完 → 推导出真实生病。
func rewindAnchor(t *testing.T, a *App, childID int64, petUUID string) {
	t.Helper()
	c := a.store.Child(childID)
	c.Lock()
	defer c.Unlock()
	for i := range c.Pets {
		if c.Pets[i].UUID == petUUID {
			c.Pets[i].AnchorAt -= 60 * 3600 * 1000
			c.Pets[i].Satiety = 0
			c.Pets[i].Cleanliness = 0
			return
		}
	}
	t.Fatalf("回拨锚点前未找到宠物 %s", petUUID)
}

// petViewJSON 只取断言需要的宠物视图字段。
type petViewJSON struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Growth  int64  `json:"growth"`
	Stage   int    `json:"stage"`
	Satiety int64  `json:"satiety"`
	Sick    bool   `json:"sick"`
}

// petActJSON 领养 / 照料的统一响应：新视图 + 余额 + 账单摘要。
type petActJSON struct {
	Pet     petViewJSON `json:"pet"`
	Balance int64       `json:"balance"`
	Entry   struct {
		Delta        int64  `json:"delta"`
		BalanceAfter int64  `json:"balanceAfter"`
		Kind         string `json:"kind"`
	} `json:"entry"`
}

// petGetJSON GET /api/pet 响应：宠物列表 + 余额 + 定价。
type petGetJSON struct {
	Pets    []petViewJSON `json:"pets"`
	Balance int64         `json:"balance"`
}

// TestPetJourneyRestart 全链路多宠旅程：连续领养两只 → 仅回拨第一只锚点真实生病 → 投喂/治疗 →
// 优雅停机 → 冻结库核对账单链与 pets 行 → 重启恢复（会话 + 两只宠物 + 余额）。
func TestPetJourneyRestart(t *testing.T) {
	cfg, dbPath := newCfg(t)
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	h := a.Handler()
	_, cc, kid := petSeed(t, h, "journeypet", 100)

	// 领养第一只小鸡「小白」（-30 → 70）
	rr := postJSON(h, "/api/pet/adopt", map[string]any{"species": "chicken", "name": "小白"}, cc)
	if rr.Code != 200 {
		t.Fatalf("领养1 = %d %s", rr.Code, rr.Body.String())
	}
	var adopt1 petActJSON
	json.Unmarshal(rr.Body.Bytes(), &adopt1)
	if adopt1.Balance != 70 || adopt1.Entry.Delta != -30 ||
		adopt1.Entry.BalanceAfter != 70 || adopt1.Entry.Kind != "pet" {
		t.Errorf("领养1响应不符: balance %d entry %+v", adopt1.Balance, adopt1.Entry)
	}
	if adopt1.Pet.Name != "小白" || adopt1.Pet.Sick || adopt1.Pet.UUID == "" {
		t.Errorf("领养1视图不符: %+v", adopt1.Pet)
	}

	// 紧接着领养第二只小猫「咪咪」（-30 → 40）
	rr = postJSON(h, "/api/pet/adopt", map[string]any{"species": "cat", "name": "咪咪"}, cc)
	if rr.Code != 200 {
		t.Fatalf("领养2 = %d %s", rr.Code, rr.Body.String())
	}
	var adopt2 petActJSON
	json.Unmarshal(rr.Body.Bytes(), &adopt2)
	if adopt2.Balance != 40 || adopt2.Pet.Name != "咪咪" || adopt2.Pet.UUID == "" {
		t.Errorf("领养2响应不符: %+v", adopt2)
	}

	// 仅回拨第一只锚点：第一只生病，第二只健康
	rewindAnchor(t, a, kid, adopt1.Pet.UUID)

	rr = getJSON(h, "/api/pet", cc)
	if rr.Code != 200 {
		t.Fatalf("GET pet = %d %s", rr.Code, rr.Body.String())
	}
	var before petGetJSON
	json.Unmarshal(rr.Body.Bytes(), &before)
	if len(before.Pets) != 2 || !before.Pets[0].Sick || before.Pets[1].Sick {
		t.Fatalf("回拨锚点后状态不符: %+v", before.Pets)
	}
	if before.Balance != 40 {
		t.Errorf("生病时余额 = %d, want 40", before.Balance)
	}

	// 对第一只投喂（-3 → 37）
	rr = postJSON(h, "/api/pet/"+adopt1.Pet.UUID+"/feed", map[string]any{}, cc)
	if rr.Code != 200 {
		t.Fatalf("投喂 = %d %s", rr.Code, rr.Body.String())
	}
	var feed petActJSON
	json.Unmarshal(rr.Body.Bytes(), &feed)
	if feed.Balance != 37 || feed.Entry.Delta != -3 {
		t.Errorf("投喂响应不符: balance %d delta %d", feed.Balance, feed.Entry.Delta)
	}
	if feed.Pet.Satiety < 38 {
		t.Errorf("投喂后饱食 = %d, want ≥38", feed.Pet.Satiety)
	}

	// 对第一只治疗（-5 → 32）：解除生病
	rr = postJSON(h, "/api/pet/"+adopt1.Pet.UUID+"/treat", map[string]any{}, cc)
	if rr.Code != 200 {
		t.Fatalf("治疗 = %d %s", rr.Code, rr.Body.String())
	}
	var treat petActJSON
	json.Unmarshal(rr.Body.Bytes(), &treat)
	if treat.Balance != 32 || treat.Pet.Sick {
		t.Errorf("治疗后不符: balance %d sick %v", treat.Balance, treat.Pet.Sick)
	}

	// ---------- 优雅停机 ----------
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// ---------- 冻结库核对 ----------
	probe, err := openProbe(dbPath)
	if err != nil {
		t.Fatalf("openProbe: %v", err)
	}
	defer probe.Close()

	// 1. 账单链按 id 序：充值 → 领养1 → 领养2 → 投喂 → 治疗，逐行自洽
	rows, err := probe.Read.Query(
		"SELECT delta, balance_after, kind, pet_action FROM ledger WHERE child_id=? ORDER BY id", kid)
	if err != nil {
		t.Fatalf("查链: %v", err)
	}
	want := []wantRow{
		{100, 100, "adjust", ""},
		{-30, 70, "pet", "adopt"},
		{-30, 40, "pet", "adopt"},
		{-3, 37, "pet", "feed"},
		{-5, 32, "pet", "treat"},
	}
	prev := int64(0)
	i := 0
	for rows.Next() {
		var d, b int64
		var kind, act string
		if err := rows.Scan(&d, &b, &kind, &act); err != nil {
			rows.Close()
			t.Fatalf("scan 链: %v", err)
		}
		if i >= len(want) {
			rows.Close()
			t.Fatalf("链行数超出: %d", i+1)
		}
		w := want[i]
		if d != w.delta || b != w.bal || kind != w.kind || act != w.act || prev+d != b {
			t.Errorf("第 %d 行 (delta=%d bal=%d %s/%s) 不符（期望 %+v，前值 %d）", i+1, d, b, kind, act, w, prev)
		}
		prev = b
		i++
	}
	rows.Close()
	if i != len(want) {
		t.Errorf("链行数 = %d, want %d", i, len(want))
	}

	// 2. SUM == users.balance == 32
	var sum, dbBal int64
	probe.Read.QueryRow("SELECT COALESCE(SUM(delta),0) FROM ledger WHERE child_id=?", kid).Scan(&sum)
	probe.Read.QueryRow("SELECT balance FROM users WHERE id=?", kid).Scan(&dbBal)
	if sum != 32 || dbBal != 32 {
		t.Errorf("SUM/DB 余额 = %d/%d, want 32/32", sum, dbBal)
	}

	// 3. pets：两行均保留、未生病
	var nPets int64
	probe.Read.QueryRow("SELECT COUNT(*) FROM pets WHERE child_id=?", kid).Scan(&nPets)
	if nPets != 2 {
		t.Errorf("宠物行 = %d, want 2", nPets)
	}
	var name string
	var sick int64
	probe.Read.QueryRow(
		"SELECT name, sick FROM pets WHERE uuid=?", adopt1.Pet.UUID).Scan(&name, &sick)
	if name != "小白" || sick != 0 {
		t.Errorf("pets 行 = %q sick %d, want 小白/0", name, sick)
	}

	// ---------- 重启恢复 ----------
	a2, err := New(cfg)
	if err != nil {
		t.Fatalf("二次 New: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = a2.Shutdown(ctx)
	}()

	// 旧 cookie 仍有效（会话恢复），两只宠物原样回来
	rr = getJSON(a2.Handler(), "/api/pet", cc)
	if rr.Code != 200 {
		t.Fatalf("重启后 GET pet = %d %s", rr.Code, rr.Body.String())
	}
	var after petGetJSON
	json.Unmarshal(rr.Body.Bytes(), &after)
	if len(after.Pets) != 2 {
		t.Fatalf("重启后宠物数 = %d, want 2", len(after.Pets))
	}
	if after.Pets[0].UUID != adopt1.Pet.UUID || after.Pets[0].Name != "小白" || after.Pets[0].Sick || after.Pets[0].Satiety < 38 {
		t.Errorf("重启后第一只宠物不符: %+v（领养 uuid %s）", after.Pets[0], adopt1.Pet.UUID)
	}
	if after.Pets[1].UUID != adopt2.Pet.UUID || after.Pets[1].Name != "咪咪" || after.Pets[1].Sick {
		t.Errorf("重启后第二只宠物不符: %+v（领养 uuid %s）", after.Pets[1], adopt2.Pet.UUID)
	}
}

// TestPetOpsDroppedWhenAdoptMissing 算子丢弃自洽：pets 行缺失时 writer 隔离失败的
// PetOp（UPDATE 影响 0 行 → 报错丢弃），DB 停在最后一次成功提交（领养 -30），
// 内存余额领先 DB 一个丢弃（-3），重启以账单为准修复。
func TestPetOpsDroppedWhenAdoptMissing(t *testing.T) {
	cfg, dbPath := newCfg(t)
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	h := a.Handler()
	_, cc, kid := petSeed(t, h, "droppet", 100)

	rr := postJSON(h, "/api/pet/adopt", map[string]any{"species": "chicken", "name": "小白"}, cc)
	if rr.Code != 200 {
		t.Fatalf("领养 = %d %s", rr.Code, rr.Body.String())
	}
	var adopt petActJSON
	json.Unmarshal(rr.Body.Bytes(), &adopt)
	if err := a.writer.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	rewindAnchor(t, a, kid, adopt.Pet.UUID)

	// 模拟 writer 失败隔离已丢掉领养算子：直接删掉 pets 行
	if err := a.dbs.WithTx(func(tx *sql.Tx) error {
		res, err := tx.Exec("DELETE FROM pets WHERE uuid=?", adopt.Pet.UUID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return sql.ErrNoRows
		}
		return nil
	}); err != nil {
		t.Fatalf("删 pets 行: %v", err)
	}

	// 内存仍认为有宠物 → API 200；落盘 UPDATE 影响 0 行 → 该算子被隔离丢弃
	rr = postJSON(h, "/api/pet/"+adopt.Pet.UUID+"/feed", map[string]any{}, cc)
	if rr.Code != 200 {
		t.Fatalf("投喂 = %d %s", rr.Code, rr.Body.String())
	}
	var feed petActJSON
	json.Unmarshal(rr.Body.Bytes(), &feed)
	if feed.Balance != 67 {
		t.Errorf("投喂响应余额 = %d, want 67", feed.Balance)
	}
	if err := a.writer.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	if bal := a.store.Child(kid).Bal(); bal != 67 {
		t.Errorf("内存余额 = %d, want 67（领先 DB 一个被丢弃的投喂）", bal)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = a.Shutdown(ctx)

	probe, err := openProbe(dbPath)
	if err != nil {
		t.Fatalf("openProbe: %v", err)
	}
	defer probe.Close()

	rows, err := probe.Read.Query(
		"SELECT delta, balance_after, kind, pet_action FROM ledger WHERE child_id=? ORDER BY id", kid)
	if err != nil {
		t.Fatalf("查链: %v", err)
	}
	want := []wantRow{
		{100, 100, "adjust", ""},
		{-30, 70, "pet", "adopt"},
	}
	prev := int64(0)
	i := 0
	for rows.Next() {
		var d, b int64
		var kind, act string
		if err := rows.Scan(&d, &b, &kind, &act); err != nil {
			rows.Close()
			t.Fatalf("scan 链: %v", err)
		}
		if i >= len(want) {
			rows.Close()
			t.Fatalf("链行数超出: %d", i+1)
		}
		w := want[i]
		if d != w.delta || b != w.bal || kind != w.kind || act != w.act || prev+d != b {
			t.Errorf("第 %d 行 (delta=%d bal=%d %s/%s) 不符（期望 %+v，前值 %d）", i+1, d, b, kind, act, w, prev)
		}
		prev = b
		i++
	}
	rows.Close()
	if i != len(want) {
		t.Errorf("链行数 = %d, want %d（不应有 feed 行）", i, len(want))
	}

	var dbBal int64
	probe.Read.QueryRow("SELECT balance FROM users WHERE id=?", kid).Scan(&dbBal)
	if dbBal != 70 {
		t.Errorf("DB 余额 = %d, want 70", dbBal)
	}

	var nPets int64
	probe.Read.QueryRow("SELECT COUNT(*) FROM pets WHERE child_id=?", kid).Scan(&nPets)
	if nPets != 0 {
		t.Errorf("pets 行 = %d, want 0", nPets)
	}
}

// TestMixedConcurrency 混合并发：家长记分 / 孩子单抽 / 孩子投喂三路 30 个请求同时打进来，
// 组提交落盘后核对账单链全程自洽、SUM == users.balance == 内存余额 ≥ 0、pets 行边界值。
func TestMixedConcurrency(t *testing.T) {
	cfg, dbPath := newCfg(t)
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	h := a.Handler()
	pc, cc, kid := petSeed(t, h, "mixpet", 200)

	rr := postJSON(h, "/api/reward-items", map[string]any{"title": "早读10分钟", "points": 5}, pc)
	if rr.Code != 200 {
		t.Fatalf("建积分项 = %d %s", rr.Code, rr.Body.String())
	}
	var item struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal(rr.Body.Bytes(), &item)
	rr = postJSON(h, "/api/prizes", map[string]any{"name": "贴纸", "emoji": "⭐"}, pc)
	if rr.Code != 200 {
		t.Fatalf("建奖品 = %d %s", rr.Code, rr.Body.String())
	}

	// 领养小鸭（-30 → 170）并回拨锚点使饱食/清洁触 0
	rr = postJSON(h, "/api/pet/adopt", map[string]any{"species": "duck", "name": "小黄"}, cc)
	if rr.Code != 200 {
		t.Fatalf("领养 = %d %s", rr.Code, rr.Body.String())
	}
	var adopt petActJSON
	json.Unmarshal(rr.Body.Bytes(), &adopt)
	rewindAnchor(t, a, kid, adopt.Pet.UUID)

	var (
		mu  sync.Mutex
		res []struct {
			kind string
			code int
		}
	)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			code := postJSON(h, "/api/earnings", map[string]any{
				"childId": kid, "rewardItemId": item.ID,
			}, pc).Code
			mu.Lock()
			res = append(res, struct {
				kind string
				code int
			}{"earn", code})
			mu.Unlock()
		}()
		go func() {
			defer wg.Done()
			code := postJSON(h, "/api/draws", map[string]any{"mode": "single"}, cc).Code
			mu.Lock()
			res = append(res, struct {
				kind string
				code int
			}{"draw", code})
			mu.Unlock()
		}()
		go func() {
			defer wg.Done()
			code := postJSON(h, "/api/pet/"+adopt.Pet.UUID+"/feed", map[string]any{}, cc).Code
			mu.Lock()
			res = append(res, struct {
				kind string
				code int
			}{"feed", code})
			mu.Unlock()
		}()
	}
	wg.Wait()

	if len(res) != 30 {
		t.Fatalf("结果数 = %d, want 30", len(res))
	}
	nFeedOK := 0
	for _, r := range res {
		switch r.kind {
		case "earn", "draw":
			if r.code != 200 {
				t.Errorf("%s 响应 = %d, want 200", r.kind, r.code)
			}
		case "feed":
			if r.code == 200 {
				nFeedOK++
			} else if r.code != http.StatusConflict {
				t.Errorf("feed 响应 = %d, want 200 或 409", r.code)
			}
		}
	}

	if err := a.writer.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	memBal := a.store.Child(kid).Bal()
	if memBal < 0 {
		t.Errorf("内存余额 = %d, 不应为负", memBal)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	probe, err := openProbe(dbPath)
	if err != nil {
		t.Fatalf("openProbe: %v", err)
	}
	defer probe.Close()

	rows, err := probe.Read.Query(
		"SELECT delta, balance_after FROM ledger WHERE child_id=? ORDER BY id", kid)
	if err != nil {
		t.Fatalf("查链: %v", err)
	}
	prev := int64(0)
	i := 0
	for rows.Next() {
		var d, b int64
		if err := rows.Scan(&d, &b); err != nil {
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
	if i != 22+nFeedOK {
		t.Errorf("链行数 = %d, want %d", i, 22+nFeedOK)
	}

	var sum, dbBal int64
	probe.Read.QueryRow("SELECT COALESCE(SUM(delta),0) FROM ledger WHERE child_id=?", kid).Scan(&sum)
	probe.Read.QueryRow("SELECT balance FROM users WHERE id=?", kid).Scan(&dbBal)
	if memBal < 0 || sum != dbBal || dbBal != memBal {
		t.Errorf("SUM/DB/内存 = %d/%d/%d, want 三者相等且 ≥ 0", sum, dbBal, memBal)
	}

	krows, err := probe.Read.Query(
		"SELECT kind, pet_action, COUNT(*) FROM ledger WHERE child_id=? GROUP BY kind, pet_action", kid)
	if err != nil {
		t.Fatalf("查分类: %v", err)
	}
	counts := map[string]int64{}
	for krows.Next() {
		var kind, act string
		var n int64
		if err := krows.Scan(&kind, &act, &n); err != nil {
			krows.Close()
			t.Fatalf("scan 分类: %v", err)
		}
		counts[kind+"/"+act] = n
	}
	krows.Close()
	wantCounts := map[string]int64{
		"earn/":     10,
		"draw/":     10,
		"adjust/":   1,
		"pet/adopt": 1,
		"pet/feed":  int64(nFeedOK),
	}
	for k, wantN := range wantCounts {
		if counts[k] != wantN {
			t.Errorf("账单分类 %s = %d, want %d", k, counts[k], wantN)
		}
	}
	if len(counts) != len(wantCounts) {
		t.Errorf("账单分类数 = %d, want %d（多出 %v）", len(counts), len(wantCounts), counts)
	}

	var nPets int64
	probe.Read.QueryRow("SELECT COUNT(*) FROM pets WHERE child_id=?", kid).Scan(&nPets)
	if nPets != 1 {
		t.Errorf("宠物行 = %d, want 1", nPets)
	}
	var sat, growth, anchorAt, adoptedAt int64
	probe.Read.QueryRow(
		"SELECT satiety, growth, anchor_at, adopted_at FROM pets WHERE child_id=?", kid).
		Scan(&sat, &growth, &anchorAt, &adoptedAt)
	if sat > 100 || growth > 180 || anchorAt < adoptedAt {
		t.Errorf("pets 行边界不符: satiety %d growth %d anchor %d adopted %d", sat, growth, anchorAt, adoptedAt)
	}
}
