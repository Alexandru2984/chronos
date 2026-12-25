package api

import (
	_ "embed"
	"net/http"

	"github.com/chronos-sim/chronos/internal/config"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/chronos-sim/chronos/internal/worker"
	"github.com/gin-gonic/gin"
)

//go:embed openapi.yaml
var openapiSpec []byte

func NewRouter(st *store.Store, runner *worker.Runner, cfg config.Config) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	r.Use(SecurityHeadersMiddleware())
	r.Use(CORSMiddleware(cfg.CORSAllowedOrigins))
	r.Use(RequestSizeLimitMiddleware(cfg.RequestMaxBytes))

	// Health & Readiness
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		if err := st.Pool().Ping(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not_ready", "error": "database unreachable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	// OpenAPI specification
	r.GET("/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", openapiSpec)
	})
	r.GET("/api/v1/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", openapiSpec)
	})

	authH := &AuthHandler{store: st, cfg: cfg}
	univH := &UniverseHandler{store: st}
	tlH := &TimelineHandler{store: st}
	simH := &SimHandler{store: st, runner: runner, cfg: cfg}

	v1 := r.Group("/api/v1")
	{
		auth := v1.Group("/auth")
		{
			auth.POST("/register", authH.Register)
			auth.POST("/login", authH.Login)

			protectedAuth := auth.Group("")
			protectedAuth.Use(AuthMiddleware(st, cfg))
			{
				protectedAuth.POST("/logout", authH.Logout)
				protectedAuth.GET("/me", authH.Me)
				protectedAuth.PATCH("/me", authH.UpdateMe)
			}
		}

		protected := v1.Group("")
		protected.Use(AuthMiddleware(st, cfg))
		{
			// Universes
			protected.GET("/universes", univH.List)
			protected.POST("/universes", univH.Create)
			protected.POST("/universes/import", univH.Import)
			protected.GET("/universes/:id", univH.Get)
			protected.PATCH("/universes/:id", univH.Update)
			protected.DELETE("/universes/:id", univH.Delete)
			protected.POST("/universes/:id/duplicate", univH.Duplicate)
			protected.GET("/universes/:id/export", univH.Export)
			protected.GET("/universes/:id/shares", univH.ListShares)
			protected.POST("/universes/:id/shares", univH.Share)
			protected.DELETE("/universes/:id/shares/:userId", univH.RevokeShare)

			protected.GET("/universes/:id/timelines", tlH.ListByUniverse)
			protected.POST("/universes/:id/timelines", tlH.CreateInUniverse)

			// Timelines
			protected.GET("/timelines/:id", tlH.Get)
			protected.PATCH("/timelines/:id", tlH.Update)
			protected.DELETE("/timelines/:id", tlH.Delete)
			protected.POST("/timelines/:id/fork", tlH.Fork)
			protected.POST("/timelines/:id/simulate", simH.Simulate)
			protected.GET("/timelines/:id/jobs", simH.ListTimelineJobs)

			protected.POST("/timelines/:id/factions", tlH.UpsertFaction)
			protected.PUT("/timelines/:id/factions", tlH.UpsertFaction)
			protected.DELETE("/timelines/:id/factions/:key", tlH.DeleteFaction)

			protected.POST("/timelines/:id/relationships", tlH.UpsertRelationship)
			protected.PUT("/timelines/:id/relationships", tlH.UpsertRelationship)
			protected.DELETE("/timelines/:id/relationships/:relId", tlH.DeleteRelationship)

			protected.POST("/timelines/:id/rules", tlH.UpsertRule)
			protected.PUT("/timelines/:id/rules", tlH.UpsertRule)
			protected.DELETE("/timelines/:id/rules/:key", tlH.DeleteRule)

			protected.GET("/timelines/:id/events", tlH.ListEvents)
			protected.POST("/timelines/:id/events", tlH.CreateEvent)

			protected.GET("/timelines/:id/snapshots", tlH.ListSnapshots)
			protected.GET("/timelines/:id/snapshots/:tick", tlH.GetSnapshot)
			protected.POST("/timelines/:id/replay", tlH.Replay)

			// Jobs
			protected.GET("/jobs/:id", simH.GetJob)
			protected.POST("/jobs/:id/cancel", simH.CancelJob)
			protected.GET("/jobs/:id/stream", simH.StreamJob)

			// Comparison
			protected.POST("/compare", simH.Compare)
		}
	}

	return r
}
