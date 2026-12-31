package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/maulanashalihin/laju-go/app/cache"
	"github.com/maulanashalihin/laju-go/app/config"
	"github.com/maulanashalihin/laju-go/app/handlers"
	"github.com/maulanashalihin/laju-go/app/queries"
	"github.com/maulanashalihin/laju-go/app/services"
	"github.com/maulanashalihin/laju-go/app/session"
	"github.com/maulanashalihin/laju-go/routes"
	"github.com/pressly/goose/v3"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no CGO → easy cross-compile)
)

var (
	Version = "v1.0.0"
	Commit  = "none"
)

func main() {
	showVersion := flag.Bool("version", false, "show version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("laju-go %s (commit: %s)\n", Version, Commit)
		os.Exit(0)
	}

	// Load configuration
	cfg := config.Load()

	logLevel := slog.LevelInfo
	if cfg.AppEnv == "development" {
		logLevel = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{Level: logLevel}
	var handler slog.Handler
	if cfg.AppEnv == "development" {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(handler))
	slog.Info("starting", "version", Version, "commit", Commit, "env", cfg.AppEnv)

	// Initialize database
	db, err := initDatabase(cfg.DBPath)
	if err != nil {
		slog.Error("failed to initialize database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	// Run migrations
	if err := runMigrations(db, "./migrations"); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	// Initialize querier
	querier := queries.NewQuerier(db)

	// Initialize in-memory session cache
	sessionCache := cache.NewSessionCache()

	// Initialize session store with database + in-memory cache
	sessionStore := session.New(querier, sessionCache, cfg.SessionTTL)
	sessionStore.SetSecure(cfg.AppEnv == "production")

	// Start background cleanup for expired sessions and password reset tokens
	startBackgroundCleanup(querier)

	// Initialize services
	authService := services.NewAuthService(querier, services.AuthServiceConfig{
		SessionSecret:      cfg.SessionSecret,
		GoogleClientID:     cfg.GoogleClientID,
		GoogleClientSecret: cfg.GoogleClientSecret,
		GoogleRedirectURL:  cfg.GoogleRedirectURL,
	})
	userService := services.NewUserService(querier)

	// Initialize Asset service (for production builds with hashed filenames)
	assetService := services.NewAssetService("./dist/.vite/manifest.json", ".vite-port", cfg.IsDevelopment())

	// Initialize Inertia service (auto-detects Vite from .vite-port)
	inertiaService := services.NewInertiaService(assetService, sessionStore)

	// Billing must be available to the class engine so a frequency change can
	// reconcile the santri-owned counter in the same transaction.
	tagihanService := services.NewTagihanService(querier)
	ujrohService := services.NewUjrohService(querier)

	// Initialize master data via KelasEngineService
	kelasEngine := services.NewKelasEngineService(querier).WithBilling(tagihanService)

	// Initialize new services
	santriService := services.NewSantriService(querier, kelasEngine)
	onboardingService := services.NewOnboardingService(querier)
	startOnboardingMonitoring(onboardingService)
	santriAnalyticsService := services.NewSantriAnalyticsService(querier)
	kelasService := services.NewKelasService(querier)
	masterService := services.NewMasterService(querier)
	laporanService := services.NewLaporanService(querier, santriService, kelasService)
	importService := services.NewImportService(querier, santriService)
	guruService := services.NewGuruService(querier)
	productCRMService := services.NewProductCRMService(querier)
	productOrderService := services.NewProductOrderService(querier)
	pertemuanService := services.NewPertemuanService(querier, tagihanService)
	startPengingatPertemuanLupa(pertemuanService)
	jadwalPertemuanService := services.NewJadwalPertemuanService(querier)
	notificationService := services.NewNotificationService(querier)
	riayahService := services.NewRiayahService(querier)
	riayahSantriService := services.NewRiayahSantriService(querier)
	koordinatorService := services.NewKoordinatorService(querier)
	koordinatorMonitoringService := services.NewKoordinatorMonitoringService(querier, jadwalPertemuanService)
	tsiService := services.NewTSIService(querier)
	santriStatusService := services.NewSantriStatusService(querier)
	santriStatusService.StartAutoAktifCuti(time.Hour, func(job string, total int, err error) {
		if err != nil {
			slog.Error(job+" gagal", "error", err, "diproses", total)
		} else if total > 0 {
			slog.Info(job, "diproses", total)
		}
	})

	// CRM Leads (lead → closing) fed by the CS AI bridge.
	leadService := services.NewLeadService(querier, santriService)
	jadwalService := services.NewJadwalPenawaranService(querier)
	startLeadRetention(leadService)
	// Follow-up and confirmation sends through the CS AI bridge (PRD CRM 10).
	waOutboxService := services.NewWAOutboxService(querier, services.NewCSBridgeClient(cfg.CSBridgeURL, cfg.CSBridgeOutboundToken))
	startWAOutboxWorker(waOutboxService)
	// Sapa Mahasantri: sapaan harian Admin Kelas lewat GOWA device admin_kelas.
	// Every automatic message from the Admin Kelas number goes through one
	// send engine (GOWA private API key, pacing, quota, emergency switch).
	adminKelasOutbox := services.NewAdminKelasOutboxService(querier, services.NewGowaAPIClient(cfg.GowaURL, cfg.GowaAdminKelasAPIKey))
	sapaService := services.NewSapaService(querier, riayahSantriService, adminKelasOutbox)
	if hermes := services.NewHermesClient(cfg.SapaHermesURL, cfg.SapaHermesAPIKey, cfg.SapaHermesModel); hermes != nil {
		sapaService.SetDrafter(hermes)
	}
	sapaService.SetWebhookAktif(cfg.SapaGowaWebhookSecret != "")
	// Broadcast WhatsApp: devices and keys from GOWA_BROADCAST_DEVICES only.
	broadcastService := services.NewBroadcastService(querier, filepath.Join(filepath.Dir(cfg.DBPath), "broadcast-media"), broadcastDevices(cfg.GowaURL, cfg.GowaBroadcastDevices))
	sapaService.SetBroadcast(broadcastService)
	startBroadcastWorker(broadcastService)
	startSapaWorker(sapaService)
	// Class reminders: one WhatsApp per santri before every meeting.
	pengingatService := services.NewPengingatService(querier, jadwalPertemuanService, adminKelasOutbox)
	pengingatService.SetPencatat(sapaService)
	izinService := services.NewIzinService(querier)
	sapaService.SetIzin(izinService)
	pertemuanService.SetIzin(izinService)
	startPengingatWorker(pengingatService)
	// Monthly reports (R-01..R-06): previous month, topped up to a daily quota.
	raporService := services.NewRaporService(querier, riayahSantriService, adminKelasOutbox)
	todoService := services.NewTodoAdminKelasService(querier, riayahSantriService, adminKelasOutbox)
	todoService.SetRapor(raporService)
	raporService.SetPencatat(sapaService)
	startRaporWorker(raporService)
	startAdminKelasOutboxWorker(adminKelasOutbox)
	metaCAPIService := services.NewMetaCAPIService(querier, services.MetaCAPIConfig{
		DatasetID: cfg.MetaCAPIDatasetID, Token: cfg.MetaCAPIToken, APIVersion: cfg.MetaAPIVersion,
		AppSecret: cfg.MetaCAPIAppSecret, TestEventCode: cfg.MetaCAPITestEventCode,
		EventSourceURL: cfg.MetaCAPIEventSourceURL, PixelID: cfg.MetaPixelID,
	})
	leadService.WithMetaCAPI(metaCAPIService)
	startMetaCAPIWorker(metaCAPIService)
	registrationService := services.NewRegistrationService(querier, leadService, jadwalService, []byte(cfg.SessionSecret)).WithMeta(metaCAPIService).WithAppURL(cfg.AppURL).WithOutbox(waOutboxService)
	affiliateService := services.NewAffiliateService(querier, leadService, []byte(cfg.SessionSecret))
	leadService.WithAffiliates(affiliateService)
	registrationService.WithAffiliates(affiliateService)
	// Komisi affiliate: sinkron guru + rekonsiliasi buku komisi tiap 10 menit.
	affiliateService.StartReconcileWorker(context.Background(), 10*time.Minute)
	switch {
	case cfg.XenditSecretKey == "" || cfg.XenditCallbackToken == "":
		slog.Info("xendit off: XENDIT_SECRET_KEY / XENDIT_CALLBACK_TOKEN not set; pendaftaran pakai transfer manual")
	case !strings.HasPrefix(cfg.AppURL, "https://"):
		slog.Warn("xendit off: APP_URL must be https for checkout return links")
	default:
		registrationService.WithGateway(services.NewXenditGateway(cfg.XenditAPIURL, cfg.XenditSecretKey), cfg.AppURL)
	}
	metaAdsService := services.NewMetaAdsService(querier, services.MetaAdsConfig{
		Token: cfg.MetaAdsToken, AccountIDs: cfg.MetaAdAccountIDs, APIVersion: cfg.MetaAPIVersion, AppSecret: cfg.MetaAppSecret,
	})
	startMetaAdsWorker(metaAdsService)

	// Create storage directories
	if err := os.MkdirAll("storage/uploads", 0755); err != nil {
		slog.Error("failed to create uploads directory", "error", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(services.DefaultProofDir, 0750); err != nil {
		slog.Error("failed to create payment proofs directory", "error", err)
		os.Exit(1)
	}
	if err := os.MkdirAll("storage/avatars", 0755); err != nil {
		slog.Error("failed to create avatars directory", "error", err)
		os.Exit(1)
	}
	if err := os.MkdirAll("data/voice-notes", 0755); err != nil {
		slog.Error("failed to create voice notes directory", "error", err)
		os.Exit(1)
	}

	// Initialize handlers
	uploadHandler := handlers.NewUploadHandler(sessionStore, userService, "storage/uploads")
	santriHandler := handlers.NewSantriHandler(santriService, masterService, kelasService, productCRMService, sessionStore, inertiaService).WithScheduleAlternatives(services.NewSantriScheduleAlternativeService(querier)).WithJadwalPenawaran(jadwalService).WithSantriStatus(santriStatusService)
	onboardingHandler := handlers.NewOnboardingHandler(onboardingService, sessionStore, inertiaService).WithPlanningReadiness(services.NewPlanningReadinessService(querier)).WithPlanningMatching(services.NewPlanningMatchingService(querier)).WithPlanningWorkflow(services.NewClassPlanWorkflowService(querier))
	santriAnalyticsHandler := handlers.NewSantriAnalyticsHandler(santriAnalyticsService, masterService, sessionStore, inertiaService)
	kelasHandler := handlers.NewKelasHandler(kelasService, services.NewKelasPerubahanService(querier, kelasEngine), santriStatusService, masterService, sessionStore, inertiaService)
	masterHandler := handlers.NewMasterHandler(masterService, sessionStore, inertiaService)
	importHandler := handlers.NewImportHandler(importService, sessionStore, inertiaService)
	laporanHandler := handlers.NewLaporanHandler(laporanService, sessionStore, inertiaService)
	adminHandler := handlers.NewAdminHandler(userService, sessionStore, inertiaService)
	keuanganDashboardService := services.NewKeuanganDashboardService(querier, ujrohService)
	overviewService := services.NewOverviewService(querier, keuanganDashboardService, riayahSantriService)
	dashboardHandler := handlers.NewDashboardHandler(overviewService, userService, sessionStore, inertiaService)

	// AI agent access (MCP): tools over the same services as the pages. A new
	// feature adds its tools here too (AGENTS.md, "Tool MCP").
	aiTokenService := services.NewAITokenService(querier)
	aiAgentService := services.NewAIAgentService(querier, overviewService, keuanganDashboardService, riayahSantriService, tsiService, santriService, leadService, metaAdsService, metaCAPIService)
	aiAgentService.SetLayananTulis(koordinatorService, productCRMService)
	aiAgentService.SetLayananOnboarding(onboardingService, jadwalService)
	aiAgentService.SetLayananSapa(sapaService)
	aiAgentService.SetLayananTodo(todoService, izinService, adminKelasOutbox, raporService)
	aiAgentService.SetLayananBroadcast(broadcastService)
	leadProgramService := services.NewLeadProgramService(querier)
	broadcastService.SetAppURL(cfg.AppURL)
	programIjazahService := services.NewProgramIjazahService(querier, filepath.Join(filepath.Dir(cfg.DBPath), "ijazah-foto"))
	programIjazahService.SetBroadcast(broadcastService)
	leadProgramService.SetIjazah(programIjazahService)
	kunjunganService := services.NewKunjunganService(querier)
	guruProfilService := services.NewGuruProfilService(querier, filepath.Join("storage", "guru-foto"), filepath.Join(filepath.Dir(cfg.DBPath), "guru-dokumen"))
	guruAvailabilityService := services.NewGuruAvailabilityService(querier)
	guruTeachingLevelsService := services.NewGuruTeachingLevelsService(querier)
	aiAgentService.SetLayananFitur(services.AILayananFitur{
		Program: leadProgramService, Ijazah: programIjazahService, Link: registrationService, Affiliate: affiliateService,
		Monitoring: koordinatorMonitoringService, Kunjungan: kunjunganService, Kelas: kelasService, Analitik: santriAnalyticsService,
		Pesanan: productOrderService, Pengingat: pengingatService, Ujroh: ujrohService, Laporan: laporanService,
		Guru: guruService, ProfilGuru: guruProfilService, AvailableGuru: guruAvailabilityService, LevelGuru: guruTeachingLevelsService, RiayahGuru: riayahService,
	})

	// API for other platforms: installs the change log triggers, so it runs
	// after the migrations.
	apiKunciService := services.NewAPIKunciService(querier)
	apiDataService := services.NewAPIDataService(querier, aiAgentService)
	if err := apiDataService.Siapkan(context.Background()); err != nil {
		slog.Error("API integrasi gagal disiapkan", "error", err)
	}
	apiWebhookService := services.NewAPIWebhookService(querier, apiDataService, []byte(cfg.SessionSecret), cfg.APIWebhookHostLokal)
	startAPIWorker(apiKunciService, apiWebhookService)
	guruHandler := handlers.NewGuruHandler(guruService, pertemuanService, riayahService, sessionStore, inertiaService, notificationService).WithRiayahSantri(riayahSantriService).WithBeranda(services.NewGuruBerandaService(querier, tsiService))
	pertemuanHandler := handlers.NewPertemuanHandler(guruService, pertemuanService, jadwalPertemuanService, sessionStore, inertiaService)
	pertemuanHandler.SetIzin(izinService)
	jadwalPertemuanHandler := handlers.NewJadwalPertemuanHandler(guruService, jadwalPertemuanService, pertemuanService, sessionStore, inertiaService)
	riayahHandler := handlers.NewRiayahHandler(guruService, riayahService, sessionStore, inertiaService)
	riayahSantriHandler := handlers.NewRiayahSantriHandler(guruService, riayahSantriService, sessionStore, inertiaService)
	tasbihHandler := handlers.NewTasbihHandler(services.NewTasbihService(querier), sessionStore, inertiaService)
	riayahTindakLanjutHandler := handlers.NewRiayahTindakLanjutHandler(riayahSantriService, sessionStore, inertiaService)
	koordinatorGuruHandler := handlers.NewKoordinatorGuruHandler(koordinatorService, koordinatorMonitoringService, pertemuanService, sessionStore, inertiaService)
	koordinatorGuruDirectoryHandler := handlers.NewKoordinatorGuruDirectoryHandler(guruService, koordinatorService, riayahService, sessionStore, inertiaService).WithAvailability(guruAvailabilityService).WithTeachingLevels(guruTeachingLevelsService).WithProfil(guruProfilService)
	koordinatorMonitoringHandler := handlers.NewKoordinatorMonitoringHandler(koordinatorMonitoringService, koordinatorService, pertemuanService, sessionStore, inertiaService)
	koordinatorFeaturesHandler := handlers.NewKoordinatorFeaturesHandler(koordinatorService, guruService, riayahService, sessionStore, inertiaService)
	kunjunganHandler := handlers.NewKunjunganHandler(kunjunganService, koordinatorService, guruService, sessionStore, inertiaService)
	koordinatorAttendanceExportHandler := handlers.NewKoordinatorAttendanceExportHandler(koordinatorService)
	notificationHandler := handlers.NewNotificationHandler(notificationService, sessionStore, inertiaService)
	tsiHandler := handlers.NewTSIHandler(tsiService, guruService, koordinatorService, sessionStore, inertiaService)
	tagihanHandler := handlers.NewTagihanHandler(tagihanService, sessionStore, inertiaService)
	ujrohHandler := handlers.NewUjrohHandler(ujrohService, sessionStore, inertiaService)
	productCRMHandler := handlers.NewProductCRMHandler(productCRMService, masterService, sessionStore, inertiaService)
	productOrderHandler := handlers.NewProductOrderHandler(productOrderService, productCRMService, sessionStore, inertiaService)

	routeHandlers := routes.Handlers{
		Public:                      handlers.NewPublicHandler(authService, userService, inertiaService, assetService),
		Auth:                        handlers.NewAuthHandler(authService, sessionStore, inertiaService),
		App:                         handlers.NewAppHandler(userService, sessionStore, inertiaService),
		Upload:                      uploadHandler,
		Santri:                      santriHandler,
		Onboarding:                  onboardingHandler,
		SantriStatus:                handlers.NewSantriStatusHandler(santriStatusService, sessionStore, inertiaService),
		SantriAnalytics:             santriAnalyticsHandler,
		Kelas:                       kelasHandler,
		KelasPerGuru:                handlers.NewKelasPerGuruHandler(kelasService, sessionStore, inertiaService),
		Master:                      masterHandler,
		Import:                      importHandler,
		Laporan:                     laporanHandler,
		Admin:                       adminHandler,
		Dashboard:                   dashboardHandler,
		Guru:                        guruHandler,
		Pertemuan:                   pertemuanHandler,
		JadwalPertemuan:             jadwalPertemuanHandler,
		Riayah:                      riayahHandler,
		RiayahSantri:                riayahSantriHandler,
		Tasbih:                      tasbihHandler,
		PWA:                         handlers.NewPWAHandler(services.NewPWAService(assetService)),
		RiayahTindakLanjut:          riayahTindakLanjutHandler,
		KoordinatorGuru:             koordinatorGuruHandler,
		KoordinatorGuruDirectory:    koordinatorGuruDirectoryHandler,
		GuruProfil:                  handlers.NewGuruProfilHandler(guruProfilService, guruService, sessionStore, inertiaService),
		KoordinatorMonitoring:       koordinatorMonitoringHandler,
		KoordinatorFeatures:         koordinatorFeaturesHandler,
		Kunjungan:                   kunjunganHandler,
		KoordinatorAttendanceExport: koordinatorAttendanceExportHandler,
		Notifications:               notificationHandler,
		TSI:                         tsiHandler,
		Tagihan:                     tagihanHandler,
		TagihanMassal:               handlers.NewTagihanMassalHandler(tagihanService, sessionStore, inertiaService),
		KeuanganDashboard:           handlers.NewKeuanganDashboardHandler(services.NewKeuanganDashboardService(querier, ujrohService), tagihanService, sessionStore, inertiaService),
		Ujroh:                       ujrohHandler,
		UjrohKomponen:               handlers.NewUjrohKomponenHandler(ujrohService, sessionStore, inertiaService),
		Kasbon:                      handlers.NewKasbonHandler(ujrohService, sessionStore, inertiaService),
		ProductCRM:                  productCRMHandler,
		ProductOrders:               productOrderHandler,
		MCP:                         handlers.NewMCPHandler(aiTokenService, aiAgentService, cfg.AppURL, cfg.AllowedOrigins, Version),
		OAuth:                       handlers.NewOAuthHandler(services.NewOAuthService(querier, cfg.OAuthRedirectHosts), aiAgentService, userService, sessionStore, inertiaService, cfg.AppURL),
		APIV1:                       handlers.NewAPIV1Handler(apiKunciService, apiDataService, cfg.AppURL),
		IntegrasiAPI:                handlers.NewIntegrasiAPIHandler(apiKunciService, apiDataService, apiWebhookService, sessionStore, inertiaService, cfg.AppURL),
		AIAkses:                     handlers.NewAIAksesHandler(aiTokenService, aiAgentService, userService, sessionStore, inertiaService, cfg.AppURL),
		CsAiIngest:                  handlers.NewCsAiIngestHandler(leadService, cfg.CSBridgeIngestToken, cfg.CSBridgeAllowedCIDRs).WithJadwal(jadwalService),
		JadwalPenawaran:             handlers.NewJadwalPenawaranHandler(jadwalService, sessionStore, inertiaService),
		Leads:                       handlers.NewLeadHandler(leadService, sessionStore, inertiaService).WithIntegrations(metaAdsService, metaCAPIService).WithPrograms(leadProgramService).WithRegistration(registrationService).WithAffiliates(affiliateService),
		RegistrationPublic:          handlers.NewRegistrationPublicHandler(registrationService, inertiaService),
		AffiliatePublic:             handlers.NewAffiliatePublicHandler(affiliateService),
		Affiliate:                   handlers.NewAffiliateHandler(affiliateService, sessionStore, inertiaService),
		RegistrationLinks:           handlers.NewRegistrationLinkHandler(registrationService, sessionStore, inertiaService),
		XenditWebhook:               handlers.NewXenditWebhookHandler(registrationService, cfg.XenditCallbackToken),
		ProgramIjazah:               handlers.NewProgramIjazahHandler(programIjazahService, sessionStore, inertiaService),
		IjazahCetak:                 handlers.NewIjazahCetakHandler(programIjazahService, sessionStore, inertiaService),
		LeadPrograms:                handlers.NewLeadProgramHandler(leadService, leadProgramService, productCRMService, sessionStore, inertiaService, routes.LeadSourceEditorRoles),
		ProgramKelas:                handlers.NewProgramKelasHandler(leadProgramService, sessionStore, inertiaService),
		LeadClosing:                 handlers.NewLeadClosingHandler(leadService, sessionStore, inertiaService),
		LeadLaporan:                 handlers.NewLeadLaporanHandler(leadService, sessionStore, inertiaService).WithIntegrations(metaAdsService, metaCAPIService),
		LeadPriority:                handlers.NewLeadPriorityHandler(leadService, sessionStore, inertiaService),
		LeadSources:                 handlers.NewLeadSourceHandler(leadService, sessionStore, inertiaService),
		MetaCAPI:                    handlers.NewMetaCAPIHandler(metaCAPIService, sessionStore, inertiaService),
		MetaAds:                     handlers.NewMetaAdsHandler(metaAdsService, sessionStore, inertiaService),
		LeadFollowups:               handlers.NewLeadFollowupHandler(leadService, waOutboxService, sessionStore, inertiaService),
		Sapa:                        handlers.NewSapaHandler(sapaService, sessionStore, inertiaService),
		Pengingat:                   handlers.NewPengingatHandler(pengingatService),
		Rapor:                       handlers.NewRaporHandler(raporService),
		Todo:                        handlers.NewTodoAdminKelasHandler(todoService, izinService, adminKelasOutbox, sessionStore, inertiaService),
		SapaWebhook:                 handlers.NewSapaWebhookHandler(sapaService, cfg.SapaGowaWebhookSecret),
		Broadcast:                   handlers.NewBroadcastHandler(broadcastService, sessionStore, inertiaService),
		BroadcastKontak:             handlers.NewBroadcastKontakHandler(broadcastService, sessionStore, inertiaService),
		BroadcastWebhook:            handlers.NewBroadcastWebhookHandler(broadcastService, cfg.GowaBroadcastWebhookSecret),
		IntegrasiWhatsApp: handlers.NewIntegrasiWhatsAppHandler(services.NewCRMIntegrationService(querier, services.CRMIntegrationConfig{
			IngestEnabled: cfg.CSBridgeIngestToken != "",
			BridgeURL:     cfg.CSBridgeURL,
			OutboundReady: cfg.CSBridgeURL != "" && cfg.CSBridgeOutboundToken != "",
			GowaURL:       cfg.GowaURL,
			GowaUser:      cfg.GowaUser,
			GowaPass:      cfg.GowaPass,
		}), sessionStore, inertiaService),
	}

	// Setup CSRF middleware (Secure cookies only in production with HTTPS)
	csrfMiddleware := routes.SetupCSRFMiddleware(cfg.SessionSecret, cfg.AppEnv == "production")

	// Setup mailer service (with DB-backed token storage)
	appURL := routes.GetAppURL(cfg.AppPort, cfg.AppEnv)
	mailerService := routes.SetupMailerService(
		querier,
		cfg.SMTPHost,
		cfg.SMTPPort,
		cfg.SMTPUser,
		cfg.SMTPPass,
		cfg.FromEmail,
		cfg.FromName,
		appURL,
	)
	if cfg.SMTPUser != "" && cfg.SMTPPass != "" && routeHandlers.Affiliate != nil {
		routeHandlers.Affiliate.WithMailer(mailerService.SendEmail)
	}

	// Setup password reset handler
	passwordResetHandler := routes.SetupPasswordResetHandler(
		mailerService,
		userService,
		sessionStore,
		inertiaService,
	)
	routeHandlers.PasswordReset = passwordResetHandler

	// Initialize Fiber app
	app := fiber.New(fiber.Config{
		AppName:      "Laju",
		ErrorHandler: customErrorHandler,
		// Required for TUS resumable upload — streams request body instead of buffering
		StreamRequestBody: true,
		// Read buffer for streaming large uploads
		ReadBufferSize: 64 * 1024,
		// Voice-note uploads accept files up to 20 MB plus multipart overhead.
		BodyLimit: 21 * 1024 * 1024,
	})

	// Global middleware
	// Logger: only in development (avoids string allocation per request in prod)
	if cfg.IsDevelopment() {
		app.Use(logger.New())
	}
	app.Use(recover.New())

	// Response compression (brotli > gzip, best speed for low CPU overhead)
	app.Use(compress.New(compress.Config{
		Level: compress.LevelBestSpeed,
	}))

	// Inertia middleware: asset version checking, shared props, Vary header
	app.Use(inertiaService.Middleware())

	// CORS with explicit allowed origins (no AllowOriginsFunc in production)
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.Join(cfg.AllowedOrigins, ","),
		AllowCredentials: true,
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization, X-Inertia, X-Inertia-Version, X-Requested-With, Tus-Resumable, Upload-Length, Upload-Offset, Upload-Metadata, Upload-Draft-Interop-Version, Upload-Complete, Upload-Incomplete, Upload-Concat, Upload-Defer-Length",
		AllowMethods:     "GET, POST, PUT, PATCH, DELETE, OPTIONS, HEAD",
	}))

	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status":  "ok",
			"version": Version,
		})
	})

	// Setup routes (includes static file serving)
	routes.SetupRoutes(app, routeHandlers, sessionStore, userService, mailerService, csrfMiddleware)

	go func() {
		slog.Info("server listening", "port", cfg.AppPort)
		if err := app.Listen(cfg.ListenAddress()); err != nil {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	slog.Info("shutting down", "signal", sig)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := app.ShutdownWithContext(ctx); err != nil {
		slog.Error("shutdown failed", "error", err)
		os.Exit(1)
	}

	slog.Info("server stopped")
}

// initDatabase initializes the SQLite database with optimized settings
func initDatabase(dbPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	// SQLite permits a single writer. One shared connection prevents transient
	// "database is locked" errors when login persists a new session.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	// Enable foreign keys
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return nil, err
	}

	// Optimize SQLite for production (WAL mode for better concurrency)
	if _, err := db.Exec("PRAGMA journal_mode = WAL"); err != nil {
		return nil, err
	}

	// Balance between durability and performance
	if _, err := db.Exec("PRAGMA synchronous = NORMAL"); err != nil {
		return nil, err
	}

	// Set cache size to 16MB (negative value = KB) - optimized for Vultr HF 1-2GB RAM
	if _, err := db.Exec("PRAGMA cache_size = -16000"); err != nil {
		return nil, err
	}

	// Enable memory-mapped I/O for NVMe performance (256MB)
	if _, err := db.Exec("PRAGMA mmap_size = 268435456"); err != nil {
		return nil, err
	}

	// Store temporary tables in memory for better performance
	if _, err := db.Exec("PRAGMA temp_store = MEMORY"); err != nil {
		return nil, err
	}

	// Set busy timeout to 5 seconds (wait for locks instead of failing immediately)
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return nil, err
	}

	// Set WAL autocheckpoint to 1000 pages (default, but explicit is better)
	if _, err := db.Exec("PRAGMA wal_autocheckpoint = 1000"); err != nil {
		return nil, err
	}

	// Test connection
	if err := db.Ping(); err != nil {
		return nil, err
	}

	// Log database optimization status
	logDatabaseOptimizations(db)

	return db, nil
}

