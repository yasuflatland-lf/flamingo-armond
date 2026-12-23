package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/lru"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/99designs/gqlgen/graphql/playground"
	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/ravilushqa/otelgqlgen"
	"github.com/rotisserie/eris"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"golang.org/x/sync/errgroup"

	"backend/graph/generated"
	"backend/graph/resolver"
	"backend/internal/auth"
	"backend/internal/cefr"
	"backend/internal/database"
	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/gqlerr"
	"backend/internal/handler/notionsync"
	"backend/internal/handler/ping"
	"backend/internal/loader"
	"backend/internal/logging"
	internalmw "backend/internal/middleware"
	"backend/internal/notion"
	"backend/internal/repository"
	"backend/internal/telemetry"
	"backend/internal/usecase"
)

const queryTimeout = 30 * time.Second
const httpWriteTimeout = 35 * time.Second
const defaultShutdownTimeout = 25 * time.Second

const queryBodyLimitBytes int64 = 2 * 1024 * 1024

type serverConfig struct {
	shutdownTimeout      time.Duration
	introspectionEnabled bool
}

// An unset environment variable must never expose the schema on a new deployment.
func serverConfigFromEnv(logger *slog.Logger) serverConfig {
	shutdownDur := defaultShutdownTimeout
	if v := os.Getenv("SHUTDOWN_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			logger.Warn("invalid SHUTDOWN_TIMEOUT, using default",
				"value", v, "err", err, "default", defaultShutdownTimeout.String())
		} else if d <= 0 {
			logger.Warn("non-positive SHUTDOWN_TIMEOUT, using default",
				"value", v, "default", defaultShutdownTimeout.String())
		} else {
			shutdownDur = d
		}
	}
	return serverConfig{
		shutdownTimeout:      shutdownDur,
		introspectionEnabled: os.Getenv("GRAPHQL_INTROSPECTION") == "on",
	}
}

type appRepos struct {
	tx              repository.TxRunner
	user            repository.UserRepository
	role            repository.RoleRepository
	cardgroup       repository.CardgroupRepository
	masterCardgroup repository.MasterCardgroupRepository
	card            repository.CardRepository
	masterCard      repository.MasterCardRepository
	userCardFSRS    repository.UserCardFSRSRepository
	swipeRecord     repository.SwipeRecordRepository
	pingRecord      repository.PingRecordRepository
	userRole        repository.UserRoleRepository
	userPreference  repository.UserPreferenceRepository
}

func newAppRepos(db *database.DB, logger *slog.Logger) *appRepos {
	return &appRepos{
		tx:              repository.NewTxRunner(db.GORM),
		user:            repository.NewUserRepository(db.GORM),
		role:            repository.NewRoleRepository(db.GORM),
		cardgroup:       repository.NewCardgroupRepository(db.GORM),
		masterCardgroup: repository.NewMasterCardgroupRepository(db.GORM),
		card:            repository.NewCardRepository(db.GORM),
		masterCard:      repository.NewMasterCardRepository(db.GORM),
		userCardFSRS:    repository.NewUserCardFSRSRepository(db.GORM),
		swipeRecord:     repository.NewSwipeRecordRepository(db.GORM),
		pingRecord:      repository.NewPingRecordRepository(db.GORM),
		userRole:        repository.NewUserRoleRepository(db.GORM),
		userPreference:  repository.NewUserPreferenceRepository(db.GORM, logger),
	}
}

type loaderDeps struct {
	user           repository.UserRepository
	userRole       repository.UserRoleRepository
	cardgroup      repository.CardgroupRepository
	card           repository.CardRepository
	userPreference repository.UserPreferenceRepository
	userCardFSRS   repository.UserCardFSRSRepository
}

func (r *appRepos) loaderDeps() loaderDeps {
	return loaderDeps{
		user:           r.user,
		userRole:       r.userRole,
		cardgroup:      r.cardgroup,
		card:           r.card,
		userPreference: r.userPreference,
		userCardFSRS:   r.userCardFSRS,
	}
}

