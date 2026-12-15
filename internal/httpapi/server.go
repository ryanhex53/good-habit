// Package httpapi 是 HTTP 层（设计文档 §6.9）：标准库方法路由、
// JSON 编解码、错误信封、中间件链（请求ID → 日志 → 限流 → 会话）、
// 角色门与静态资源（Task 23 接入）。
package httpapi

import (
	"io/fs"
	"net/http"
	"time"

	"good-habit/internal/auth"
	"good-habit/internal/config"
	"good-habit/internal/db"
	"good-habit/internal/ledger"
	"good-habit/internal/ratelimit"
	"good-habit/internal/store"
)

// Deps 是 httpapi 的全部依赖注入。
type Deps struct {
	Cfg     config.Config
	DBs     *db.DBs
	Store   *store.Store
	Auth    *auth.Service
	Enqueue func(ledger.Op)
	// Flush 是组提交屏障（写后读路径用；nil = 无 writer，跳过屏障）。
	Flush func() error
	// Static 是前端构建产物（nil = 不提供静态服务，纯 API 模式）。
	Static fs.FS

	// RateGeneral 是每 IP 每分钟全局请求上限；0 → 240。
	RateGeneral int64
}

// server 承载全部 handler；一个进程一个实例。
type server struct {
	deps           Deps
	generalLimiter *ratelimit.Limiter
	authLimiter    *ratelimit.Limiter // /api/auth/*：每 IP 10 次/分钟
	draw           *drawService
	pet            *petService
	achv           *achievementService
}

func newServer(deps Deps) *server {
	max := deps.RateGeneral
	if max <= 0 {
		max = 240
	}
	return &server{
		deps:           deps,
		generalLimiter: ratelimit.New(time.Minute, max),
		authLimiter:    ratelimit.New(time.Minute, 10),
		draw:           newDrawService(deps),
		pet:            newPetService(deps),
		achv:           newAchievementService(deps),
	}
}