// logDatabaseOptimizations logs the current SQLite optimization settings
func logDatabaseOptimizations(db *sql.DB) {
	var journalMode, synchronous string
	var cacheSize, busyTimeout, mmapSize, walAutocheckpoint int

	// Query current settings
	err := db.QueryRow("PRAGMA journal_mode").Scan(&journalMode)
	if err != nil {
		slog.Warn("could not verify journal_mode", "error", err)
	}

	err = db.QueryRow("PRAGMA synchronous").Scan(&synchronous)
	if err != nil {
		slog.Warn("could not verify synchronous", "error", err)
	}

	err = db.QueryRow("PRAGMA cache_size").Scan(&cacheSize)
	if err != nil {
		slog.Warn("could not verify cache_size", "error", err)
	}

	err = db.QueryRow("PRAGMA busy_timeout").Scan(&busyTimeout)
	if err != nil {
		slog.Warn("could not verify busy_timeout", "error", err)
	}

	err = db.QueryRow("PRAGMA mmap_size").Scan(&mmapSize)
	if err != nil {
		slog.Warn("could not verify mmap_size", "error", err)
	}

	err = db.QueryRow("PRAGMA wal_autocheckpoint").Scan(&walAutocheckpoint)
	if err != nil {
		slog.Warn("could not verify wal_autocheckpoint", "error", err)
	}

	slog.Info("sqlite optimizations",
		"journal_mode", journalMode,
		"synchronous", synchronous,
		"cache_size_kb", cacheSize,
		"mmap_size_kb", mmapSize,
		"wal_autocheckpoint", walAutocheckpoint,
		"busy_timeout_ms", busyTimeout,
	)
}