func buildResolver(
	repos *appRepos,
	adminGate *usecase.AdminGate,
	logger *slog.Logger,
	notionEnv notionsync.EnvConfig,
	notionSyncDisabled bool,
	pingToken string,
) (*resolver.Resolver, *ping.Handler, *notionsync.Handler, error) {
	masterDeckUC := usecase.NewMasterDeckUsecase(repos.masterCardgroup, repos.masterCard, repos.card, repos.cardgroup, repos.userRole, repos.tx, logger)
	userUC := usecase.NewUserUsecase(repos.tx, repos.user, repos.userRole, logger)
	cardgroupUC := usecase.NewCardgroupUsecase(repos.tx, repos.cardgroup, repos.userRole)
	// Passing loader.UserPreferenceSource directly makes go-arch-lint infer a forbidden loader -> usecase dependency.
	var learnPrefs usecase.UserPrefsForLearn = loader.UserPreferenceSource{}
	learnUC := usecase.NewLearnUsecase(repos.card, repos.cardgroup, learnPrefs, service.NewOrderingPolicy(), 0, 0, nil)
	swipeUC := usecase.NewSwipeUsecase(repos.tx, repos.card, repos.cardgroup, repos.swipeRecord, service.NewFSRSScheduler(), repos.userCardFSRS, logger)
	cardImportUC := usecase.NewCardImportUsecase(repos.cardgroup, repos.card, repos.tx)
	adminUserUC := usecase.NewAdminUser(repos.tx, repos.user, repos.role, repos.userRole, adminGate)
	adminRoleUC := usecase.NewAdminRole(repos.tx, repos.role, adminGate)
	lastViewedCardgroupUC := usecase.NewLastViewedCardgroup(repos.userPreference, repos.user)
	updateLearnDisplayModeUC := usecase.NewUpdateLearnDisplayMode(repos.userPreference, repos.user)
	updateNewCardRatioUC := usecase.NewUpdateNewCardRatio(repos.userPreference, repos.user)
	pingHandler := ping.New(repos.pingRecord, pingToken)

	var notionSyncHandler *notionsync.Handler
	if !notionSyncDisabled {
		var err error
		notionSyncHandler, err = buildNotionIntegration(repos, notionEnv, logger)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	cardUC := usecase.NewCardUsecase(repos.card, repos.cardgroup, logger)
	// Passing *cefr.WordList directly makes go-arch-lint infer a forbidden cefr -> domain_service dependency.
	var cefrWords domain.CEFRWordList = cefr.NewWordList()
	cefrClassifier := service.NewCEFRClassifier(cefrWords)
	cefrUC := usecase.NewCEFRUsecase(cefrClassifier)
	masterCatalogUC := usecase.NewMasterCatalogUsecase(repos.masterCardgroup)
	masterCatalogImportUC := usecase.NewMasterCatalogImportUsecase(repos.masterCardgroup, masterDeckUC)
	masterCatalogAdminUC := usecase.NewMasterCatalogAdminUsecase(repos.tx, repos.masterCardgroup, adminGate)
	masterCardUC := usecase.NewMasterCardUsecase(repos.tx, repos.masterCard, repos.masterCardgroup, adminGate, logger)
	statsUC := usecase.NewStats(repos.userCardFSRS, repos.swipeRecord, nil)

	resolvers := resolver.NewResolver(userUC, cardgroupUC, cardUC, swipeUC, cardImportUC, adminUserUC, adminRoleUC, lastViewedCardgroupUC, updateLearnDisplayModeUC, updateNewCardRatioUC, learnUC, cefrUC, masterCatalogUC, masterCatalogImportUC, masterCatalogAdminUC, masterCardUC, statsUC)
	return resolvers, pingHandler, notionSyncHandler, nil
}

func buildNotionIntegration(
	repos *appRepos,
	notionEnv notionsync.EnvConfig,
	logger *slog.Logger,
) (*notionsync.Handler, error) {
	retryCfg, err := notion.RetryConfigFromEnv()
	if err != nil {
		return nil, err
	}
	retryCfg.Logger = logger
	notionFetcher := notion.NewFetcher(notionEnv.NotionToken, retryCfg)
	notionSyncUC := usecase.NewMasterNotionSyncUsecase(notionFetcher, repos.masterCardgroup, repos.masterCard, repos.tx, logger)
	return notionsync.New(notionSyncUC, notionEnv.HandlerConfig), nil
}

func newGraphQLServer(r *resolver.Resolver, displayNameGate resolver.DisplayNameRequirer, introspectionEnabled bool) *handler.Server {
	srv := handler.New(generated.NewExecutableSchema(generated.Config{Resolvers: r}))
	srv.SetQueryCache(newQueryCache())
	srv.AddTransport(transport.Options{})
	srv.AddTransport(transport.POST{
		ResponseHeaders: http.Header{
			"Content-Type": []string{"application/graphql-response+json; charset=utf-8"},
		},
	})

	srv.SetRecoverFunc(gqlerr.RecoverFunc)
	srv.AroundOperations(resolver.DisplayNameGateMiddleware(displayNameGate))

	srv.Use(extension.FixedComplexityLimit(100))

	if introspectionEnabled {
		srv.Use(extension.Introspection{})
	}

	srv.Use(otelgqlgen.Middleware())
	srv.Use(extension.AutomaticPersistedQuery{Cache: lru.New[string](100)})

	return srv
}

func newRouter(
	resolvers *resolver.Resolver,
	displayNameGate resolver.DisplayNameRequirer,
	authMW echo.MiddlewareFunc,
	ld loaderDeps,
	pingHandler *ping.Handler,
	notionSyncHandler *notionsync.Handler,
	introspectionEnabled bool,
) *echo.Echo {
	e := echo.New()
	e.Use(internalmw.RequestID())
	e.Use(middleware.Recover())
	e.Use(middleware.RequestLogger())
	// gqlgen buffers the entire POST body, so oversized anonymous requests could exhaust memory.
	// The limit leaves room for JSON overhead on a 1 MiB card import.
	e.Use(middleware.BodyLimit(queryBodyLimitBytes))

	// Echo does not route HEAD to GET, so root probes would trigger 405 error logs.
	e.Match([]string{http.MethodGet, http.MethodHead}, "/", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"service": "flamingo-armond-backend",
		})
	})

	// Render probes with GET, while some uptime monitors send only HEAD.
	healthz := func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"status": "ok",
		})
	}
	e.Match([]string{http.MethodGet, http.MethodHead}, "/health", healthz)

	e.POST("/internal/ping", pingHandler.Handle, pingHandler.RateLimiter())
	if notionSyncHandler != nil {
		e.POST("/internal/notion-sync", notionSyncHandler.Handle)
	}

	gqlSrv := newGraphQLServer(resolvers, displayNameGate, introspectionEnabled)
	// Tracing /health and /playground would add noise.
	otelGQLHandler := otelhttp.NewHandler(
		gqlSrv,
		"graphql.http",
		otelhttp.WithPropagators(otel.GetTextMapPropagator()),
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			return r.Method + " " + r.URL.Path
		}),
	)
	q := e.Group("/query", internalmw.RequestTimeout(queryTimeout), authMW, loader.Middleware(ld.user, ld.userRole, ld.cardgroup, ld.card, ld.userPreference, ld.userCardFSRS))
	q.POST("", echo.WrapHandler(otelGQLHandler))

	// Playground requires schema introspection.
	if introspectionEnabled {
		e.GET("/playground", echo.WrapHandler(playground.Handler("GraphQL", "/query")))
	}

	return e
}

