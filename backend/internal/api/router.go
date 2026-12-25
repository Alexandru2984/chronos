package api

import (
	"net/http"

	"github.com/chronos/backend/internal/config"
	"github.com/chronos/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewRouter(cfg *config.Config, svc *service.ChronosService, pool *pgxpool.Pool) *gin.Engine {
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(SecurityHeadersMiddleware())
	r.Use(CORSMiddleware(cfg.AllowedOrigins))
	r.Use(BodyLimitMiddleware(cfg.MaxRequestBodySize))

	srv := NewServer(svc, pool, cfg.CookieSecure, cfg.SessionTTL)

	r.GET("/healthz", srv.Healthz)
	r.GET("/readyz", srv.Readyz)

	v1 := r.Group("/api/v1")
	{
		v1.GET("/openapi.yaml", srv.OpenAPISpec)

		// Public auth endpoints
		v1.POST("/auth/register", srv.Register)
		v1.POST("/auth/login", srv.Login)
		v1.POST("/auth/logout", srv.Logout)

		// Public read-only shared universe endpoint (by capability share token)
		v1.GET("/shared/:token", srv.GetSharedUniverse)
		v1.GET("/shared/:token/timelines/:id/snapshots", srv.ListSharedSnapshots)
		v1.GET("/shared/:token/timelines/:id/snapshots/:tick", srv.GetSharedSnapshot)

		// Protected API endpoints
		authed := v1.Group("")
		authed.Use(AuthMiddleware(svc))
		{
			authed.GET("/auth/me", srv.Me)
			authed.PATCH("/auth/me", srv.UpdateMe)
			authed.POST("/auth/password", srv.ChangePassword)

			authed.GET("/universes", srv.ListUniverses)
			authed.POST("/universes", srv.CreateUniverse)
			authed.POST("/universes/import", srv.ImportUniverse)
			authed.GET("/universes/:id", srv.GetUniverse)
			authed.PATCH("/universes/:id", srv.UpdateUniverse)
			authed.DELETE("/universes/:id", srv.DeleteUniverse)
			authed.POST("/universes/:id/duplicate", srv.DuplicateUniverse)
			authed.PUT("/universes/:id/entities", srv.ReplaceUniverseEntities)
			authed.GET("/universes/:id/export", srv.ExportUniverse)
			authed.GET("/universes/:id/shares", srv.ListShares)
			authed.POST("/universes/:id/shares", srv.CreateShare)
			authed.DELETE("/universes/:id/shares/:shareId", srv.RevokeShare)

			authed.GET("/universes/:id/timelines", srv.ListTimelines)
			authed.POST("/universes/:id/timelines", srv.CreateTimeline)

			authed.GET("/timelines/:id", srv.GetTimeline)
			authed.PATCH("/timelines/:id", srv.UpdateTimeline)
			authed.DELETE("/timelines/:id", srv.DeleteTimeline)
			authed.POST("/timelines/:id/fork", srv.ForkTimeline)
			authed.POST("/timelines/:id/simulate", srv.SimulateTimeline)
			authed.POST("/timelines/:id/replay", srv.ReplayTimeline)
			authed.GET("/timelines/:id/snapshots", srv.ListSnapshots)
			authed.GET("/timelines/:id/snapshots/:tick", srv.GetSnapshot)
			authed.GET("/timelines/:id/rules", srv.ListTimelineRules)
			authed.POST("/timelines/:id/rules", srv.CreateTimelineRule)
			authed.DELETE("/timelines/:id/rules/:ruleId", srv.DeleteTimelineRule)
			authed.GET("/timelines/:id/events", srv.ListTimelineEvents)
			authed.POST("/timelines/:id/events", srv.CreateTimelineEvent)
			authed.DELETE("/timelines/:id/events/:eventId", srv.DeleteTimelineEvent)
			authed.GET("/timelines/:id/jobs", srv.ListTimelineJobs)

			authed.GET("/jobs/:id", srv.GetJob)
			authed.POST("/jobs/:id/cancel", srv.CancelJob)
			authed.GET("/jobs/:id/stream", srv.StreamJob)

			authed.POST("/compare", srv.CompareTimelines)
		}
	}

	r.NoRoute(func(c *gin.Context) {
		writeError(c, http.StatusNotFound, "route_not_found", "Endpoint not found")
	})

	return r
}