// startPengingatPertemuanLupa reminds gurus every 15 minutes about meetings
// left berlangsung longer than services.BatasLupaDitutup.
func startPengingatPertemuanLupa(pertemuanService *services.PertemuanService) {
	go func() {
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			if n, err := pertemuanService.KirimPengingatLupaDitutup(time.Now()); err != nil {
				slog.Error("pengingat pertemuan lupa ditutup gagal", "error", err)
			} else if n > 0 {
				slog.Info("pengingat pertemuan lupa ditutup terkirim", "jumlah", n)
			}
			<-ticker.C
		}
	}()
}

// startLeadRetention deletes old transcripts of lost/do_not_contact leads once
// a day (PRD CRM 11.2).
func startLeadRetention(leadService *services.LeadService) {
	go func() {
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			if n, err := leadService.PurgeClosedLeadTranscripts(context.Background()); err != nil {
				slog.Error("retensi transkrip lead gagal", "error", err)
			} else if n > 0 {
				slog.Info("retensi transkrip lead", "pesan_dihapus", n)
			}
			<-ticker.C
		}
	}()
}

// startWAOutboxWorker runs the WhatsApp send worker every minute: queue due
// approved follow-ups, then send at most one message through the bridge.
func startWAOutboxWorker(outbox *services.WAOutboxService) {
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			res, err := outbox.Tick(context.Background())
			if err != nil {
				slog.Error("worker kirim WA gagal", "error", err)
				continue
			}
			if res.Queued > 0 || res.Sent > 0 || res.Failed > 0 {
				slog.Info("worker kirim WA", "masuk_antrean", res.Queued, "terkirim", res.Sent, "gagal", res.Failed)
			}
		}
	}()
}