type adminCounter interface {
	CountAdmins(ctx context.Context) (int64, error)
}

// A missing admin seed task should be visible at startup.
func warnIfNoAdmin(ctx context.Context, logger *slog.Logger, counter adminCounter) {
	adminCount, err := counter.CountAdmins(ctx)
	if err != nil {
		logging.LogWarn(ctx, logger, "admin bootstrap: admin count check failed",
			eris.Wrap(err, "run: count admin users for bootstrap check"))
		return
	}
	if adminCount == 0 {
		logger.Warn("admin bootstrap: no admin role-holder exists", "admin_count", adminCount)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	// newRouter captures the global propagator at construction, so initializing telemetry later would silently drop traceparent.
	tracerShutdown, err := telemetry.Init(ctx, logger)
	if err != nil {
		return eris.Wrap(err, "run: telemetry init")
	}
	srvCfg := serverConfigFromEnv(logger)

	pingToken := os.Getenv("PING_TOKEN")
	if pingToken == "" {
		return eris.New("run: PING_TOKEN env var is required")
	}

	cfg, err := auth.ConfigFromEnv()
	if err != nil {
		return err
	}
	kf, err := auth.NewJWKSKeyfunc(ctx, cfg)
	if err != nil {
		return eris.Wrap(err, "run")
	}
	authMW, err := auth.AuthMiddleware(kf, cfg)
	if err != nil {
		return eris.Wrap(err, "run")
	}

	dbCfg, err := database.ConfigFromEnv()
	if err != nil {
		return eris.Wrap(err, "run: db config")
	}
	notionEnv, missingNotionEnv, err := notionsync.OptionalConfigFromEnv()
	if err != nil {
		return err
	}
	notionSyncDisabled := len(missingNotionEnv) > 0
	if notionSyncDisabled {
		slog.WarnContext(ctx, "notion sync: disabled, missing env vars",
			"missing_vars", missingNotionEnv,
		)
	}
	if err := database.Migrate(dbCfg.URL); err != nil {
		return eris.Wrap(err, "run: migrate")
	}
	db, err := database.Open(ctx, dbCfg)
	if err != nil {
		return eris.Wrap(err, "run: db open")
	}

	repos := newAppRepos(db, logger)
	// Passing the concrete repository directly makes deepScan infer auth -> repository.
	var roleChk auth.RoleChecker = repos.userRole
	authSvc := auth.NewService(roleChk)
	adminGate := usecase.NewAdminGate(authSvc, repos.userRole)

	warnIfNoAdmin(ctx, logger, repos.userRole)

	resolvers, pingHandler, notionSyncHandler, err := buildResolver(repos, adminGate, logger, notionEnv, notionSyncDisabled, pingToken)
	if err != nil {
		return err
	}
	e := newRouter(resolvers, usecase.NewDisplayNameGate(repos.user), authMW, repos.loaderDeps(), pingHandler, notionSyncHandler, srvCfg.introspectionEnabled)
	e.Logger = logger

	port := os.Getenv("PORT")
	if port == "" {
		port = "1323"
	}
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           e,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      httpWriteTimeout,
		IdleTimeout:       120 * time.Second,
	}

	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		logger.Info("server starting", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})

	g.Go(func() error {
		<-gctx.Done()
		timeout := srvCfg.shutdownTimeout
		logger.Info("shutdown signal received", "timeout", timeout.String())
		sctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		// In-flight requests need time to release their connections before the pool closes.
		shutdownErr := srv.Shutdown(sctx)
		db.Close()
		if tracerErr := tracerShutdown(sctx); tracerErr != nil {
			logger.Warn("tracer shutdown failed", "err", tracerErr)
		}
		if shutdownErr != nil {
			if errors.Is(shutdownErr, context.DeadlineExceeded) {
				logger.Warn("graceful shutdown timed out, forcing close", "timeout", timeout.String())
				return nil
			}
			return shutdownErr
		}
		return nil
	})

	return g.Wait()
}

func main() {
	logger := slog.New(logging.NewContextHandler(slog.NewJSONHandler(os.Stderr, nil), internalmw.RequestIDFromContext))
	slog.SetDefault(logger)

	// Empty placeholders exported by mise from the root .env would otherwise mask .env.local values.
	_ = godotenv.Overload(".env.local")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logging.LogError(ctx, logger, "server terminated", err)
		os.Exit(1)
	}
}
