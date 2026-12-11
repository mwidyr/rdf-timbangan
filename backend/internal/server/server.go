// Package server builds the HTTP router. It lives outside cmd/api so tests exercise the very same
// routes and middleware the application serves.
package server

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/auth"
	"timbangan/internal/config"
	"timbangan/internal/handlers"
	appmw "timbangan/internal/middleware"
)

// NewRouter builds the router with the real clock.
func NewRouter(pool *pgxpool.Pool, cfg config.Config) http.Handler {
	return NewRouterWithClock(pool, cfg, nil)
}

// NewRouterWithClock lets tests pin "now", which the edit-window rules depend on.
func NewRouterWithClock(pool *pgxpool.Pool, cfg config.Config, now func() time.Time) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type", "X-Screen-Token"},
		// Without this the browser hides the file name the server picks for an export (dev runs cross-origin).
		ExposedHeaders: []string{"Content-Disposition"},
	}))

	authH := &handlers.AuthHandler{Pool: pool, JWTSecret: cfg.JWTSecret}
	usersH := &handlers.UsersHandler{Pool: pool}
	masterH := &handlers.MasterHandler{Pool: pool}
	receiptsH := &handlers.ReceiptsHandler{Pool: pool, Now: now}
	outputsH := &handlers.OutputsHandler{Pool: pool, Now: now}
	weighingsH := &handlers.WeighingsHandler{Pool: pool}
	importsH := &handlers.ImportsHandler{Pool: pool, Now: now}
	stockH := &handlers.StockHandler{Pool: pool, Now: now}
	targetsH := &handlers.TargetsHandler{Pool: pool}
	editReqH := &handlers.EditRequestsHandler{Pool: pool, Now: now}
	dashboardH := &handlers.DashboardHandler{Pool: pool, Now: now}
	regionsH := &handlers.RegionsHandler{Pool: pool, Now: now}
	auditH := &handlers.AuditHandler{Pool: pool, Now: now}
	historyH := &handlers.HistoryHandler{Pool: pool, Now: now}
	notesH := &handlers.NotesHandler{Pool: pool, Now: now}
	qualityH := &handlers.QualityHandler{Pool: pool, Now: now}
	tvH := &handlers.TVHandler{Pool: pool, Now: now, RefreshSeconds: cfg.TVRefreshSeconds}
	reportsH := &handlers.ReportsHandler{Pool: pool, Now: now}

	r.Get("/health", handlers.Health(pool))
	r.Route("/api", func(r chi.Router) {
		r.Get("/health", handlers.Health(pool))
		r.Post("/auth/login", authH.Login)

		// Videotron screens: no login, read-only, guarded by a per-screen token (never starts a session).
		r.Get("/tv/{slug}", tvH.Get)

		// Everything below needs a logged-in user. Feature routes are added here, one handler file
		// per module (see docs/10-implementation-plan.md); each group states which roles may use it.
		r.Group(func(r chi.Router) {
			r.Use(appmw.Authenticate(pool, cfg.JWTSecret))
			r.Get("/auth/me", authH.Me)
			r.Post("/auth/change-password", authH.ChangePassword)

			// Dashboard: every logged-in role (Pelihat included); the handler leaves out transaction rows
			// for Pelihat.
			r.Get("/dashboard", dashboardH.Get)
			r.Get("/dashboard/regions", regionsH.Get)

			// Screen links and tokens: Pengawas only.
			r.Route("/tv-screens", func(r chi.Router) {
				r.Use(appmw.RequireRole(auth.RolePlantManager))
				r.Get("/", tvH.List)
				r.Post("/{slug}/rotate", tvH.Rotate)
			})

			// Daily notes and quality trend: everyone who sees the dashboard reads; Pengawas and SPV write.
			dashWriters := appmw.RequireRole(auth.RolePlantManager, auth.RolePlantHead)
			r.Get("/daily-notes/", notesH.List)
			r.With(dashWriters).Post("/daily-notes/", notesH.Create)
			r.With(dashWriters).Delete("/daily-notes/{id}", notesH.Delete)
			r.Get("/quality-trends/", qualityH.Get)
			r.With(dashWriters).Put("/quality-trends/", qualityH.Put)

			// Stock: everyone reads (Pelihat sees the summary figures); opening balances are supervisors'.
			r.Get("/stock", stockH.List)
			r.Route("/stock/openings", func(r chi.Router) {
				r.Use(appmw.RequireRole(auth.RolePlantManager, auth.RolePlantHead))
				r.Get("/", stockH.Openings)
				r.Put("/", stockH.SetOpening)
			})
			r.Route("/targets/{month}", func(r chi.Router) {
				r.Use(appmw.RequireRole(auth.RolePlantManager, auth.RolePlantHead))
				r.Get("/", targetsH.Get)
				r.Put("/", targetsH.Put)
			})

			// Master data: everyone logged in may read (dropdowns, filters); only Plant Manager and
			// Kepala Pelaksana may change it.
			r.Route("/master/{kind}", func(r chi.Router) {
				r.Get("/", masterH.List)
				r.With(appmw.RequireRole(auth.RolePlantManager, auth.RolePlantHead)).Post("/", masterH.Create)
				r.With(appmw.RequireRole(auth.RolePlantManager, auth.RolePlantHead)).Patch("/{id}", masterH.Update)
			})

			// Transactions: Plant Manager, Kepala Pelaksana and Admin Timbangan work with them; the
			// Pelihat role has no access. Who may edit or delete a given row depends on its date and
			// is decided inside the handlers (internal/editrules). Verification is supervisors only.
			ops := []string{auth.RolePlantManager, auth.RolePlantHead, auth.RoleWeighingAdmin}
			supervisors := []string{auth.RolePlantManager, auth.RolePlantHead}
			r.Group(func(r chi.Router) {
				r.Use(appmw.RequireRole(ops...))
				r.Get("/weighings/", weighingsH.List)
				r.Route("/receipts", func(r chi.Router) {
					r.Get("/", receiptsH.List)
					r.Get("/export", receiptsH.Export)
					r.Post("/", receiptsH.Create)
					r.Get("/{id}", receiptsH.Get)
					r.Get("/{id}/history", historyH.History("receipts"))
					r.Put("/{id}", receiptsH.Update)
					r.Delete("/{id}", receiptsH.Delete)
					r.With(appmw.RequireRole(supervisors...)).Patch("/{id}/verification", receiptsH.SetVerification)
				})
				r.Route("/outputs", func(r chi.Router) {
					r.Get("/", outputsH.List)
					r.Get("/export", outputsH.Export)
					r.Post("/", outputsH.Create)
					r.Get("/{id}", outputsH.Get)
					r.Get("/{id}/history", historyH.History("outputs"))
					r.Put("/{id}", outputsH.Update)
					r.Delete("/{id}", outputsH.Delete)
					r.With(appmw.RequireRole(supervisors...)).Patch("/{id}/verification", outputsH.SetVerification)
				})
			})

			// Audit log and category reports: supervisors only. The audit log is read-only by design;
			// exports (here and on the transaction lists) are themselves written to it.
			r.Route("/audit-logs", func(r chi.Router) {
				r.Use(appmw.RequireRole(supervisors...))
				r.Get("/", auditH.List)
				r.Get("/options", auditH.Options)
				r.Get("/export", auditH.Export)
			})
			r.Route("/reports/{kind}", func(r chi.Router) {
				r.Use(appmw.RequireRole(supervisors...))
				r.Get("/", reportsH.Get)
				r.Get("/export", reportsH.Export)
			})

			// Edit requests. Anggota and SPV file them; SPV and Pengawas decide them (the handler checks
			// which stage a caller may decide). Pelihat has no access at all.
			r.Route("/edit-requests", func(r chi.Router) {
				r.Use(appmw.RequireRole(ops...))
				r.Get("/", editReqH.List)
				r.Get("/count", editReqH.Count)
				r.With(appmw.RequireRole(auth.RoleWeighingAdmin, auth.RolePlantHead)).Post("/", editReqH.Create)
				r.With(appmw.RequireRole(supervisors...)).Post("/{id}/decision", editReqH.Decide)
			})

			// Excel import: supervisors only. Upload creates a preview; nothing is written until confirm.
			r.Route("/imports", func(r chi.Router) {
				r.Use(appmw.RequireRole(supervisors...))
				r.Get("/", importsH.List)
				r.Post("/", importsH.Upload)
				r.Post("/{id}/evaluate", importsH.Evaluate)
				r.Post("/{id}/confirm", importsH.Confirm)
				r.Post("/{id}/cancel", importsH.Cancel)
				r.Post("/{id}/problems", importsH.Problems)
			})

			r.Route("/users", func(r chi.Router) {
				r.Use(appmw.RequireRole(auth.RolePlantManager))
				r.Get("/", usersH.List)
				r.Post("/", usersH.Create)
				r.Patch("/{id}", usersH.Update)
				r.Post("/{id}/reset-password", usersH.ResetPassword)
			})
		})
	})
	return r
}