// startAPIWorker delivers data changes to webhooks every 30 seconds and tidies
// up API usage once a day.
func startAPIWorker(kunci *services.APIKunciService, webhook *services.APIWebhookService) {
	go func() {
		kirim, rawat := time.NewTicker(30*time.Second), time.NewTicker(24*time.Hour)
		defer kirim.Stop()
		defer rawat.Stop()
		if err := kunci.Rawat(context.Background()); err != nil {
			slog.Error("perawatan API gagal", "error", err)
		}
		for {
			select {
			case <-kirim.C:
				if err := webhook.Jalankan(context.Background()); err != nil {
					slog.Error("worker webhook API gagal", "error", err)
				}
			case <-rawat.C:
				if err := kunci.Rawat(context.Background()); err != nil {
					slog.Error("perawatan API gagal", "error", err)
				}
			}
		}
	}()
}

// startPengingatWorker plans class reminders every 15 minutes (and once at
// start) for meetings in the next 36 hours.
func startPengingatWorker(p *services.PengingatService) {
	go func() {
		run := func() {
			res, err := p.Rencanakan(context.Background())
			if err != nil {
				slog.Error("worker pengingat kelas gagal", "error", err)
				return
			}
			if res.Dibuat > 0 || res.DataKurang > 0 {
				slog.Info("worker pengingat kelas", "dibuat", res.Dibuat, "data_kurang", res.DataKurang, "catatan", res.Note)
			}
		}
		run()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			run()
		}
	}()
}

