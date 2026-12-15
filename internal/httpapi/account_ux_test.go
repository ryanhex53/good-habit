package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"good-habit/internal/auth"
	"good-habit/internal/config"
	"good-habit/internal/db"
	"good-habit/internal/store"
	"good-habit/internal/writer"
	"good-habit/migrations"
)

func TestPasswordlessChildAndLegacyCompatibility(t *testing.T) {
	deps, svc := newDeps(t)
	h := New(deps)
	p := regParent(t, svc, "dad01")
	pc := parentCookie(p.Token)

	// 1. 仅填昵称免密创建孩子
	rr := doJSON(h, "POST", "/api/children", map[string]any{"displayName": "大宝"}, pc)
	if rr.Code != 200 {
		t.Fatalf("passwordless create = %d %s", rr.Code, rr.Body.String())
	}
	var kid1 childView
	json.Unmarshal(rr.Body.Bytes(), &kid1)
	if kid1.DisplayName != "大宝" || kid1.HasPassword || !strings.HasPrefix(kid1.Username, "kid_") {
		t.Fatalf("passwordless child 不符: %+v", kid1)
	}

	// 2. 无密码孩子禁止密码登录
	if rr := doJSON(h, "POST", "/api/auth/login", map[string]any{
		"username": kid1.Username, "password": "",
	}); rr.Code == 200 {
		t.Fatalf("空密码绝不可登录成功")
	}
	if rr := doJSON(h, "POST", "/api/auth/login", map[string]any{
		"username": kid1.Username, "password": "anything123",
	}); rr.Code != 401 {
		t.Fatalf("无密码孩子任意密码登录 = %d, want 401", rr.Code)
	}

	// 3. 老孩子带用户名+密码创建与登录仍然兼容，并支持 clearPassword
	rr = doJSON(h, "POST", "/api/children", map[string]any{
		"username": "legacy_kid", "password": "password8", "displayName": "老娃",
	}, pc)
	if rr.Code != 200 {
		t.Fatalf("legacy create = %d %s", rr.Code, rr.Body.String())
	}
	var kid2 childView
	json.Unmarshal(rr.Body.Bytes(), &kid2)
	if !kid2.HasPassword {
		t.Fatal("带密码创建应返回 hasPassword=true")
	}
	if rr := doJSON(h, "POST", "/api/auth/login", map[string]any{
		"username": "legacy_kid", "password": "password8",
	}); rr.Code != 200 {
		t.Fatalf("legacy login = %d %s", rr.Code, rr.Body.String())
	}

	rr = doJSON(h, "PATCH", apiPath("children", kid2.ID), map[string]any{"clearPassword": true}, pc)
	if rr.Code != 200 {
		t.Fatalf("clearPassword = %d %s", rr.Code, rr.Body.String())
	}
	var cleared childView
	json.Unmarshal(rr.Body.Bytes(), &cleared)
	if cleared.HasPassword {
		t.Fatal("clearPassword 后 hasPassword 应为 false")
	}
	if rr := doJSON(h, "POST", "/api/auth/login", map[string]any{
		"username": "legacy_kid", "password": "password8",
	}); rr.Code != 401 {
		t.Fatalf("清除密码后旧密码登录 = %d, want 401", rr.Code)
	}
}

