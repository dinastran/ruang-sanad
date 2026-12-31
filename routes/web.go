package routes

import (
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/maulanashalihin/laju-go/app/handlers"
	"github.com/maulanashalihin/laju-go/app/middlewares"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
)

type Handlers struct {
	Public                      *handlers.PublicHandler
	Auth                        *handlers.AuthHandler
	App                         *handlers.AppHandler
	Upload                      *handlers.UploadHandler
	PasswordReset               *handlers.PasswordResetHandler
	Santri                      *handlers.SantriHandler
	Onboarding                  *handlers.OnboardingHandler
	SantriStatus                *handlers.SantriStatusHandler
	SantriAnalytics             *handlers.SantriAnalyticsHandler
	Kelas                       *handlers.KelasHandler
	KelasPerGuru                *handlers.KelasPerGuruHandler
	Master                      *handlers.MasterHandler
	Import                      *handlers.ImportHandler
	Laporan                     *handlers.LaporanHandler
	Admin                       *handlers.AdminHandler
	Dashboard                   *handlers.DashboardHandler
	Guru                        *handlers.GuruHandler
	Pertemuan                   *handlers.PertemuanHandler
	JadwalPertemuan             *handlers.JadwalPertemuanHandler
	Riayah                      *handlers.RiayahHandler
	RiayahSantri                *handlers.RiayahSantriHandler
	Tasbih                      *handlers.TasbihHandler
	RiayahTindakLanjut          *handlers.RiayahTindakLanjutHandler
	KoordinatorGuru             *handlers.KoordinatorGuruHandler
	KoordinatorGuruDirectory    *handlers.KoordinatorGuruDirectoryHandler
	GuruProfil                  *handlers.GuruProfilHandler
	KoordinatorMonitoring       *handlers.KoordinatorMonitoringHandler
	KoordinatorFeatures         *handlers.KoordinatorFeaturesHandler
	Kunjungan                   *handlers.KunjunganHandler
	KoordinatorAttendanceExport *handlers.KoordinatorAttendanceExportHandler
	Notifications               *handlers.NotificationHandler
	TSI                         *handlers.TSIHandler
	Tagihan                     *handlers.TagihanHandler
	TagihanMassal               *handlers.TagihanMassalHandler
	KeuanganDashboard           *handlers.KeuanganDashboardHandler
	Ujroh                       *handlers.UjrohHandler
	UjrohKomponen               *handlers.UjrohKomponenHandler
	Kasbon                      *handlers.KasbonHandler
	ProductCRM                  *handlers.ProductCRMHandler
	ProductOrders               *handlers.ProductOrderHandler
	MCP                         *handlers.MCPHandler
	OAuth                       *handlers.OAuthHandler
	AIAkses                     *handlers.AIAksesHandler
	CsAiIngest                  *handlers.CsAiIngestHandler
	Leads                       *handlers.LeadHandler
	LeadClosing                 *handlers.LeadClosingHandler
	LeadLaporan                 *handlers.LeadLaporanHandler
	LeadPriority                *handlers.LeadPriorityHandler
	LeadSources                 *handlers.LeadSourceHandler
	LeadPrograms                *handlers.LeadProgramHandler
	ProgramKelas                *handlers.ProgramKelasHandler
	ProgramIjazah               *handlers.ProgramIjazahHandler
	IjazahCetak                 *handlers.IjazahCetakHandler
	RegistrationPublic          *handlers.RegistrationPublicHandler
	AffiliatePublic             *handlers.AffiliatePublicHandler
	Affiliate                   *handlers.AffiliateHandler
	RegistrationLinks           *handlers.RegistrationLinkHandler
	XenditWebhook               *handlers.XenditWebhookHandler
	MetaCAPI                    *handlers.MetaCAPIHandler
	MetaAds                     *handlers.MetaAdsHandler
	LeadFollowups               *handlers.LeadFollowupHandler
	IntegrasiWhatsApp           *handlers.IntegrasiWhatsAppHandler
	JadwalPenawaran             *handlers.JadwalPenawaranHandler
	Sapa                        *handlers.SapaHandler
	Pengingat                   *handlers.PengingatHandler
	Rapor                       *handlers.RaporHandler
	Todo                        *handlers.TodoAdminKelasHandler
	SapaWebhook                 *handlers.SapaWebhookHandler
	Broadcast                   *handlers.BroadcastHandler
	BroadcastKontak             *handlers.BroadcastKontakHandler
	BroadcastWebhook            *handlers.BroadcastWebhookHandler
	APIV1                       *handlers.APIV1Handler
	IntegrasiAPI                *handlers.IntegrasiAPIHandler
	PWA                         *handlers.PWAHandler
}

func SetupRoutes(app *fiber.App, h Handlers, store *session.Store, userService *services.UserService, mailerService *services.MailerService, csrfMiddleware *middlewares.CSRFMiddleware) {
	setupStaticRoutes(app)
	// Service worker aplikasi Tasbih (PWA) — harus di root agar scope = seluruh situs.
	if h.PWA != nil {
		app.Get("/sw.js", h.PWA.ServiceWorker)
	}
	setupPublicRoutes(app, h.Public)
	setupAuthRoutes(app, h.Auth, h.PasswordReset, store, mailerService, csrfMiddleware)
	setupAppRoutes(app, h, store, userService, csrfMiddleware)
	setupAdminRoutes(app, h, store, userService, csrfMiddleware)
	setupMCPRoutes(app, h.MCP)
	setupAPIV1Routes(app, h.APIV1)
	setupOAuthRoutes(app, h.OAuth, store, csrfMiddleware)
	setupIntegrationRoutes(app, h.CsAiIngest)
	// GOWA device admin_kelas → kotak masuk Sapa Mahasantri (HMAC-signed, no session/CSRF).
	if h.SapaWebhook != nil {
		app.Post("/integrations/gowa/admin-kelas", h.SapaWebhook.Receive)
	}
	// GOWA broadcast devices → replies and STOP for the Broadcast menu (HMAC-signed).
	if h.BroadcastWebhook != nil {
		app.Post("/integrations/gowa/broadcast", h.BroadcastWebhook.Receive)
	}
	setupProgramPublicRoutes(app, h.LeadPrograms)
	setupIjazahPublicRoutes(app, h.ProgramIjazah, h.IjazahCetak)
	setupRegistrationPublicRoutes(app, h.RegistrationPublic)
	if h.AffiliatePublic != nil {
		app.Get("/r/:kode", middlewares.AffiliateClickRateLimit.Limit(), h.AffiliatePublic.Redirect)
	}
	if h.Affiliate != nil {
		app.Get("/affiliate/daftar", h.Affiliate.SignupPage)
		app.Post("/affiliate/daftar", middlewares.DaftarRateLimit.Limit(), h.Affiliate.SignupSubmit)
		app.Get("/affiliate/aktivasi/:token", h.Affiliate.ActivatePage)
		app.Post("/affiliate/aktivasi/:token", middlewares.DaftarRateLimit.Limit(), h.Affiliate.ActivateSubmit)
	}
	if h.XenditWebhook != nil {
		// Machine endpoint: authenticated by x-callback-token, no session/CSRF.
		app.Post("/webhooks/xendit", h.XenditWebhook.Handle)
	}
}

// setupRegistrationPublicRoutes exposes the public registration form and the
// manual payment page. No login or CSRF: the form carries a signed render
// token, and submits/uploads are rate limited per IP.
func setupRegistrationPublicRoutes(app *fiber.App, h *handlers.RegistrationPublicHandler) {
	if h == nil {
		return
	}
	app.Get("/daftar/bayar/:ref", h.BayarPage)
	app.Post("/daftar/bayar/:ref/bukti", middlewares.DaftarUploadRateLimit.Limit(), h.UploadBukti)
	app.Post("/daftar/bayar/:ref/gateway", middlewares.DaftarUploadRateLimit.Limit(), h.StartGateway)
	app.Get("/daftar/bayar/:ref/status", h.BayarStatus)
	app.Get("/daftar/:slug", h.Page)
	app.Post("/daftar/:slug", middlewares.DaftarRateLimit.Limit(), h.Submit)
}

// setupProgramPublicRoutes exposes the public attendance link that hosts
// share in the Zoom chat of a short program session. No login: participants
// identify themselves with their registration WhatsApp number.
func setupProgramPublicRoutes(app *fiber.App, h *handlers.LeadProgramHandler) {
	if h == nil {
		return
	}
	app.Get("/hadir/:token", h.HadirPage)
	app.Post("/hadir/:token", middlewares.HadirRateLimit.Limit(), h.HadirSubmit)
}

// setupIjazahPublicRoutes exposes the private certificate data form a
// participant who passed a short program opens from their own link. No
// login: the unguessable per-participant token is the key.
func setupIjazahPublicRoutes(app *fiber.App, h *handlers.ProgramIjazahHandler, cetak *handlers.IjazahCetakHandler) {
	if h == nil {
		return
	}
	app.Get("/ijazah/:token", h.Page)
	app.Get("/ijazah/:token/foto", h.PublicFoto)
	app.Post("/ijazah/:token", middlewares.IjazahRateLimit.Limit(), h.Submit)
	if cetak != nil {
		app.Get("/ijazah/:token/unduh/:jenis", middlewares.IjazahUnduhRateLimit.Limit(), cetak.PublicPDF)
	}
}

// IjazahRoles may open the Ijazah Program page: fill in the teacher, check
// participants' data and print certificates. admin_kelas gets this page only,
// not the CRM program page (see LeadRoles).
var IjazahRoles = []string{"admin_kelas", "cs", "super_admin"}