// startRaporWorker tops the monthly report queue up every 15 minutes.
func startRaporWorker(r *services.RaporService) {
	go func() {
		run := func() {
			res, err := r.Rencanakan(context.Background())
			if err != nil {
				slog.Error("worker rapor otomatis gagal", "error", err)
				return
			}
			if res.Dibuat > 0 {
				slog.Info("worker rapor otomatis", "dibuat", res.Dibuat, "catatan", res.Note)
			}
		}
		run()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			run()
		}
	}()
}

// broadcastDevices builds one GOWA client per broadcast device key.
func broadcastDevices(gowaURL, raw string) []services.BroadcastDevice {
	out := []services.BroadcastDevice{}
	for _, k := range services.ParseBroadcastDevices(raw) {
		client := services.NewGowaAPIClient(gowaURL, k.Key)
		if client == nil {
			continue
		}
		out = append(out, services.BroadcastDevice{ID: k.ID, Label: k.Label, Gateway: client})
	}
	return out
}

// startBroadcastWorker checks the broadcast queue every second so send times
// land on random seconds; the random gap and limits are enforced in Tick.
func startBroadcastWorker(bc *services.BroadcastService) {
	if !bc.Aktif() {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if err := bc.Tick(context.Background()); err != nil {
				slog.Error("worker broadcast gagal", "error", err)
			}
		}
	}()
}