// routes 注册全部端点并返回裸 mux（测试可直接追加路由）。
func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)

	mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("POST /api/auth/pair-child", s.handlePairChild)
	mux.HandleFunc("GET /api/auth/invite-info", s.handleInviteInfo)
	mux.HandleFunc("POST /api/auth/enter-kid", RequireRole("parent", s.handleEnterKid))
	mux.HandleFunc("POST /api/auth/exit-kid", s.handleExitKid)
	mux.HandleFunc("POST /api/auth/change-password", RequireRole("parent", s.handleChangePassword))
	mux.HandleFunc("GET /api/me", s.handleMe)

	mux.HandleFunc("GET /api/family", RequireRole("parent", s.handleFamilyGet))
	mux.HandleFunc("PATCH /api/family", RequireRole("parent", s.handleFamilyUpdate))
	mux.HandleFunc("PUT /api/family/pin", RequireRole("parent", s.handleFamilyPINPut))
	mux.HandleFunc("POST /api/family/invite-code", RequireRole("parent", s.handleFamilyInviteCreate))
	mux.HandleFunc("DELETE /api/family/invite-code", RequireRole("parent", s.handleFamilyInviteDelete))
	mux.HandleFunc("GET /api/sessions", RequireRole("parent", s.handleSessionsList))
	mux.HandleFunc("DELETE /api/sessions/{id}", RequireRole("parent", s.handleSessionDelete))

	mux.HandleFunc("GET /api/children", RequireRole("parent", s.handleChildrenList))
	mux.HandleFunc("POST /api/children", RequireRole("parent", s.handleChildCreate))
	mux.HandleFunc("PATCH /api/children/{id}", RequireRole("parent", s.handleChildUpdate))
	mux.HandleFunc("POST /api/children/{id}/pair-code", RequireRole("parent", s.handleChildPairCode))

	mux.HandleFunc("GET /api/reward-items", RequireRole("parent", s.handleItemsList))
	mux.HandleFunc("POST /api/reward-items", RequireRole("parent", s.handleItemCreate))
	mux.HandleFunc("PATCH /api/reward-items/{id}", RequireRole("parent", s.handleItemUpdate))
	mux.HandleFunc("DELETE /api/reward-items/{id}", RequireRole("parent", s.handleItemDelete))

	mux.HandleFunc("GET /api/achievements", RequireRole("parent", s.handleAchievementsList))
	mux.HandleFunc("POST /api/achievements", RequireRole("parent", s.handleAchievementCreate))
	mux.HandleFunc("PATCH /api/achievements/{id}", RequireRole("parent", s.handleAchievementUpdate))
	mux.HandleFunc("DELETE /api/achievements/{id}", RequireRole("parent", s.handleAchievementDelete))
	mux.HandleFunc("POST /api/achievements/settle", RequireRole("child", s.handleAchievementSettle))

	mux.HandleFunc("GET /api/prizes", RequireRole("parent", s.handlePrizesList))
	mux.HandleFunc("POST /api/prizes", RequireRole("parent", s.handlePrizeCreate))
	mux.HandleFunc("PATCH /api/prizes/{id}", RequireRole("parent", s.handlePrizeUpdate))
	mux.HandleFunc("DELETE /api/prizes/{id}", RequireRole("parent", s.handlePrizeDelete))

	mux.HandleFunc("GET /api/wheel-config", RequireRole("parent", s.handleWheelConfigGet))
	mux.HandleFunc("PUT /api/wheel-config", RequireRole("parent", s.handleWheelConfigPut))
	mux.HandleFunc("GET /api/pet-config", RequireRole("parent", s.handlePetConfigGet))
	mux.HandleFunc("PUT /api/pet-config", RequireRole("parent", s.handlePetConfigPut))

	mux.HandleFunc("POST /api/bootstrap", RequireRole("parent", s.handleBootstrap))

	mux.HandleFunc("POST /api/earnings", RequireRole("parent", s.handleEarning))
	mux.HandleFunc("POST /api/adjustments", RequireRole("parent", s.handleAdjustment))

	mux.HandleFunc("POST /api/draws", RequireRole("child", s.handleDraw))
	mux.HandleFunc("POST /api/draws/{uuid}/choose", RequireRole("child", s.handleChoose))
	mux.HandleFunc("PATCH /api/draws/{uuid}/fulfill", RequireRole("parent", s.handleFulfill))

	mux.HandleFunc("GET /api/pet", RequireRole("child", s.handlePetGet))
	mux.HandleFunc("GET /api/pet/collection", RequireRole("child", s.handlePetCollection))
	mux.HandleFunc("POST /api/pet/adopt", RequireRole("child", s.handlePetAdopt))
	mux.HandleFunc("POST /api/pet/{uuid}/feed", RequireRole("child", s.handlePetAct("feed")))
	mux.HandleFunc("POST /api/pet/{uuid}/bath", RequireRole("child", s.handlePetAct("bath")))
	mux.HandleFunc("POST /api/pet/{uuid}/treat", RequireRole("child", s.handlePetAct("treat")))
	mux.HandleFunc("PATCH /api/pet/{uuid}", RequireRole("child", s.handlePetRename))

	mux.HandleFunc("GET /api/guide", RequireRole("child", s.handleGuide))
	mux.HandleFunc("GET /api/wheel", RequireRole("child", s.handleWheel))
	mux.HandleFunc("GET /api/overview", RequireRole("parent", s.handleOverview))
	mux.HandleFunc("GET /api/ledger", s.handleLedger) // 双角色：child 限自己 / parent 全家
	mux.HandleFunc("GET /api/draws", RequireRole("parent", s.handleDrawsList))

	if s.deps.Static != nil {
		RegisterStatic(mux, s.deps.Static)
	}
	return mux
}

// New 返回完整中间件链包装的 http.Handler。
// 注：计划原文写返回 *http.ServeMux，但链必须包在 mux 外层，
// 故返回 http.Handler（ServeHTTP/http.Server.Handler 均可直接消费）。
func New(deps Deps) http.Handler {
	s := newServer(deps)
	return s.chain(s.routes())
}

func (s *server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