func TestSharedDeviceKidModeSwitchAndPIN(t *testing.T) {
	deps, svc := newDeps(t)
	svc.LockWindow = 50 * time.Millisecond
	h := New(deps)
	p := regParent(t, svc, "dad02")
	pc := parentCookie(p.Token)

	// 创建两个孩子
	rr := doJSON(h, "POST", "/api/children", map[string]any{"displayName": "哥哥"}, pc)
	var c1 childView
	json.Unmarshal(rr.Body.Bytes(), &c1)
	rr = doJSON(h, "POST", "/api/children", map[string]any{"displayName": "妹妹"}, pc)
	var c2 childView
	json.Unmarshal(rr.Body.Bytes(), &c2)

	// 1. 未设 PIN 时：进入孩子端 -> 家长 API 403 / 孩子 API 200 -> 无 PIN 直接切回
	rr = doJSON(h, "POST", "/api/auth/enter-kid", map[string]any{"childId": c1.ID}, pc)
	if rr.Code != 200 {
		t.Fatalf("enter-kid = %d %s", rr.Code, rr.Body.String())
	}
	var enterResp struct {
		User struct {
			ID                int64  `json:"id"`
			Role              string `json:"role"`
			CanReturnToParent bool   `json:"canReturnToParent"`
			HasParentPin      bool   `json:"hasParentPin"`
			Siblings          []any  `json:"siblings"`
		} `json:"user"`
	}
	json.Unmarshal(rr.Body.Bytes(), &enterResp)
	if enterResp.User.ID != c1.ID || enterResp.User.Role != "child" ||
		!enterResp.User.CanReturnToParent || len(enterResp.User.Siblings) != 2 {
		t.Fatalf("enter-kid user 不符: %+v", enterResp.User)
	}

	// 同一个 cookie 此时调家长接口必须 403
	if rr := doJSON(h, "GET", "/api/overview", nil, pc); rr.Code != 403 {
		t.Fatalf("kid mode 调 overview = %d, want 403", rr.Code)
	}
	if rr := doJSON(h, "GET", "/api/wheel", nil, pc); rr.Code != 200 {
		t.Fatalf("kid mode 调 wheel = %d, want 200", rr.Code)
	}

	// 无 PIN 直接返回家长
	rr = doJSON(h, "POST", "/api/auth/exit-kid", map[string]any{}, pc)
	if rr.Code != 200 {
		t.Fatalf("exit-kid without pin = %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(h, "GET", "/api/overview", nil, pc); rr.Code != 200 {
		t.Fatalf("回到家长后 overview = %d, want 200", rr.Code)
	}

	// 2. 设置家长 PIN 后校验与错误锁定
	rr = doJSON(h, "PUT", "/api/family/pin", map[string]any{"pin": "1234"}, pc)
	if rr.Code != 200 {
		t.Fatalf("set pin = %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(h, "POST", "/api/auth/enter-kid", map[string]any{"childId": c1.ID}, pc); rr.Code != 200 {
		t.Fatalf("enter-kid 2 = %d", rr.Code)
	}

	// 空 PIN -> 422 pin_required
	if rr := doJSON(h, "POST", "/api/auth/exit-kid", map[string]any{}, pc); rr.Code != 422 || errCode(t, rr) != "pin_required" {
		t.Fatalf("空 PIN = %d %s, want 422 pin_required", rr.Code, rr.Body.String())
	}

	// 连续输错 5 次锁定
	for i := range 5 {
		rr = doJSON(h, "POST", "/api/auth/exit-kid", map[string]any{"pin": "9999"}, pc)
		if rr.Code != 401 {
			t.Fatalf("第 %d 次错 PIN = %d, want 401", i+1, rr.Code)
		}
	}
	if rr := doJSON(h, "POST", "/api/auth/exit-kid", map[string]any{"pin": "1234"}, pc); rr.Code != 409 || errCode(t, rr) != "pin_locked" {
		t.Fatalf("锁定期间 = %d %s, want 409 pin_locked", rr.Code, rr.Body.String())
	}
	time.Sleep(70 * time.Millisecond)

	// 3. 切到兄弟姐妹 c2
	rr = doJSON(h, "POST", "/api/auth/exit-kid", map[string]any{"pin": "1234", "childId": c2.ID}, pc)
	if rr.Code != 200 {
		t.Fatalf("切换妹妹 = %d %s", rr.Code, rr.Body.String())
	}
	json.Unmarshal(rr.Body.Bytes(), &enterResp)
	if enterResp.User.ID != c2.ID || enterResp.User.Role != "child" || !enterResp.User.CanReturnToParent {
		t.Fatalf("切到妹妹响应不符: %+v", enterResp.User)
	}

	// 4. 家长登录密码兜底返回
	rr = doJSON(h, "POST", "/api/auth/exit-kid", map[string]any{"password": "password8"}, pc)
	if rr.Code != 200 {
		t.Fatalf("密码兜底返回 = %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(h, "GET", "/api/overview", nil, pc); rr.Code != 200 {
		t.Fatalf("密码兜底后 overview = %d, want 200", rr.Code)
	}
}

func TestSharedKidModeSurvivesRestart(t *testing.T) {
	dbPath := t.TempDir() + "/restart.db"
	dbs1, err := db.Open(dbPath, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := dbs1.Migrate(migrations.FS); err != nil {
		t.Fatal(err)
	}
	st1 := store.New()
	if err := st1.LoadAll(dbs1); err != nil {
		t.Fatal(err)
	}
	w1 := writer.New(dbs1)
	w1.Start()
	svc1 := &auth.Service{DBs: dbs1, Store: st1, Enqueue: w1.Enqueue}
	h1 := New(Deps{Cfg: config.Config{}, DBs: dbs1, Store: st1, Auth: svc1, Enqueue: w1.Enqueue, Flush: w1.Flush, RateGeneral: 10000})

	p, err := svc1.Register("dad_r", "password8", "重启测试家")
	if err != nil {
		t.Fatal(err)
	}
	pc := parentCookie(p.Token)
	rr := doJSON(h1, "POST", "/api/children", map[string]any{"displayName": "娃"}, pc)
	var kid childView
	json.Unmarshal(rr.Body.Bytes(), &kid)
	if rr := doJSON(h1, "POST", "/api/auth/enter-kid", map[string]any{"childId": kid.ID}, pc); rr.Code != 200 {
		t.Fatalf("enter-kid = %d", rr.Code)
	}
	_ = w1.Stop()
	_ = dbs1.Close()

	// 模拟进程重启并重加载内存态
	dbs2, err := db.Open(dbPath, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer dbs2.Close()
	st2 := store.New()
	if err := st2.LoadAll(dbs2); err != nil {
		t.Fatal(err)
	}
	w2 := writer.New(dbs2)
	w2.Start()
	defer func() { _ = w2.Stop() }()
	svc2 := &auth.Service{DBs: dbs2, Store: st2, Enqueue: w2.Enqueue}
	h2 := New(Deps{Cfg: config.Config{}, DBs: dbs2, Store: st2, Auth: svc2, Enqueue: w2.Enqueue, Flush: w2.Flush, RateGeneral: 10000})

	// 重启后同一 cookie 依然停留在孩子模式，无法访问家长端，可以 exit-kid 回来
	if rr := doJSON(h2, "GET", "/api/overview", nil, pc); rr.Code != 403 {
		t.Fatalf("重启后 overview = %d, want 403", rr.Code)
	}
	if rr := doJSON(h2, "POST", "/api/auth/exit-kid", map[string]any{}, pc); rr.Code != 200 {
		t.Fatalf("重启后 exit-kid = %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(h2, "GET", "/api/overview", nil, pc); rr.Code != 200 {
		t.Fatalf("重启后回到家长 overview = %d, want 200", rr.Code)
	}
}

func TestChildDevicePairingAndDeactivate(t *testing.T) {
	deps, svc := newDeps(t)
	h := New(deps)
	p := regParent(t, svc, "dad03")
	pc := parentCookie(p.Token)

	rr := doJSON(h, "POST", "/api/children", map[string]any{"displayName": "二宝"}, pc)
	var kid childView
	json.Unmarshal(rr.Body.Bytes(), &kid)

	// 生成配对码
	rr = doJSON(h, "POST", apiPath("children", kid.ID, "pair-code"), map[string]any{}, pc)
	if rr.Code != 200 {
		t.Fatalf("pair-code = %d %s", rr.Code, rr.Body.String())
	}
	var pairResp struct {
		Code string `json:"code"`
	}
	json.Unmarshal(rr.Body.Bytes(), &pairResp)
	if len(pairResp.Code) != 6 {
		t.Fatalf("配对码长度错误: %q", pairResp.Code)
	}

	// 孩子独立设备用配对码加入
	rr = doJSON(h, "POST", "/api/auth/pair-child", map[string]any{"code": pairResp.Code})
	if rr.Code != 200 {
		t.Fatalf("pair-child = %d %s", rr.Code, rr.Body.String())
	}
	kidCookie := sessionCookie(rr)
	if kidCookie == nil {
		t.Fatal("pair-child 应下发 cookie")
	}

	// 二次消费同一配对码失败
	if rr := doJSON(h, "POST", "/api/auth/pair-child", map[string]any{"code": pairResp.Code}); rr.Code != 401 {
		t.Fatalf("二次消费 = %d, want 401", rr.Code)
	}

	// 纯孩子设备禁止切回家长模式
	if rr := doJSON(h, "POST", "/api/auth/exit-kid", map[string]any{}, kidCookie); rr.Code != 403 {
		t.Fatalf("纯孩子设备 exit-kid = %d, want 403", rr.Code)
	}

	// 家长端可看到 deviceCount=1
	rr = doJSON(h, "GET", "/api/children", nil, pc)
	var list struct {
		Children []childView `json:"children"`
	}
	json.Unmarshal(rr.Body.Bytes(), &list)
	if len(list.Children) != 1 || list.Children[0].DeviceCount != 1 {
		t.Fatalf("deviceCount = %+v, want 1", list.Children)
	}

	// 家长进入二宝模式的同时停用二宝：纯孩子设备与共享设备孩子会话都应立即失效
	if rr := doJSON(h, "POST", "/api/auth/enter-kid", map[string]any{"childId": kid.ID}, pc); rr.Code != 200 {
		t.Fatalf("enter-kid = %d", rr.Code)
	}
	p2, err := svc.Register("other_p", "password8", "")
	if err != nil {
		t.Fatal(err)
	}
	_ = p2
	// 另登一个同家庭家长账号停用二宝
	rr = doJSON(h, "POST", "/api/auth/login", map[string]any{"username": "dad03", "password": "password8"})
	pc2 := sessionCookie(rr)
	if rr := doJSON(h, "PATCH", apiPath("children", kid.ID), map[string]any{"active": false}, pc2); rr.Code != 200 {
		t.Fatalf("停用 = %d", rr.Code)
	}
	if rr := doJSON(h, "GET", "/api/me", nil, kidCookie); rr.Code != 401 {
		t.Fatalf("停用后独立设备 me = %d, want 401", rr.Code)
	}
	if rr := doJSON(h, "GET", "/api/me", nil, pc); rr.Code != 401 {
		t.Fatalf("停用后共享设备 kid mode me = %d, want 401", rr.Code)
	}
}

func TestMultiParentInviteActorAndSessions(t *testing.T) {
	deps, w := newDepsWithWriter(t)
	defer func() { _ = w.Stop() }()
	h := New(deps)

	// 爸爸注册带称呼
	rr := doJSON(h, "POST", "/api/auth/register", map[string]any{
		"username": "dad04", "password": "password8", "familyName": "快乐屋", "displayName": "爸爸",
	})
	if rr.Code != 200 {
		t.Fatalf("register = %d %s", rr.Code, rr.Body.String())
	}
	dadCookie := sessionCookie(rr)

	// 生成家庭邀请码 -> 预览 -> 妈妈受邀注册
	rr = doJSON(h, "POST", "/api/family/invite-code", map[string]any{}, dadCookie)
	if rr.Code != 200 {
		t.Fatalf("invite-code = %d %s", rr.Code, rr.Body.String())
	}
	var inv struct {
		Code string `json:"code"`
	}
	json.Unmarshal(rr.Body.Bytes(), &inv)

	rr = doJSON(h, "GET", "/api/auth/invite-info?code="+inv.Code, nil)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "快乐屋") {
		t.Fatalf("invite-info = %d %s", rr.Code, rr.Body.String())
	}

	rr = doJSON(h, "POST", "/api/auth/register", map[string]any{
		"username": "mom04", "password": "password8", "displayName": "妈妈", "inviteCode": inv.Code,
	})
	if rr.Code != 200 {
		t.Fatalf("invite register = %d %s", rr.Code, rr.Body.String())
	}
	momCookie := sessionCookie(rr)

	// 同一邀请码不能被重复使用
	if rr := doJSON(h, "POST", "/api/auth/register", map[string]any{
		"username": "extra04", "password": "password8", "inviteCode": inv.Code,
	}); rr.Code != 404 {
		t.Fatalf("重复使用邀请码 = %d, want 404", rr.Code)
	}

	// 爸爸导入示例并添加孩子，妈妈登记得分 -> 账单显示操作人「妈妈」
	if rr := doJSON(h, "POST", "/api/bootstrap", map[string]any{}, dadCookie); rr.Code != 200 {
		t.Fatalf("bootstrap = %d", rr.Code)
	}
	rr = doJSON(h, "POST", "/api/children", map[string]any{"displayName": "小宝"}, dadCookie)
	var kid childView
	json.Unmarshal(rr.Body.Bytes(), &kid)

	fc := deps.Store.Family(1)
	if fc == nil {
		// 取真实 familyId
		var meResp struct{ User struct{ FamilyID int64 `json:"familyId"` } `json:"user"` }
		meRR := doJSON(h, "GET", "/api/me", nil, momCookie)
		json.Unmarshal(meRR.Body.Bytes(), &meResp)
		fc = deps.Store.Family(meResp.User.FamilyID)
	}
	if rr := doJSON(h, "POST", "/api/earnings", map[string]any{
		"childId": kid.ID, "rewardItemId": fc.Items[0].ID,
	}, momCookie); rr.Code != 200 {
		t.Fatalf("妈妈登记得分 = %d %s", rr.Code, rr.Body.String())
	}
	if deps.Flush != nil {
		_ = deps.Flush()
	}

	rr = doJSON(h, "GET", "/api/ledger", nil, dadCookie)
	if rr.Code != 200 {
		t.Fatalf("ledger = %d", rr.Code)
	}
	var ledgerRes struct {
		Rows []struct {
			ActorName string `json:"actorName"`
		} `json:"rows"`
	}
	json.Unmarshal(rr.Body.Bytes(), &ledgerRes)
	if len(ledgerRes.Rows) != 1 || ledgerRes.Rows[0].ActorName != "妈妈" {
		t.Fatalf("账单操作人 = %+v, want 妈妈", ledgerRes.Rows)
	}

	// 设备会话管理：爸爸能看到妈妈设备，下线妈妈设备（不能下线自己）
	rr = doJSON(h, "GET", "/api/sessions", nil, dadCookie)
	if rr.Code != 200 {
		t.Fatalf("sessions = %d", rr.Code)
	}
	var sessRes struct {
		Sessions []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"sessions"`
	}
	json.Unmarshal(rr.Body.Bytes(), &sessRes)
	if len(sessRes.Sessions) != 2 {
		t.Fatalf("sessions 数量 = %d, want 2", len(sessRes.Sessions))
	}
	for _, s := range sessRes.Sessions {
		if s.Current {
			if rr := doJSON(h, "DELETE", apiPath("sessions", s.ID), nil, dadCookie); rr.Code != 422 {
				t.Fatalf("下线当前设备 = %d, want 422", rr.Code)
			}
		} else {
			if rr := doJSON(h, "DELETE", apiPath("sessions", s.ID), nil, dadCookie); rr.Code != 204 {
				t.Fatalf("下线妈妈设备 = %d, want 204", rr.Code)
			}
		}
	}
	if rr := doJSON(h, "GET", "/api/me", nil, momCookie); rr.Code != 401 {
		t.Fatalf("被踢下线后 mom me = %d, want 401", rr.Code)
	}

	// 修改密码：当前会话保持有效，旧登录的其他会话被踢
	rr = doJSON(h, "POST", "/api/auth/login", map[string]any{"username": "dad04", "password": "password8"})
	dadOther := sessionCookie(rr)
	if rr := doJSON(h, "POST", "/api/auth/change-password", map[string]any{
		"currentPassword": "password8", "newPassword": "newpassword9",
	}, dadCookie); rr.Code != 204 {
		t.Fatalf("change-password = %d %s", rr.Code, rr.Body.String())
	}
	if rr := doJSON(h, "GET", "/api/me", nil, dadCookie); rr.Code != 200 {
		t.Fatalf("当前设备应保持登录, got %d", rr.Code)
	}
	if rr := doJSON(h, "GET", "/api/me", nil, dadOther); rr.Code != 401 {
		t.Fatalf("其他设备应被踢下线, got %d", rr.Code)
	}

	// 修改家庭名与个人称呼
	rr = doJSON(h, "PATCH", "/api/family", map[string]any{
		"name": "幸福之家", "displayName": "大爸爸",
	}, dadCookie)
	if rr.Code != 200 {
		t.Fatalf("PATCH /api/family = %d %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(h, "GET", "/api/family", nil, dadCookie)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "幸福之家") || !strings.Contains(rr.Body.String(), "大爸爸") {
		t.Fatalf("GET /api/family = %d %s", rr.Code, rr.Body.String())
	}
}
