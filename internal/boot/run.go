package boot

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nalakarsa/internal/config"
	"nalakarsa/internal/routes"
	"nalakarsa/internal/servicebus"
)

var peerEnvs = map[string][]string{
	"identity":  {"community", "timeline"},
	"community": {"identity", "timeline"},
	"timeline":  {"community"},
}

// Run applies per-service migrations in order. Append each new migration to the
// owning service's list so releasing one service does not move another schema.
func Run(name string, configure func(*config.Config, *gorm.DB, *gin.Engine) error, migrations ...func(*gorm.DB) error) {
	migration := flag.Bool("migrate", false, "apply database migrations and exit")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, name, *migration, configure, migrations); err != nil {
		log.Fatalf("%s: %v", name, err)
	}
}

func run(ctx context.Context, name string, migration bool, configure func(*config.Config, *gorm.DB, *gin.Engine) error, migrations []func(*gorm.DB) error) error {
	if len(migrations) == 0 {
		return errors.New("at least one database migration is required")
	}
	dsn := os.Getenv("DATABASE_URL")
	if migration && os.Getenv("MIGRATION_DATABASE_URL") != "" {
		dsn = os.Getenv("MIGRATION_DATABASE_URL")
	}
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	dbCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	db, pool, err := openDatabase(dbCtx, dsn)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()

	if migration {
		return migrateDatabase(ctx, db, name, migrations)
	}
	readyCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	err = databaseReady(readyCtx, db, name, len(migrations))
	cancel()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig()
	if err := config.ConfigureJWT(cfg, name); err != nil {
		return err
	}
	destinations, err := serviceSettings(name, cfg.Env == "production")
	if err != nil {
		return err
	}
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	router := routes.NewRouter(cfg)
	if err := router.SetTrustedProxies(nil); err != nil {
		return err
	}
	router.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.GET("/readyz", func(c *gin.Context) {
		check, cancel := context.WithTimeout(c.Request.Context(), time.Second)
		defer cancel()
		if databaseReady(check, db, name, len(migrations)) != nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Status(http.StatusNoContent)
	})
	if err := configure(cfg, db, router); err != nil {
		return err
	}

	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	servicebus.Start(workerCtx, db, destinations)
	server := &http.Server{
		Addr: ":" + cfg.Port, Handler: router,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
	}
	serverErr := make(chan error, 1)
	go func() { serverErr <- server.ListenAndServe() }()
	log.Printf("%s API listening on %s", name, server.Addr)
	select {
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func serviceSettings(name string, production bool) (map[string]servicebus.Destination, error) {
	peers, ok := peerEnvs[name]
	if !ok {
		return nil, fmt.Errorf("unknown service %q", name)
	}
	for sender, targets := range peerEnvs {
		for _, target := range targets {
			if (sender == name || target == name) && strings.TrimSpace(os.Getenv(tokenEnv(sender, target))) == "" {
				return nil, fmt.Errorf("%s is required", tokenEnv(sender, target))
			}
		}
	}
	destinations := make(map[string]servicebus.Destination)
	for _, peer := range peers {
		key := strings.ToUpper(peer) + "_BASE_URL"
		address := os.Getenv(key)
		parsed, err := url.Parse(address)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" ||
			parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" ||
			strings.TrimRight(parsed.Path, "/") != "" {
			return nil, fmt.Errorf("%s must be an HTTP(S) origin", key)
		}
		if production && parsed.Scheme != "https" {
			return nil, fmt.Errorf("%s must use HTTPS in production", key)
		}
		if name == "identity" || (name == "community" && peer == "timeline") {
			destinations[peer] = servicebus.Destination{URL: address, Token: os.Getenv(tokenEnv(name, peer))}
		}
	}
	return destinations, nil
}

func tokenEnv(sender, receiver string) string {
	return strings.ToUpper(sender + "_TO_" + receiver + "_TOKEN")
}