// ijazahCetakRoutes registers the printing actions under one page's path.
func ijazahCetakRoutes(r fiber.Router, base string, role fiber.Handler, h *handlers.IjazahCetakHandler) {
	r.Post(base+"/guru/salin", role, h.SalinGuru)
	r.Post(base+"/guru/:jenis", role, h.SimpanGuru)
	r.Get(base+"/guru/:jenis/:berkas", role, h.BerkasGuru)
	r.Get(base+"/contoh/:jenis", role, h.Contoh)
	r.Get(base+"/pdf-zip", role, h.Zip)
	r.Get(base+"/:oid/pdf/:jenis", role, h.PDF)
}

// setupIjazahProgramRoutes registers the Ijazah Program page.
func setupIjazahProgramRoutes(protected fiber.Router, store *session.Store, userService *services.UserService, h Handlers) {
	if h.ProgramIjazah == nil || h.IjazahCetak == nil {
		return
	}
	role := middlewares.RoleRequired(store, userService, IjazahRoles...)
	protected.Get("/ijazah-program", role, h.IjazahCetak.Index)
	const base = "/ijazah-program/:pid"
	protected.Get(base, role, h.IjazahCetak.Show)
	ijazahCetakRoutes(protected, base, role, h.IjazahCetak)
	protected.Get(base+"/:oid/foto", role, h.ProgramIjazah.Foto)
	protected.Put(base+"/:oid/setujui", role, h.ProgramIjazah.Setujui)
	protected.Put(base+"/:oid/perbaikan", role, h.ProgramIjazah.Perbaikan)
}

// setupIntegrationRoutes exposes machine-to-machine endpoints. They sit
// outside /app (no session/CSRF); each handler authenticates its caller.
func setupIntegrationRoutes(app *fiber.App, csAi *handlers.CsAiIngestHandler) {
	if csAi == nil {
		return
	}
	app.Post("/integrations/cs-ai/events", csAi.Guard, middlewares.CSAIIngestRateLimit.Limit(), csAi.Events)
	app.Get("/integrations/cs-ai/jadwal", csAi.Guard, csAi.Jadwal)
	app.Get("/integrations/cs-ai/sumber-lead", csAi.Guard, csAi.LeadSourceTriggers)
}

// setupMCPRoutes exposes the read-only AI agent endpoint. It sits outside
// /app: no session cookie or CSRF token; each request carries a bearer token
// created on /app/ai-akses.
func setupMCPRoutes(app *fiber.App, h *handlers.MCPHandler) {
	if h == nil {
		return
	}
	app.Post("/mcp", middlewares.MCPRateLimit.Limit(), h.Handle)
	app.Get("/mcp", h.MethodNotAllowed)
	app.Delete("/mcp", h.MethodNotAllowed)
}

// setupAPIV1Routes exposes read-only dashboard data to other platforms. Each
// request is authenticated by an API key from /app/integrasi-api, without a
// session or CSRF token. It is meant for servers: a key in browser code is
// public.
func setupAPIV1Routes(app *fiber.App, h *handlers.APIV1Handler) {
	if h == nil {
		return
	}
	api := app.Group("/api/v1", middlewares.APIV1RateLimit.Limit(), h.Masuk)
	api.Get("/", h.Info)
	api.Get("/sumber", h.Sumber)
	api.Get("/openapi.json", h.OpenAPI)
	api.Get("/perubahan", h.Perubahan)
	api.Get("/data/:sumber", h.Data)
	api.Get("/data/:sumber/:id", h.Satu)
	api.Get("/laporan", h.DaftarLaporan)
	api.Get("/laporan/:nama", h.Laporan)
	api.All("/*", h.TidakAda)
}

// setupOAuthRoutes exposes the OAuth 2.1 authorization server Claude.ai and
// ChatGPT use to connect to /mcp. Discovery, registration, token and revoke
// are machine endpoints (no session/CSRF); the consent page uses the normal
// login session and CSRF protection.
func setupOAuthRoutes(app *fiber.App, h *handlers.OAuthHandler, store *session.Store, csrfMiddleware *middlewares.CSRFMiddleware) {
	if h == nil {
		return
	}
	app.Get("/.well-known/oauth-protected-resource", h.ProtectedResourceMetadata)
	app.Get("/.well-known/oauth-protected-resource/mcp", h.ProtectedResourceMetadata)
	app.Get("/.well-known/oauth-authorization-server", h.AuthorizationServerMetadata)
	app.Get("/.well-known/oauth-authorization-server/mcp", h.AuthorizationServerMetadata)
	app.Post("/oauth/register", middlewares.OAuthRegisterRateLimit.Limit(), h.Register)
	app.Post("/oauth/token", middlewares.OAuthTokenRateLimit.Limit(), h.Token)
	app.Post("/oauth/revoke", middlewares.OAuthTokenRateLimit.Limit(), h.Revoke)
	app.Get("/oauth/authorize", csrfMiddleware.Protect(), h.Authorize)
	app.Post("/oauth/authorize", middlewares.AuthRequired(store), csrfMiddleware.Protect(), h.Approve)
}

func setupStaticRoutes(app *fiber.App) {
	app.Static("/dist", "./dist", fiber.Static{
		CacheDuration: 365 * 24 * time.Hour,
		MaxAge:        31536000,
		// Compress disabled on purpose: Fiber's Static compression writes cached
		// .fiber.gz/.br files next to the assets, which fails when dist is a
		// read-only deploy dir (systemd ProtectSystem=strict) → 404 on gzip
		// requests. Cloudflare (and any reverse proxy) compresses at the edge.
	})
	app.Static("/assets", "./dist/assets", fiber.Static{
		CacheDuration: 365 * 24 * time.Hour,
		MaxAge:        31536000,
		// Compress disabled on purpose: Fiber's Static compression writes cached
		// .fiber.gz/.br files next to the assets, which fails when dist is a
		// read-only deploy dir (systemd ProtectSystem=strict) → 404 on gzip
		// requests. Cloudflare (and any reverse proxy) compresses at the edge.
	})
	app.Static("/public", "./public", fiber.Static{
		CacheDuration: 1 * time.Hour,
		MaxAge:        3600,
	})
	app.Static("/storage", "./storage", fiber.Static{
		CacheDuration: 24 * time.Hour,
		MaxAge:        86400,
	})
}

func setupPublicRoutes(app *fiber.App, handler *handlers.PublicHandler) {
	app.Get("/", handler.Index)
	app.Get("/about", handler.About)
}

func setupAuthRoutes(app *fiber.App, authHandler *handlers.AuthHandler, passwordResetHandler *handlers.PasswordResetHandler, store *session.Store, mailerService *services.MailerService, csrfMiddleware *middlewares.CSRFMiddleware) {
	app.Get("/login", middlewares.Guest(store), authHandler.ShowLoginForm)
	app.Post("/login", middlewares.Guest(store), authHandler.Login, middlewares.AuthRateLimit.Limit())
	app.Get("/register", middlewares.Guest(store), authHandler.ShowRegisterForm)
	app.Post("/register", middlewares.Guest(store), authHandler.Register, middlewares.AuthRateLimit.Limit())
	app.Get("/auth/google", authHandler.GoogleLogin)
	app.Get("/auth/google/callback", authHandler.GoogleCallback)
	app.Post("/logout", middlewares.AuthRequired(store), csrfMiddleware.Protect(), authHandler.Logout)
	app.Get("/forgot-password", passwordResetHandler.ShowForgotPasswordForm)
	app.Post("/forgot-password", passwordResetHandler.SendResetLink, middlewares.PasswordResetRateLimit.Limit())
	app.Get("/reset-password/:token", passwordResetHandler.ShowResetPasswordForm)
	app.Post("/reset-password/:token", passwordResetHandler.ResetPassword)
}