// startAdminKelasOutboxWorker sends at most one queued Admin Kelas message
// every 5 seconds; pacing and quota are enforced inside Tick.
func startAdminKelasOutboxWorker(outbox *services.AdminKelasOutboxService) {
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		lastNote := ""
		for range ticker.C {
			res, err := outbox.Tick(context.Background())
			if err != nil {
				slog.Error("worker kirim Admin Kelas gagal", "error", err)
				continue
			}
			if res.Sent > 0 || res.Expired > 0 || (res.Note != lastNote && res.Note != "menunggu jeda antar pesan") {
				slog.Info("worker kirim Admin Kelas", "terkirim", res.Sent, "kedaluwarsa", res.Expired, "catatan", res.Note)
			}
			lastNote = res.Note
		}
	}()
}

// startSapaWorker runs Sapa Mahasantri every minute: prepare the queue for
// today and tomorrow, then send at most one greeting when allowed.
func startSapaWorker(sapa *services.SapaService) {
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			res, err := sapa.Tick(context.Background())
			if err != nil {
				slog.Error("worker Sapa Mahasantri gagal", "error", err)
				continue
			}
			if res.Sent > 0 || res.Failed > 0 || res.Skipped > 0 || res.Disusun > 0 {
				slog.Info("worker Sapa Mahasantri", "disusun", res.Disusun, "terkirim", res.Sent, "gagal", res.Failed, "dilewati", res.Skipped, "catatan", res.Note)
			}
		}
	}()
	// Drafts and analyses run on their own loop: one Hermes call can take minutes.
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			for i := 0; i < 5; i++ { // a few threads per tick when a backlog exists
				ok, err := sapa.TickDraf(context.Background())
				if err != nil {
					slog.Error("draf Sapa Mahasantri gagal", "error", err)
				}
				if !ok {
					break
				}
			}
			// Then at most one conversation analysis (summary, problems, profile).
			if _, err := sapa.TickAnalisis(context.Background()); err != nil {
				slog.Error("analisis Sapa Mahasantri gagal", "error", err)
			}
		}
	}()
}

// startMetaCAPIWorker sends the CRM funnel to Meta every 2 minutes. It does
// nothing until META_CAPI_DATASET_ID and META_CAPI_TOKEN are set.
func startMetaCAPIWorker(capi *services.MetaCAPIService) {
	if !capi.Enabled() {
		slog.Info("Meta CAPI nonaktif: META_CAPI_DATASET_ID / META_CAPI_TOKEN belum diisi")
		return
	}
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			res, err := capi.Tick(context.Background())
			if err != nil {
				slog.Error("worker Meta CAPI gagal", "error", err)
				continue
			}
			if res.Queued > 0 || res.Sent > 0 || res.Failed > 0 {
				slog.Info("worker Meta CAPI", "masuk_antrean", res.Queued, "terkirim", res.Sent, "gagal", res.Failed)
			}
		}
	}()
}

// nextMetaAdsSyncTime aligns the next check with 02.00 WIB, regardless of
// when the app process started. WIB is UTC+7 without daylight saving time.
func nextMetaAdsSyncTime(now time.Time) time.Time {
	wib := time.FixedZone("WIB", 7*60*60)
	local := now.In(wib)
	next := time.Date(local.Year(), local.Month(), local.Day(), 2, 0, 0, 0, wib)
	if !local.Before(next) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// startMetaAdsWorker syncs at 02.00 WIB, catches up after a server restart,
// and retries failures every 15 minutes. A successful sync suppresses another
// automatic run until the next WIB day.
func startMetaAdsWorker(ads *services.MetaAdsService) {
	if !ads.Enabled() {
		slog.Info("Sinkron Meta Ads nonaktif: META_ADS_TOKEN / META_AD_ACCOUNT_IDS belum diisi")
		return
	}
	go func() {
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			due, err := ads.DueForDailySync(ctx)
			if err == nil && due {
				var rows int
				rows, err = ads.Sync(ctx, "otomatis")
				if err == nil {
					slog.Info("sinkron Meta Ads selesai", "baris", rows)
				}
			}
			cancel()

			wait := time.Until(nextMetaAdsSyncTime(time.Now()))
			if err != nil {
				slog.Error("sinkron Meta Ads otomatis gagal", "error", err)
				wait = 15 * time.Minute
			}
			timer := time.NewTimer(wait)
			<-timer.C
		}
	}()
}