func setupAppRoutes(app *fiber.App, h Handlers, store *session.Store, userService *services.UserService, csrfMiddleware *middlewares.CSRFMiddleware) {
	protected := app.Group("/app", middlewares.AuthRequired(store), middlewares.AffiliateRoleGuard(middlewares.SessionRole(store, userService)))
	protected.Use(csrfMiddleware.Protect())

	// Dashboard (all roles)
	protected.Get("/", h.Dashboard.Index)

	// Profile
	protected.Get("/profile", h.App.Profile)
	if h.Affiliate != nil {
		// Affiliate Saya: any login with an active affiliate row (guru or external).
		protected.Get("/affiliate", h.Affiliate.Me)
		protected.Put("/affiliate/rekening", h.Affiliate.UpdateRekening)
	}
	protected.Put("/profile", h.App.UpdateProfile)
	protected.Put("/profile/password", h.App.UpdatePassword)
	protected.Put("/notifications/:id/read", h.Notifications.MarkRead)

	// Tasbih digital — pribadi, semua role yang login. Menu hanya untuk role user;
	// role lain mengakses lewat link. Data di-scope ke user_id sesi.
	protected.Get("/tasbih", h.Tasbih.Index)
	protected.Get("/tasbih/dashboard", h.Tasbih.Dashboard)
	protected.Get("/tasbih/riwayat", h.Tasbih.Riwayat)
	protected.Post("/tasbih/sync", h.Tasbih.Sync)
	protected.Put("/tasbih/target", h.Tasbih.SetTargetHarian)
	protected.Post("/tasbih/dzikir", h.Tasbih.BuatDzikir)
	protected.Put("/tasbih/dzikir/:id/target", h.Tasbih.SetTargetDzikir)
	protected.Put("/tasbih/dzikir/:id", h.Tasbih.UbahDzikir)
	protected.Delete("/tasbih/dzikir/:id", h.Tasbih.ArsipkanDzikir)

	// Akses AI: personal tokens for AI agents (MCP). Role is checked in the
	// service so the page can explain why a role has no access yet.
	if h.AIAkses != nil {
		protected.Get("/ai-akses", h.AIAkses.Index)
		protected.Post("/ai-akses/token", h.AIAkses.Store)
		protected.Delete("/ai-akses/token/:id", h.AIAkses.Revoke)
		protected.Put("/ai-akses/token/:id/kontak", h.AIAkses.Kontak)
	}

	// API keys and webhooks for other platforms
	if h.IntegrasiAPI != nil {
		hanyaSuperAdmin := middlewares.RoleRequired(store, userService, "super_admin")
		protected.Get("/integrasi-api", hanyaSuperAdmin, h.IntegrasiAPI.Index)
		protected.Post("/integrasi-api/kunci", hanyaSuperAdmin, h.IntegrasiAPI.BuatKunci)
		protected.Put("/integrasi-api/kunci/:id", hanyaSuperAdmin, h.IntegrasiAPI.UbahKunci)
		protected.Delete("/integrasi-api/kunci/:id", hanyaSuperAdmin, h.IntegrasiAPI.CabutKunci)
		protected.Post("/integrasi-api/webhook", hanyaSuperAdmin, h.IntegrasiAPI.BuatWebhook)
		protected.Put("/integrasi-api/webhook/:id", hanyaSuperAdmin, h.IntegrasiAPI.UbahWebhook)
		protected.Post("/integrasi-api/webhook/:id/tes", hanyaSuperAdmin, h.IntegrasiAPI.TesWebhook)
		protected.Delete("/integrasi-api/webhook/:id", hanyaSuperAdmin, h.IntegrasiAPI.HapusWebhook)
	}

	// Upload
	protected.Get("/upload", h.App.UploadTest)
	protected.Post("/upload", h.Upload.AvatarUpload)

	// TUS routes
	authMiddleware := middlewares.AuthRequired(store)
	h.Upload.RegisterTUSRoutes(app, authMiddleware)

	// Role middleware is attached PER-ROUTE (not via empty-prefix groups).
	// Fiber mounts an empty-prefix Group's middleware at the parent path, so it
	// leaks onto every later /app/* route — which previously blocked each role
	// from routes owned by another role group. Route-level middleware is scoped
	// to exactly one route and does not leak.
	csRole := middlewares.RoleRequired(store, userService, "cs", "super_admin")
	akRole := middlewares.RoleRequired(store, userService, "admin_kelas", "super_admin")
	kuRole := middlewares.RoleRequired(store, userService, "keuangan", "super_admin")
	kuReadRole := middlewares.RoleRequired(store, userService, "keuangan", "super_admin", "admin")
	superAdminRole := middlewares.RoleRequired(store, userService, "super_admin")
	// Data Santri is viewable (read-only) by admin_kelas as well; the mutating
	// routes below stay CS-only so admin_kelas can look but not edit.
	santriViewRole := middlewares.RoleRequired(store, userService, "cs", "admin_kelas", "super_admin")

	// Santri analytics is read-only: management and Admin Kelas (santri off).
	protected.Get("/analitik-santri", akRole, h.SantriAnalytics.Index)

	// CS routes (cs + super_admin); list & detail also viewable by admin_kelas
	protected.Get("/santri", santriViewRole, h.Santri.Index)
	protected.Get("/santri/new", csRole, h.Santri.New)
	protected.Post("/santri", csRole, h.Santri.Store)
	protected.Get("/santri/:id", santriViewRole, h.Santri.Show)
	protected.Put("/santri/:id/cs", csRole, h.Santri.UpdateCS)
	protected.Put("/santri/:id/registration-identity", superAdminRole, h.Santri.CorrectRegistrationIdentity)
	protected.Delete("/santri/:id", superAdminRole, h.Santri.Delete)

	// Admin Kelas onboarding Kanban with CSRF-protected mutations.
	protected.Get("/onboarding", akRole, h.Onboarding.Index)
	protected.Get("/onboarding/monitoring", akRole, h.Onboarding.Monitoring)
	protected.Get("/onboarding/planning/readiness", akRole, h.Onboarding.PlanningReadiness)
	protected.Get("/onboarding/planning/recommendations", akRole, h.Onboarding.PlanningRecommendations)
	planReviewRole := middlewares.RoleRequired(store, userService, "admin_kelas", "koordinator_guru", "super_admin")
	protected.Get("/onboarding/planning/plans", planReviewRole, h.Onboarding.PlanWorkflowList)
	protected.Post("/onboarding/planning/plans", akRole, h.Onboarding.PlanWorkflowCreate)
	protected.Post("/onboarding/planning/plans/:id/actions", planReviewRole, h.Onboarding.PlanWorkflowAction)
	protected.Put("/onboarding/notifications/:id/read", santriViewRole, h.Onboarding.MarkMonitoringNoticeRead)
	// PR 3: class quota visibility for CS; updates restricted by role and service.
	protected.Get("/onboarding/classes", santriViewRole, h.Onboarding.ClassControls)
	protected.Get("/onboarding/classes/:id/actions", santriViewRole, h.Onboarding.ClassHistory)
	protected.Get("/onboarding/classes/:id/members", santriViewRole, h.Onboarding.ClassMembers)
	protected.Put("/onboarding/classes/:id/quota", superAdminRole, h.Onboarding.ClassQuota)
	protected.Post("/onboarding/classes/:id/actions", santriViewRole, h.Onboarding.ClassAction)
	protected.Get("/onboarding/cases", akRole, h.Onboarding.List)
	protected.Get("/onboarding/cases/:id/activity", akRole, h.Onboarding.Activity)
	protected.Put("/onboarding/cases/:id/stage", akRole, h.Onboarding.Move)
	protected.Put("/onboarding/cases/:id/pic", akRole, h.Onboarding.UpdatePIC)

	// Admin Kelas routes (admin_kelas + super_admin)
	protected.Get("/perlu-dilengkapi", akRole, h.Santri.PerluDilengkapi)
	protected.Put("/santri/:id/kelas-data", akRole, h.Santri.UpdateAdminKelas)
	protected.Put("/santri/:id/schedule-alternative", akRole, h.Santri.UpdateScheduleAlternative)
	protected.Post("/santri/:id/admin-notes", akRole, h.Santri.CreateAdminNote)
	protected.Put("/santri/:id/admin-notes/:noteID", akRole, h.Santri.UpdateAdminNote)
	protected.Post("/santri/:id/voice-note", akRole, middlewares.UploadRateLimit.Limit(), h.Santri.UploadVoiceNote)
	protected.Get("/santri/:id/voice-note/audio", akRole, h.Santri.ServeVoiceNote)
	protected.Post("/santri/:id/pindah", akRole, h.Santri.PindahKelas)
	protected.Put("/santri/:id/status", akRole, h.SantriStatus.Update)
	protected.Put("/santri/:id/tanggal-efektif", akRole, h.SantriStatus.KoreksiTanggalEfektif)
	protected.Get("/kelas", akRole, h.Kelas.Index)
	protected.Get("/kelas/tindak-lanjut-alpa", akRole, h.RiayahTindakLanjut.Index)
	protected.Get("/kelas/tindak-lanjut-alpa/jumlah", akRole, h.RiayahTindakLanjut.Jumlah)
	protected.Post("/kelas/tindak-lanjut-alpa/:sid/selesai", akRole, h.RiayahTindakLanjut.Selesaikan)
	if h.Todo != nil {
		// Registered before /kelas/:id so "todo" is not read as a kelas id.
		protected.Get("/kelas/todo", akRole, h.Todo.Index)
		protected.Get("/kelas/todo/jumlah", akRole, h.Todo.Jumlah)
		protected.Post("/kelas/todo/izin/:id", akRole, h.Todo.Izin)
		protected.Post("/kelas/todo/pesan/:sid/tangani", akRole, h.Todo.Tangani)
		protected.Post("/kelas/todo/kirim/tinjau", akRole, h.Todo.TinjauKirim)
		protected.Post("/kelas/todo/kirim/:id/ulang", akRole, h.Todo.KirimUlang)
		protected.Post("/kelas/todo/rapor/:sid/kirim", akRole, h.Todo.KirimRapor)
	}
	// Registered before /kelas/:id so "per-guru" is not read as a kelas id.
	protected.Get("/kelas/per-guru", akRole, h.KelasPerGuru.Index)
	protected.Get("/kelas/:id", akRole, h.Kelas.Show)
	protected.Put("/kelas/:id/guru", akRole, h.Kelas.AssignGuru)
	protected.Put("/kelas/:id/pertemuan-terakhir", akRole, h.Kelas.SetPertemuanTerakhir)
	protected.Put("/kelas/:id/koreksi-pertemuan", akRole, h.Kelas.KoreksiPertemuan)
	protected.Put("/kelas/:id/koreksi-pertemuan-level", akRole, h.Kelas.KoreksiLevel)
	protected.Put("/kelas/:id/santri/:santriId/status", akRole, h.Kelas.UbahStatusSantri)
	protected.Put("/kelas/:id/status", akRole, h.Kelas.SetAktif)
	protected.Put("/kelas/:id/kapasitas", akRole, h.Kelas.SetKapasitas)
	protected.Put("/kelas/:id/link-zoom", akRole, h.Kelas.SetLinkZoom)
	protected.Put("/kelas/:id/pengingat-pilot", akRole, h.Kelas.SetPengingatPilot)
	protected.Put("/kelas/:id/materi-individual", akRole, h.Kelas.SetMateriIndividual)
	protected.Put("/kelas/:id/level", akRole, h.Kelas.GantiLevel)
	protected.Put("/kelas/:id/jadwal", akRole, h.Kelas.GantiJadwal)
	protected.Put("/kelas/:id/jadwal-rutin", akRole, h.Kelas.SetJadwalRutin)
	protected.Post("/kelas/:id/ganti-level-santri", akRole, h.Kelas.GantiLevelSantri)
	protected.Post("/kelas/:id/santri", akRole, h.Kelas.TambahSantri)
	protected.Delete("/kelas/:id", akRole, h.Kelas.Delete)

	// Jadwal penawaran untuk calon santri (dibaca CS AI). CS boleh melihat.
	if h.JadwalPenawaran != nil {
		protected.Get("/jadwal-penawaran", santriViewRole, h.JadwalPenawaran.Index)
		protected.Post("/jadwal-penawaran", akRole, h.JadwalPenawaran.Store)
		protected.Put("/jadwal-penawaran/:id", akRole, h.JadwalPenawaran.Update)
		protected.Post("/jadwal-penawaran/:id/periode-baru", akRole, h.JadwalPenawaran.ResetPeriode)
		// CS manusia ikut mengoreksi: merekalah yang tahu santri closing di luar CS AI.
		protected.Post("/jadwal-penawaran/:id/koreksi", santriViewRole, h.JadwalPenawaran.Koreksi)
		protected.Delete("/jadwal-penawaran/:id", akRole, h.JadwalPenawaran.Delete)
		protected.Post("/jadwal-penawaran/usulan/:id/buka", akRole, h.JadwalPenawaran.BukaUsulan)
		protected.Post("/jadwal-penawaran/usulan/:id/tolak", akRole, h.JadwalPenawaran.TolakUsulan)
	}
	// Sapa Mahasantri: sapaan otomatis Admin Kelas lewat GOWA.
	if h.Pengingat != nil {
		protected.Get("/pengingat", akRole, h.Pengingat.Data)
		protected.Get("/pengingat/riwayat", akRole, h.Pengingat.Riwayat)
		protected.Put("/pengingat/pengaturan", akRole, h.Pengingat.SimpanPengaturan)
		protected.Post("/pengingat/template", akRole, h.Pengingat.BuatTemplate)
		protected.Put("/pengingat/template/:id", akRole, h.Pengingat.UbahTemplate)
	}
	if h.Rapor != nil {
		protected.Get("/rapor-otomatis", akRole, h.Rapor.Data)
		protected.Get("/rapor-otomatis/riwayat", akRole, h.Rapor.Riwayat)
		protected.Put("/rapor-otomatis/pengaturan", akRole, h.Rapor.SimpanPengaturan)
		protected.Post("/rapor-otomatis/template", akRole, h.Rapor.BuatTemplate)
		protected.Put("/rapor-otomatis/template/:id", akRole, h.Rapor.UbahTemplate)
	}
	if h.Sapa != nil {
		protected.Get("/sapa-mahasantri", akRole, h.Sapa.Index)
		protected.Get("/sapa-mahasantri/cari-santri", akRole, h.Sapa.CariSantri)
		protected.Put("/sapa-mahasantri/pengaturan", akRole, h.Sapa.SimpanPengaturan)
		protected.Put("/sapa-mahasantri/saklar", akRole, h.Sapa.Saklar)
		protected.Post("/sapa-mahasantri/template", akRole, h.Sapa.BuatTemplate)
		protected.Put("/sapa-mahasantri/template/:id", akRole, h.Sapa.UbahTemplate)
		protected.Post("/sapa-mahasantri/antrean", akRole, h.Sapa.TambahAntrean)
		protected.Post("/sapa-mahasantri/antrean/:id/batal", akRole, h.Sapa.Batalkan)
		protected.Post("/sapa-mahasantri/antrean/:id/tunda", akRole, h.Sapa.Tunda)
		protected.Put("/sapa-mahasantri/antrean/:id/pesan", akRole, h.Sapa.UbahPesan)
		protected.Post("/sapa-mahasantri/antrean/:id/kirim-ulang", akRole, h.Sapa.KirimUlang)
		protected.Post("/sapa-mahasantri/optout", akRole, h.Sapa.Optout)
		protected.Delete("/sapa-mahasantri/optout/:sid", akRole, h.Sapa.HapusOptout)
		protected.Get("/sapa-mahasantri/kotak-masuk", akRole, h.Sapa.KotakMasuk)
		protected.Get("/sapa-mahasantri/percakapan/:sid", akRole, h.Sapa.Percakapan)
		protected.Post("/sapa-mahasantri/percakapan/:sid/balas", akRole, h.Sapa.Balas)
		protected.Put("/sapa-mahasantri/percakapan/:sid/status", akRole, h.Sapa.StatusPercakapan)
		protected.Post("/sapa-mahasantri/percakapan/:sid/draf", akRole, h.Sapa.BuatUlangDraf)
		protected.Post("/sapa-mahasantri/percakapan/:sid/analisis", akRole, h.Sapa.MintaAnalisis)
		protected.Get("/sapa-mahasantri/temuan", akRole, h.Sapa.Temuan)
		protected.Get("/sapa-mahasantri/dashboard", akRole, h.Sapa.Dashboard)
		protected.Put("/sapa-mahasantri/analisis/:id/tindak-lanjut", akRole, h.Sapa.SelesaikanTindakLanjut)
	}

	// Produk, stok opname, dan CRM Mahasantri (admin_kelas + super_admin)
	protected.Get("/produk-crm", akRole, h.ProductCRM.Index)
	protected.Post("/produk-crm/produk", akRole, h.ProductCRM.CreateProduct)
	protected.Put("/produk-crm/produk/:id", akRole, h.ProductCRM.UpdateProduct)
	protected.Post("/produk-crm/produk/:id/batch", akRole, h.ProductCRM.CreateBatch)
	protected.Put("/produk-crm/batch/:id", akRole, h.ProductCRM.UpdateBatch)
	protected.Post("/produk-crm/produk/:id/varian", akRole, h.ProductCRM.CreateVarian)
	protected.Put("/produk-crm/varian/:id", akRole, h.ProductCRM.UpdateVarian)
	protected.Post("/produk-crm/stok", akRole, h.ProductCRM.AddStock)
	protected.Post("/produk-crm/opname", akRole, h.ProductCRM.Opname)
	protected.Post("/produk-crm/mahasantri/:santriID/produk", akRole, h.ProductCRM.AssignProduct)
	protected.Post("/produk-crm/mahasantri-produk/:id/batal", akRole, h.ProductCRM.CancelAssignment)
	protected.Get("/produk-crm/orders", akRole, h.ProductOrders.Index)
	protected.Post("/produk-crm/orders", akRole, h.ProductOrders.Create)
	protected.Post("/produk-crm/orders/:id/batal", akRole, h.ProductOrders.Cancel)

	// Keuangan routes (keuangan + super_admin)
	protected.Get("/keuangan", kuReadRole, h.KeuanganDashboard.Index)
	protected.Get("/keuangan/tagihan", kuReadRole, h.Tagihan.List)
	protected.Post("/keuangan/tagihan/batal-massal/preview", kuRole, h.TagihanMassal.Preview)
	protected.Post("/keuangan/tagihan/batal-massal", kuRole, h.TagihanMassal.Batal)
	protected.Post("/keuangan/tagihan/batal-massal/:id/pulihkan", kuRole, h.TagihanMassal.Pulihkan)
	protected.Get("/keuangan/tagihan/:id", kuReadRole, h.Tagihan.Detail)
	protected.Put("/keuangan/tagihan/:id/lunas", kuRole, h.Tagihan.MarkLunas)
	protected.Put("/keuangan/tagihan/:id/batal", kuRole, h.Tagihan.Batal)
	protected.Put("/keuangan/tagihan/:id/nominal", kuRole, h.Tagihan.UpdateNominal)
	protected.Delete("/keuangan/tagihan/:id/nominal", kuRole, h.Tagihan.ResetNominal)
	protected.Post("/keuangan/tagihan/:id/follow-up", kuReadRole, h.Tagihan.FollowUp)
	protected.Post("/keuangan/tagihan/template", kuRole, h.Tagihan.CreateTemplate)
	protected.Put("/keuangan/tagihan/template/:id", kuRole, h.Tagihan.UpdateTemplate)
	protected.Delete("/keuangan/tagihan/template/:id", kuRole, h.Tagihan.DeleteTemplate)
	protected.Post("/keuangan/tagihan/sync", kuRole, h.Tagihan.Sync)
	protected.Get("/keuangan/ujroh", kuReadRole, h.Ujroh.Index)
	protected.Get("/keuangan/ujroh/export", kuReadRole, h.Ujroh.Export)
	protected.Put("/keuangan/ujroh/tarif", kuRole, h.Ujroh.UpdateTarif)
	protected.Put("/keuangan/ujroh/tarif-guru/:guruId", kuRole, h.Ujroh.UpdateTarifGuru)
	protected.Post("/keuangan/ujroh/:bulan/kunci", kuRole, h.Ujroh.Kunci)
	protected.Post("/keuangan/ujroh/:bulan/buka", superAdminRole, h.Ujroh.Buka)
	protected.Put("/keuangan/ujroh/:bulan/guru/:guruId/bayar", kuRole, h.Ujroh.TandaiDibayar)
	protected.Delete("/keuangan/ujroh/:bulan/guru/:guruId/bayar", kuRole, h.Ujroh.BatalDibayar)
	// Checking with the guru changes no amount, so every role that opens the page may do it.
	protected.Put("/keuangan/ujroh/:bulan/guru/:guruId/konfirmasi", kuReadRole, h.Ujroh.SimpanKonfirmasi)
	protected.Post("/keuangan/ujroh/komponen", kuRole, h.UjrohKomponen.Create)
	protected.Put("/keuangan/ujroh/komponen/:id", kuRole, h.UjrohKomponen.Update)
	protected.Put("/keuangan/ujroh/komponen/:id/guru/:guruId", kuRole, h.UjrohKomponen.SetGuru)
	protected.Put("/keuangan/ujroh/komponen/:id/penerima", kuRole, h.UjrohKomponen.SetPenerima)
	protected.Put("/keuangan/ujroh/:bulan/guru/:guruId/komponen/:komponenId", kuRole, h.UjrohKomponen.SetBulan)
	protected.Delete("/keuangan/ujroh/:bulan/guru/:guruId/komponen/:komponenId", kuRole, h.UjrohKomponen.DeleteBulan)
	protected.Post("/keuangan/kasbon", kuRole, h.Kasbon.Create)
	protected.Put("/keuangan/kasbon/:id", kuRole, h.Kasbon.Update)
	protected.Post("/keuangan/kasbon/:id/batal", kuRole, h.Kasbon.Batal)
	protected.Put("/santri/:id/keuangan", kuRole, h.Santri.UpdateKeuangan)
	protected.Put("/keuangan/santri/:id/status", kuRole, h.SantriStatus.UpdateKeuangan)
	protected.Get("/laporan/keuangan", kuRole, h.Laporan.Keuangan)
	protected.Get("/laporan/keuangan/export", kuRole, h.Laporan.Export)

	setupLeadRoutes(protected, h, store, userService)
	setupIjazahProgramRoutes(protected, store, userService, h)
	setupBroadcastRoutes(protected, h, store, userService)

	// Master data API (all authenticated)
	api := protected.Group("/api")
	api.Get("/master/angkatan", h.Master.Angkatan)
	api.Get("/master/level", h.Master.Level)
	api.Get("/master/jadwal", h.Master.Jadwal)
	api.Get("/master/guru", h.Master.Guru)
	api.Get("/master/kode-kelas", h.Master.KodeKelas)

	// Master data management (admin_kelas + super_admin)
	protected.Get("/master", akRole, h.Master.Index)
	protected.Post("/master/angkatan", akRole, h.Master.CreateAngkatan)
	protected.Put("/master/angkatan/:id", akRole, h.Master.UpdateAngkatan)
	protected.Delete("/master/angkatan/:id", akRole, h.Master.DeleteAngkatan)
	protected.Post("/master/level", akRole, h.Master.CreateLevel)
	protected.Put("/master/level/:id", akRole, h.Master.UpdateLevel)
	protected.Delete("/master/level/:id", akRole, h.Master.DeleteLevel)
	protected.Post("/master/jadwal", akRole, h.Master.CreateJadwal)
	protected.Put("/master/jadwal/:id", akRole, h.Master.UpdateJadwal)
	protected.Delete("/master/jadwal/:id", akRole, h.Master.DeleteJadwal)
	protected.Post("/master/kode-kelas", akRole, h.Master.CreateKodeKelas)
	protected.Put("/master/kode-kelas/:id", akRole, h.Master.UpdateKodeKelas)
	protected.Delete("/master/kode-kelas/:id", akRole, h.Master.DeleteKodeKelas)

	// Guru & Koordinator Guru routes
	guruWorkflowRole := middlewares.RoleRequired(store, userService, "guru", "admin_kelas", "super_admin")
	riayahReadRole := middlewares.RoleRequired(store, userService, "guru", "admin_kelas", "super_admin", "koordinator_guru")
	riayahWriteRole := middlewares.RoleRequired(store, userService, "admin_kelas", "super_admin") // G-01: bukan guru
	guruPersonalReadRole := middlewares.RoleRequired(store, userService, "guru", "super_admin")
	guruWriteRole := middlewares.RoleRequired(store, userService, "guru")
	koordinatorRole := middlewares.RoleRequired(store, userService, "koordinator_guru", "super_admin")
	protected.Get("/guru", guruWorkflowRole, h.Guru.Dashboard)
	protected.Get("/guru/riwayat-mengajar", guruWorkflowRole, h.Guru.RiwayatMengajar)
	protected.Get("/guru/kelas", guruWorkflowRole, h.Guru.KelasSaya)
	protected.Get("/guru/profil", guruWorkflowRole, h.GuruProfil.Saya)
	protected.Put("/guru/profil", guruWorkflowRole, h.GuruProfil.SimpanSaya)
	protected.Post("/guru/profil/foto", guruWorkflowRole, h.GuruProfil.FotoSaya)
	protected.Post("/guru/profil/dokumen", guruWorkflowRole, h.GuruProfil.UnggahDokumenSaya)
	protected.Get("/guru/profil/dokumen/:did", guruWorkflowRole, h.GuruProfil.BukaDokumenSaya)
	protected.Delete("/guru/profil/dokumen/:did", guruWorkflowRole, h.GuruProfil.HapusDokumenSaya)
	protected.Get("/guru/kelas/:id", guruWorkflowRole, h.Guru.DetailKelas)
	protected.Get("/guru/kelas/:id/pertemuan/mulai", guruWorkflowRole, h.Pertemuan.FormMulai)
	protected.Post("/guru/kelas/:id/pertemuan/mulai", guruWorkflowRole, h.Pertemuan.Mulai)
	protected.Get("/guru/kelas/:id/pertemuan/:pid", guruWorkflowRole, h.Pertemuan.Detail)
	// Koordinator Guru may also close or cancel a meeting a guru forgot to close.
	pertemuanCloseRole := middlewares.RoleRequired(store, userService, "guru", "admin_kelas", "super_admin", "koordinator_guru")
	protected.Get("/guru/kelas/:id/pertemuan/:pid/selesai", pertemuanCloseRole, h.Pertemuan.FormSelesai)
	protected.Post("/guru/kelas/:id/pertemuan/:pid/selesai", pertemuanCloseRole, h.Pertemuan.Selesai)
	protected.Post("/guru/kelas/:id/pertemuan/:pid/batal", pertemuanCloseRole, h.Pertemuan.Batal)
	protected.Get("/guru/jadwal-pertemuan", guruWorkflowRole, h.JadwalPertemuan.Index)
	protected.Post("/guru/jadwal-pertemuan", guruWorkflowRole, h.JadwalPertemuan.Create)
	protected.Post("/guru/kelas/:id/jadwal-pertemuan/:jid/reschedule", guruWorkflowRole, h.JadwalPertemuan.Reschedule)
	protected.Post("/guru/kelas/:id/jadwal-pertemuan/:jid/badal", guruWorkflowRole, h.JadwalPertemuan.Badal)
	protected.Post("/guru/kelas/:id/jadwal-pertemuan/:jid/batal", guruWorkflowRole, h.JadwalPertemuan.Cancel)
	protected.Post("/guru/kelas/:id/jadwal-pertemuan/:jid/mulai", guruWorkflowRole, h.JadwalPertemuan.Start)
	protected.Post("/guru/kelas/:id/jadwal-pertemuan/:jid/susulan", guruWorkflowRole, h.JadwalPertemuan.Susulan)
	protected.Get("/guru/kelas/:id/rekap", guruWorkflowRole, h.Pertemuan.RekapAbsensi)
	protected.Get("/guru/kelas/:id/rekap/export", guruWorkflowRole, h.Pertemuan.ExportRekapAbsensi)
	protected.Get("/guru/kelas/:id/riwayat-pertemuan", guruWorkflowRole, h.Pertemuan.Riwayat)
	protected.Put("/guru/kelas/:id/absensi/:aid", guruWorkflowRole, h.Pertemuan.EditAbsensi)
	protected.Get("/guru/kelas/:id/santri/:sid/riayah", guruWorkflowRole, h.Riayah.List)
	protected.Post("/guru/kelas/:id/santri/:sid/riayah", riayahWriteRole, h.Riayah.Create)
	protected.Put("/guru/kelas/:id/santri/:sid/riayah/:rid", riayahWriteRole, h.Riayah.Update)
	protected.Delete("/guru/kelas/:id/santri/:sid/riayah/:rid", riayahWriteRole, h.Riayah.Delete)
	protected.Get("/guru/kelas/:id/santri/:sid/wa", guruWorkflowRole, h.Riayah.WALink)
	protected.Get("/guru/kelas/:id/wa", guruWorkflowRole, h.Riayah.BroadcastWA)
	protected.Post("/guru/tilawah", guruWriteRole, h.Guru.TilawahCheckin)
	protected.Delete("/guru/tilawah", guruWriteRole, h.Guru.TilawahUncheck)
	protected.Get("/guru/tsi", guruPersonalReadRole, h.TSI.Saya)
	protected.Get("/guru/kunjungan", guruPersonalReadRole, h.Kunjungan.GuruIndex)
	protected.Get("/guru/kunjungan/:id", guruPersonalReadRole, h.Kunjungan.GuruShow)
	protected.Post("/guru/kunjungan/:id/tanggapan", guruWriteRole, h.Kunjungan.GuruTanggapan)

	// Riayah santri (fase 5): ditangani Admin Kelas; koordinator guru dan
	// guru (santri kelasnya) hanya membaca. Alamat lama /guru/... diarahkan.
	protected.Get("/riayah", riayahReadRole, h.RiayahSantri.Index)
	protected.Get("/riayah/santri/:sid", riayahReadRole, h.RiayahSantri.Profil)
	protected.Get("/riayah/santri/:sid/rapor", riayahReadRole, h.RiayahSantri.Rapor)
	protected.Post("/riayah/santri/:sid/catatan", riayahWriteRole, h.RiayahSantri.CatatanCreate)
	protected.Delete("/riayah/santri/:sid/catatan/:rid", riayahWriteRole, h.RiayahSantri.CatatanDelete)
	protected.Post("/riayah/santri/:sid/kontak", riayahWriteRole, h.RiayahSantri.KontakCreate)
	protected.Delete("/riayah/santri/:sid/kontak/:kid", riayahWriteRole, h.RiayahSantri.KontakDelete)
	protected.Put("/riayah/santri/:sid/rapor-opt-out", riayahWriteRole, h.RiayahSantri.RaporOptOut)
	protected.Put("/riayah/santri/:sid/pengingat-opt-out", riayahWriteRole, h.RiayahSantri.PengingatOptOut)
	protected.Get("/guru/riayah", h.RiayahSantri.LamaIndex)
	protected.Get("/guru/santri/:sid", h.RiayahSantri.LamaProfil)
	protected.Get("/guru/santri/:sid/rapor", h.RiayahSantri.LamaRapor)

	// Koordinator Guru — dashboard & direktori guru
	protected.Get("/koordinator-guru", koordinatorRole, h.KoordinatorGuru.Dashboard)
	protected.Get("/koordinator-guru/guru", koordinatorRole, h.KoordinatorGuruDirectory.List)
	protected.Post("/koordinator-guru/guru", koordinatorRole, h.KoordinatorGuruDirectory.Create)
	// Profil lengkap guru: impor jawaban form (sebelum :id), foto, dokumen privat.
	protected.Get("/koordinator-guru/guru/impor-profil", koordinatorRole, h.GuruProfil.Impor)
	protected.Post("/koordinator-guru/guru/impor-profil/pratinjau", koordinatorRole, h.GuruProfil.ImporPratinjau)
	protected.Post("/koordinator-guru/guru/impor-profil/terapkan", koordinatorRole, h.GuruProfil.ImporTerapkan)
	protected.Put("/koordinator-guru/guru/:id/profil", koordinatorRole, h.GuruProfil.Simpan)
	protected.Post("/koordinator-guru/guru/:id/foto", koordinatorRole, h.GuruProfil.Foto)
	protected.Post("/koordinator-guru/guru/:id/dokumen", koordinatorRole, h.GuruProfil.UnggahDokumen)
	protected.Get("/koordinator-guru/guru/:id/dokumen/:did", koordinatorRole, h.GuruProfil.BukaDokumen)
	protected.Delete("/koordinator-guru/guru/:id/dokumen/:did", koordinatorRole, h.GuruProfil.HapusDokumen)
	// Rekaman suara bacaan guru (VN): privat, hanya Koordinator Guru & Super Admin.
	protected.Post("/koordinator-guru/guru/:id/rekaman", koordinatorRole, h.GuruProfil.UnggahRekaman)
	protected.Get("/koordinator-guru/guru/:id/rekaman/:rid", koordinatorRole, h.GuruProfil.BukaRekaman)
	protected.Delete("/koordinator-guru/guru/:id/rekaman/:rid", koordinatorRole, h.GuruProfil.HapusRekaman)
	protected.Get("/koordinator-guru/guru/:id", koordinatorRole, h.KoordinatorGuruDirectory.Detail)
	protected.Put("/koordinator-guru/guru/:id", koordinatorRole, h.KoordinatorGuruDirectory.Update)
	protected.Delete("/koordinator-guru/guru/:id", koordinatorRole, h.KoordinatorGuruDirectory.Delete)
	protected.Get("/koordinator-guru/guru/:id/hapus", koordinatorRole, h.KoordinatorGuruDirectory.HapusInfo)
	protected.Post("/koordinator-guru/guru/:id/nonaktif", koordinatorRole, h.KoordinatorGuruDirectory.Nonaktifkan)
	protected.Post("/koordinator-guru/guru/:id/availability", koordinatorRole, h.KoordinatorGuruDirectory.AvailabilityCreate)
	protected.Put("/koordinator-guru/guru/:id/availability/:slotId", koordinatorRole, h.KoordinatorGuruDirectory.AvailabilityUpdate)
	protected.Delete("/koordinator-guru/guru/:id/availability/:slotId", koordinatorRole, h.KoordinatorGuruDirectory.AvailabilityDelete)
	protected.Put("/koordinator-guru/guru/:id/kompetensi", koordinatorRole, h.KoordinatorFeatures.KompetensiSave)
	protected.Put("/koordinator-guru/guru/:id/teaching-levels", koordinatorRole, h.KoordinatorGuruDirectory.TeachingLevelsReplace)
	protected.Post("/koordinator-guru/guru/:id/riayah", koordinatorRole, h.KoordinatorFeatures.RiayahGuruCreate)
	protected.Put("/koordinator-guru/guru/:id/link", superAdminRole, h.KoordinatorGuruDirectory.LinkUser)
	protected.Delete("/koordinator-guru/guru/:id/link", superAdminRole, h.KoordinatorGuruDirectory.Unlink)

	// Koordinator Guru — monitoring operasional kelas
	protected.Get("/koordinator-guru/monitoring-kelas", koordinatorRole, h.KoordinatorMonitoring.Index)
	protected.Post("/koordinator-guru/monitoring-kelas/:kelasID/schedules/:scheduleID/reminder", koordinatorRole, h.KoordinatorMonitoring.SendReminder)
	protected.Post("/koordinator-guru/monitoring-kelas/:kelasID/schedules/:scheduleID/notes", koordinatorRole, h.KoordinatorMonitoring.AddNote)
	protected.Post("/koordinator-guru/monitoring-kelas/:kelasID/schedules/:scheduleID/reschedule", koordinatorRole, h.KoordinatorMonitoring.Reschedule)
	protected.Post("/koordinator-guru/monitoring-kelas/:kelasID/schedules/:scheduleID/substitute", koordinatorRole, h.KoordinatorMonitoring.AssignSubstitute)
	protected.Post("/koordinator-guru/monitoring-kelas/:kelasID/schedules/:scheduleID/cancel", koordinatorRole, h.KoordinatorMonitoring.Cancel)

	// Koordinator Guru — pembinaan
	protected.Get("/koordinator-guru/pembinaan", koordinatorRole, h.KoordinatorFeatures.PembinaanList)
	protected.Post("/koordinator-guru/pembinaan", koordinatorRole, h.KoordinatorFeatures.PembinaanCreate)
	protected.Put("/koordinator-guru/pembinaan/:id", koordinatorRole, h.KoordinatorFeatures.PembinaanUpdate)
	protected.Delete("/koordinator-guru/pembinaan/:id", koordinatorRole, h.KoordinatorFeatures.PembinaanDelete)
	protected.Get("/koordinator-guru/pembinaan/:id/absen", koordinatorRole, h.KoordinatorFeatures.PembinaanAbsenPage)
	protected.Post("/koordinator-guru/pembinaan/:id/absen", koordinatorRole, h.KoordinatorFeatures.PembinaanAbsenSave)
	protected.Get("/koordinator-guru/pembinaan/:id/absen/export", koordinatorRole, h.KoordinatorAttendanceExport.PembinaanExcel)

	// Koordinator Guru — rapat
	protected.Get("/koordinator-guru/rapat", koordinatorRole, h.KoordinatorFeatures.RapatList)
	protected.Post("/koordinator-guru/rapat", koordinatorRole, h.KoordinatorFeatures.RapatCreate)
	protected.Put("/koordinator-guru/rapat/:id", koordinatorRole, h.KoordinatorFeatures.RapatUpdate)
	protected.Delete("/koordinator-guru/rapat/:id", koordinatorRole, h.KoordinatorFeatures.RapatDelete)
	protected.Get("/koordinator-guru/rapat/:id/absen", koordinatorRole, h.KoordinatorFeatures.RapatAbsenPage)
	protected.Post("/koordinator-guru/rapat/:id/absen", koordinatorRole, h.KoordinatorFeatures.RapatAbsenSave)
	protected.Get("/koordinator-guru/rapat/:id/absen/export", koordinatorRole, h.KoordinatorAttendanceExport.RapatExcel)
	protected.Get("/koordinator-guru/riwayat-absensi", koordinatorRole, h.KoordinatorFeatures.RiwayatAbsensi)
	protected.Get("/koordinator-guru/riwayat-absensi/export", koordinatorRole, h.KoordinatorAttendanceExport.RiwayatExcel)

	// Koordinator Guru — kunjungan kelas
	protected.Get("/koordinator-guru/kunjungan", koordinatorRole, h.Kunjungan.Index)
	protected.Post("/koordinator-guru/kunjungan", koordinatorRole, h.Kunjungan.Create)
	protected.Get("/koordinator-guru/kunjungan/:id", koordinatorRole, h.Kunjungan.Show)
	protected.Put("/koordinator-guru/kunjungan/:id", koordinatorRole, h.Kunjungan.Update)
	protected.Delete("/koordinator-guru/kunjungan/:id", koordinatorRole, h.Kunjungan.Delete)
	protected.Post("/koordinator-guru/kunjungan/:id/kirim", koordinatorRole, h.Kunjungan.Kirim)
	protected.Post("/koordinator-guru/kunjungan/:id/buka-kunci", koordinatorRole, h.Kunjungan.BukaKunci)
	protected.Post("/koordinator-guru/kunjungan/:id/tindak-lanjut", koordinatorRole, h.Kunjungan.TambahTindakLanjut)
	protected.Put("/koordinator-guru/kunjungan/:id/tindak-lanjut/:tid", koordinatorRole, h.Kunjungan.StatusTindakLanjut)
	protected.Delete("/koordinator-guru/kunjungan/:id/tindak-lanjut/:tid", koordinatorRole, h.Kunjungan.HapusTindakLanjut)

	// Koordinator Guru — Kalam Bersanad
	protected.Get("/koordinator-guru/kalam", koordinatorRole, h.KoordinatorFeatures.KalamList)
	protected.Post("/koordinator-guru/kalam", koordinatorRole, h.KoordinatorFeatures.KalamCreate)
	protected.Put("/koordinator-guru/kalam/:id", koordinatorRole, h.KoordinatorFeatures.KalamUpdate)
	protected.Delete("/koordinator-guru/kalam/:id", koordinatorRole, h.KoordinatorFeatures.KalamDelete)
	protected.Get("/koordinator-guru/kalam/:id/share", koordinatorRole, h.KoordinatorFeatures.KalamSharePage)
	protected.Post("/koordinator-guru/kalam/:id/share", koordinatorRole, h.KoordinatorFeatures.KalamShareToggle)

	// Koordinator Guru — template WA
	protected.Get("/koordinator-guru/wa-template", koordinatorRole, h.KoordinatorFeatures.WaTemplateList)
	protected.Post("/koordinator-guru/wa-template", koordinatorRole, h.KoordinatorFeatures.WaTemplateCreate)
	protected.Put("/koordinator-guru/wa-template/:id", koordinatorRole, h.KoordinatorFeatures.WaTemplateUpdate)
	protected.Delete("/koordinator-guru/wa-template/:id", koordinatorRole, h.KoordinatorFeatures.WaTemplateDelete)

	// Koordinator Guru — todo
	protected.Get("/koordinator-guru/todo", koordinatorRole, h.KoordinatorFeatures.TodoList)
	protected.Post("/koordinator-guru/todo", koordinatorRole, h.KoordinatorFeatures.TodoCreate)
	protected.Put("/koordinator-guru/todo/:id", koordinatorRole, h.KoordinatorFeatures.TodoUpdate)
	protected.Put("/koordinator-guru/todo/:id/status", koordinatorRole, h.KoordinatorFeatures.TodoStatus)
	protected.Delete("/koordinator-guru/todo/:id", koordinatorRole, h.KoordinatorFeatures.TodoDelete)

	// Koordinator Guru — TSI (penilaian & rekap)
	protected.Get("/koordinator-guru/tsi", koordinatorRole, h.TSI.Rekap)
	protected.Get("/koordinator-guru/tsi/:id", koordinatorRole, h.TSI.Penilaian)
	protected.Post("/koordinator-guru/tsi/:id", koordinatorRole, h.TSI.SaveNilai)
	protected.Post("/koordinator-guru/tsi/:id/finalize", koordinatorRole, h.TSI.Finalize)
	protected.Post("/koordinator-guru/tsi/:id/reopen", koordinatorRole, h.TSI.Reopen)
}