// startBackgroundCleanup runs periodic cleanup of expired sessions and password reset tokens
func startBackgroundCleanup(querier *queries.Querier) {
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()

		// Run cleanup immediately on startup
		if err := querier.DeleteExpiredSessions(context.Background()); err != nil {
			slog.Error("cleanup: failed to delete expired sessions", "error", err)
		} else {
			slog.Debug("cleanup: expired sessions deleted")
		}
		if err := querier.DeleteExpiredPasswordResets(context.Background()); err != nil {
			slog.Error("cleanup: failed to delete expired password resets", "error", err)
		} else {
			slog.Debug("cleanup: expired password resets deleted")
		}

		for range ticker.C {
			if err := querier.DeleteExpiredSessions(context.Background()); err != nil {
				slog.Error("cleanup: failed to delete expired sessions", "error", err)
			}
			if err := querier.DeleteExpiredPasswordResets(context.Background()); err != nil {
				slog.Error("cleanup: failed to delete expired password resets", "error", err)
			}
		}
	}()
	slog.Info("background cleanup started (interval: 1h)")
}

func runMigrations(db *sql.DB, migrationsDir string) error {
	goose.SetBaseFS(nil)
	if err := goose.SetDialect("sqlite"); err != nil {
		return err
	}

	if err := goose.Up(db, migrationsDir); err != nil {
		return err
	}

	return nil
}

// customErrorHandler handles Fiber errors
func customErrorHandler(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	if e, ok := err.(*fiber.Error); ok {
		code = e.Code
	}

	// For Inertia requests, return JSON
	if c.Get("X-Inertia") == "true" {
		return c.Status(code).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	// Set Content-Type: application/json; charset=utf-8
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)

	// Return custom error page
	return c.Status(code).JSON(fiber.Map{
		"error": err.Error(),
	})
}

// startOnboardingMonitoring delivers in-app notifications on startup and then
// hourly. Milestones are deduplicated in SQLite and never send external WA.
func startOnboardingMonitoring(service *services.OnboardingService) {
	go func() {
		run := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			result, err := service.TickOnboardingNotifications(ctx, time.Now().UTC())
			if err != nil {
				slog.Error("notifikasi onboarding gagal", "error", err)
			} else if result.NotificationsCreated > 0 {
				slog.Info("notifikasi onboarding dibuat", "jumlah", result.NotificationsCreated)
			}
		}
		run()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			run()
		}
	}()
}