// LeadRoles may open the CRM lead pages (PRD CRM 8.6). admin_kelas is
// deliberately absent: it only receives the "santri baru" notification.
var LeadRoles = []string{"cs", "keuangan", "super_admin"}

// LeadSourceEditorRoles may manage the lead source catalog and its trigger
// texts; keuangan only reads it.
var LeadSourceEditorRoles = []string{"cs", "super_admin"}

// MetaAdsRoles may see ad spend on Performa Iklan and map campaigns to lead
// sources; only super_admin may trigger a sync.
var MetaAdsRoles = []string{"cs", "super_admin"}

// setupLeadRoutes registers the CRM Leads pages under /app. Static paths
// (laporan) come before /leads/:id.
func setupLeadRoutes(protected fiber.Router, h Handlers, store *session.Store, userService *services.UserService) {
	if h.Leads == nil {
		return
	}
	leadRole := middlewares.RoleRequired(store, userService, LeadRoles...)
	superAdminRole := middlewares.RoleRequired(store, userService, "super_admin")
	protected.Get("/leads", leadRole, h.Leads.Index)
	protected.Get("/leads/dashboard", leadRole, h.LeadLaporan.Dashboard)
	protected.Get("/leads/prioritas", leadRole, h.LeadLaporan.Priorities)
	if h.LeadPriority != nil {
		priorityRole := middlewares.RoleRequired(store, userService, services.PriorityEditorRoles...)
		protected.Post("/leads/:id/prioritas/keluarkan", priorityRole, h.LeadPriority.Dismiss)
		protected.Post("/leads/:id/prioritas/kembalikan", priorityRole, h.LeadPriority.Restore)
		protected.Post("/leads/:id/handoff/selesai", priorityRole, h.LeadPriority.ResolveHandoff)
	}
	protected.Get("/leads/laporan", leadRole, h.LeadLaporan.Index)
	protected.Get("/leads/laporan/export", leadRole, h.LeadLaporan.Export)
	if h.LeadSources != nil {
		sourceRole := middlewares.RoleRequired(store, userService, LeadSourceEditorRoles...)
		protected.Get("/leads/sumber", leadRole, h.LeadSources.Index)
		protected.Post("/leads/sumber", sourceRole, h.LeadSources.Create)
		protected.Post("/leads/sumber/cocokkan", sourceRole, h.LeadSources.Rematch)
		protected.Delete("/leads/sumber/pola/:pid", sourceRole, h.LeadSources.DeletePattern)
		protected.Put("/leads/sumber/:sid", sourceRole, h.LeadSources.Update)
		protected.Delete("/leads/sumber/:sid", sourceRole, h.LeadSources.Delete)
		protected.Post("/leads/sumber/:sid/pola", sourceRole, h.LeadSources.AddPattern)
		protected.Put("/leads/:id/sumber", leadRole, h.LeadSources.SetForLead)
	}
	if h.LeadPrograms != nil {
		programRole := middlewares.RoleRequired(store, userService, LeadSourceEditorRoles...)
		protected.Get("/leads/program", leadRole, h.LeadPrograms.Index)
		protected.Post("/leads/program", programRole, h.LeadPrograms.Create)
		protected.Put("/leads/program/sesi/:sid", programRole, h.LeadPrograms.UpdateSesi)
		protected.Delete("/leads/program/sesi/:sid", programRole, h.LeadPrograms.DeleteSesi)
		protected.Put("/leads/program/sesi/:sid/hadir/:oid", programRole, h.LeadPrograms.SetHadir)
		if h.ProgramKelas != nil {
			protected.Put("/leads/program/kelas/:kid", programRole, h.ProgramKelas.Update)
			protected.Delete("/leads/program/kelas/:kid", programRole, h.ProgramKelas.Delete)
			protected.Put("/leads/program/:pid/peserta/:oid/kelas", programRole, h.ProgramKelas.SetPeserta)
		}
		if h.ProgramIjazah != nil {
			protected.Post("/leads/program/:pid/ijazah/lulus", programRole, h.ProgramIjazah.TandaiLulus)
			protected.Get("/leads/program/:pid/ijazah/ekspor", programRole, h.ProgramIjazah.Ekspor)
			if h.IjazahCetak != nil {
				ijazahCetakRoutes(protected, "/leads/program/:pid/ijazah", programRole, h.IjazahCetak)
			}
			protected.Post("/leads/program/:pid/ijazah/broadcast", programRole, h.ProgramIjazah.SiapkanBroadcast)
			protected.Get("/leads/program/:pid/ijazah/:oid/foto", leadRole, h.ProgramIjazah.Foto)
			protected.Put("/leads/program/:pid/ijazah/:oid/setujui", programRole, h.ProgramIjazah.Setujui)
			protected.Put("/leads/program/:pid/ijazah/:oid/perbaikan", programRole, h.ProgramIjazah.Perbaikan)
			protected.Delete("/leads/program/:pid/ijazah/:oid", programRole, h.ProgramIjazah.BatalLulus)
		}
		protected.Get("/leads/program/:pid", leadRole, h.LeadPrograms.Show)
		protected.Put("/leads/program/:pid", programRole, h.LeadPrograms.Update)
		protected.Put("/leads/program/:pid/sumber", programRole, h.LeadPrograms.SetSources)
		protected.Post("/leads/program/:pid/sesi", programRole, h.LeadPrograms.CreateSesi)
		protected.Put("/leads/:id/program", leadRole, h.LeadPrograms.SetLeadProgram)
		protected.Post("/leads/:id/peserta", leadRole, h.LeadPrograms.DaftarkanPeserta)
		protected.Post("/leads/:id/tawarkan-reguler", leadRole, h.LeadPrograms.TawarkanReguler)
	}
	if h.Affiliate != nil {
		affAdmin := middlewares.RoleRequired(store, userService, "super_admin")
		affView := middlewares.RoleRequired(store, userService, "super_admin", "keuangan")
		protected.Get("/leads/affiliate", affView, h.Affiliate.Admin)
		protected.Post("/leads/affiliate/hitung-ulang", affView, h.Affiliate.Reconcile)
		protected.Post("/leads/affiliate/komisi/transfer", affView, h.Affiliate.Transfer)
		protected.Post("/leads/affiliate/komisi/:cid/batal", affAdmin, h.Affiliate.CancelCommission)
		protected.Post("/leads/affiliate/aturan", affAdmin, h.Affiliate.SaveRule)
		protected.Delete("/leads/affiliate/aturan/:rid", affAdmin, h.Affiliate.DeleteRule)
		protected.Put("/leads/affiliate/pengaturan", affAdmin, h.Affiliate.SaveSettings)
		protected.Post("/leads/affiliate/:aid/setujui", affAdmin, h.Affiliate.Approve)
		protected.Post("/leads/affiliate/:aid/undangan", affAdmin, h.Affiliate.Invite)
		protected.Put("/leads/affiliate/:aid/status", affAdmin, h.Affiliate.SetStatus)
		protected.Put("/leads/affiliate/:aid/kode", affAdmin, h.Affiliate.UpdateKode)
		protected.Put("/leads/:id/affiliate", middlewares.RoleRequired(store, userService, LeadSourceEditorRoles...), h.Affiliate.SetLeadAffiliate)
	}
	if h.RegistrationLinks != nil {
		linkRole := middlewares.RoleRequired(store, userService, LeadSourceEditorRoles...)
		protected.Get("/leads/link-pendaftaran", leadRole, h.RegistrationLinks.Index)
		protected.Get("/leads/link-pendaftaran/:lid/pendaftar", leadRole, h.RegistrationLinks.Pendaftar)
		protected.Post("/leads/link-pendaftaran/:lid/kirim-ulang", linkRole, h.RegistrationLinks.KirimUlang)
		protected.Post("/leads/link-pendaftaran", linkRole, h.RegistrationLinks.Create)
		protected.Put("/leads/link-pendaftaran/pengaturan", linkRole, h.RegistrationLinks.SaveSettings)
		protected.Put("/leads/link-pendaftaran/:lid", linkRole, h.RegistrationLinks.Update)
		protected.Get("/leads/:id/payments/:pid/bukti", leadRole, h.RegistrationLinks.Bukti)
		protected.Post("/leads/:id/payments/:pid/tolak", leadRole, h.RegistrationLinks.Tolak)
	}
	if h.MetaAds != nil {
		adsRole := middlewares.RoleRequired(store, userService, MetaAdsRoles...)
		protected.Get("/leads/iklan", adsRole, h.MetaAds.Index)
		protected.Post("/leads/iklan/sinkron", superAdminRole, h.MetaAds.Sync)
		protected.Put("/leads/iklan/kampanye/:cid", adsRole, h.MetaAds.MapCampaign)
	}
	if h.MetaCAPI != nil {
		protected.Get("/leads/meta-capi", superAdminRole, h.MetaCAPI.Index)
		protected.Post("/leads/meta-capi/retry", superAdminRole, h.MetaCAPI.RetryFailed)
		protected.Post("/leads/meta-capi/resend-test", superAdminRole, h.MetaCAPI.ResendTest)
	}
	if h.LeadFollowups != nil {
		approver := middlewares.RoleRequired(store, userService, services.FollowupApproverRoles...)
		protected.Get("/leads/followups", approver, h.LeadFollowups.Index)
		protected.Get("/leads/followups/:fid/timeline", approver, h.LeadFollowups.Timeline)
		protected.Post("/leads/followups/bulk-approve", approver, h.LeadFollowups.BulkApprove)
		protected.Put("/leads/followups/:fid/approve", approver, h.LeadFollowups.Approve)
		protected.Put("/leads/followups/:fid/schedule", approver, h.LeadFollowups.Reschedule)
		protected.Post("/leads/followups/:fid/cancel", approver, h.LeadFollowups.Cancel)
		protected.Post("/leads/outbox/:oid/retry", approver, h.LeadFollowups.Retry)
		protected.Post("/leads/:id/followups", leadRole, h.LeadFollowups.Create)
	}
	protected.Get("/leads/:id", leadRole, h.Leads.Show)
	protected.Get("/leads/:id/messages", leadRole, h.Leads.Messages)
	protected.Put("/leads/:id", leadRole, h.Leads.UpdateData)
	protected.Put("/leads/:id/stage", leadRole, h.Leads.Stage)
	protected.Put("/leads/:id/status", leadRole, h.Leads.Status)
	protected.Put("/leads/:id/assign", leadRole, h.Leads.Assign)
	protected.Post("/leads/:id/label-catalog", leadRole, h.Leads.SaveCatalogLabel)
	protected.Put("/leads/:id/label-catalog/:labelID", leadRole, h.Leads.SaveCatalogLabel)
	protected.Delete("/leads/:id/label-catalog/:labelID", leadRole, h.Leads.DeleteCatalogLabel)
	protected.Post("/leads/:id/labels", leadRole, h.Leads.AddLabel)
	protected.Delete("/leads/:id/labels/:labelID", leadRole, h.Leads.RemoveLabel)
	protected.Post("/leads/:id/verify", leadRole, h.LeadClosing.Verify)
	protected.Post("/leads/:id/convert", leadRole, h.LeadClosing.Convert)
	protected.Delete("/leads/:id", superAdminRole, h.Leads.Delete)
	protected.Get("/integrasi-whatsapp", superAdminRole, h.IntegrasiWhatsApp.Index)
	protected.Put("/integrasi-whatsapp/settings", superAdminRole, h.IntegrasiWhatsApp.UpdateSettings)
}

func setupAdminRoutes(app *fiber.App, h Handlers, store *session.Store, userService *services.UserService, csrfMiddleware *middlewares.CSRFMiddleware) {
	sa := app.Group("/admin", middlewares.RoleRequired(store, userService, "super_admin"))
	sa.Use(csrfMiddleware.Protect())
	sa.Get("/", h.Admin.Dashboard)
	sa.Get("/users", h.Admin.Users)
	sa.Put("/users/:id/role", h.Admin.UpdateUserRole)
	sa.Delete("/users/:id", h.Admin.DeleteUser)
	sa.Get("/import", h.Import.Show)
	sa.Post("/import", h.Import.Upload)
	sa.Get("/import/template", h.Import.Template)
}

func SetupCSRFMiddleware(secret string, secure bool) *middlewares.CSRFMiddleware {
	config := middlewares.DefaultCSRFConfig(secret)
	config.Secure = secure
	config.SameSite = "Lax"
	return middlewares.NewCSRFMiddleware(config)
}

func SetupMailerService(querier *queries.Querier, smtpHost string, smtpPort int, smtpUser, smtpPass, fromEmail, fromName, appURL string) *services.MailerService {
	return services.NewMailerService(querier, smtpHost, smtpPort, smtpUser, smtpPass, fromEmail, fromName, appURL)
}

func SetupPasswordResetHandler(
	mailerService *services.MailerService,
	userService *services.UserService,
	store *session.Store,
	inertiaService *services.InertiaService,
) *handlers.PasswordResetHandler {
	return handlers.NewPasswordResetHandler(
		mailerService,
		userService,
		store,
		inertiaService,
	)
}

func GetAppURL(appPort string, appEnv string) string {
	if appEnv == "production" {
		return "https://yourdomain.com"
	}
	return fmt.Sprintf("http://localhost:%s", appPort)
}

// BroadcastRoles may create and send WhatsApp broadcasts. CS sends without
// approval; settings and removing a number from the opt-out list are for
// super_admin.
var BroadcastRoles = []string{"cs", "super_admin"}

func setupBroadcastRoutes(protected fiber.Router, h Handlers, store *session.Store, userService *services.UserService) {
	if h.Broadcast == nil {
		return
	}
	role := middlewares.RoleRequired(store, userService, BroadcastRoles...)
	admin := middlewares.RoleRequired(store, userService, "super_admin")
	b := h.Broadcast
	protected.Get("/broadcast", role, b.Index)
	protected.Get("/broadcast/baru", role, b.Baru)
	protected.Post("/broadcast", role, b.Buat)
	protected.Post("/broadcast/pratinjau", role, b.Pratinjau)
	protected.Get("/broadcast/pengaturan", role, b.HalamanPengaturan)
	protected.Post("/broadcast/pengaturan", admin, b.SimpanPengaturan)
	protected.Post("/broadcast/optout", role, b.TambahOptout)
	protected.Post("/broadcast/optout/hapus", admin, b.HapusOptout)
	// Imported contact lists; before /broadcast/:id so "kontak" is not read as an id.
	k := h.BroadcastKontak
	protected.Get("/broadcast/kontak", role, k.Index)
	protected.Get("/broadcast/kontak/template", role, k.Template)
	protected.Post("/broadcast/kontak/pratinjau", role, k.Pratinjau)
	protected.Post("/broadcast/kontak/impor", role, k.Impor)
	protected.Get("/broadcast/kontak/:id", role, k.Show)
	protected.Post("/broadcast/kontak/:id/hapus", role, k.HapusDaftar)
	protected.Post("/broadcast/kontak/:id/hapus-kontak", role, k.HapusKontak)
	protected.Get("/broadcast/:id", role, b.Show)
	protected.Post("/broadcast/:id", role, b.Ubah)
	protected.Post("/broadcast/:id/hapus", role, b.Hapus)
	protected.Get("/broadcast/:id/media", role, b.Media)
	protected.Post("/broadcast/:id/media", role, b.UnggahMedia)
	protected.Post("/broadcast/:id/media/hapus", role, b.HapusMedia)
	protected.Post("/broadcast/:id/tes", role, b.KirimTes)
	protected.Post("/broadcast/:id/jadwalkan", role, b.Jadwalkan)
	protected.Post("/broadcast/:id/setujui", role, b.Setujui)
	protected.Post("/broadcast/:id/tolak", role, b.Tolak)
	protected.Post("/broadcast/:id/jeda", role, b.Jeda)
	protected.Post("/broadcast/:id/lanjutkan", role, b.Lanjutkan)
	protected.Post("/broadcast/:id/batalkan", role, b.Batalkan)
	protected.Post("/broadcast/:id/kirim-ulang", role, b.KirimUlang)
	protected.Post("/broadcast/:id/penerima/hapus", role, b.HapusPenerima)
}
