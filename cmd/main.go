package main

import (
	"auto-reconcile/internal/adapter/abs"
	"auto-reconcile/internal/adapter/brtpay"
	"auto-reconcile/internal/adapter/dbtpay"
	"auto-reconcile/internal/adapter/notifier"
	"auto-reconcile/internal/adapter/sftp"
	"auto-reconcile/internal/config"
	"auto-reconcile/internal/logger"
	"auto-reconcile/internal/repository"
	"auto-reconcile/internal/usecase"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
)

type cfgAccessor struct {
	cfg config.Config
}

func (c cfgAccessor) GetAgentInDir() string   { return c.cfg.SFTP.Dirs.AgentIn }
func (c cfgAccessor) GetVendorInDir() string  { return c.cfg.SFTP.Dirs.VendorIn }
func (c cfgAccessor) GetAgentOutDir() string  { return c.cfg.SFTP.Dirs.AgentOut }
func (c cfgAccessor) GetVendorOutDir() string { return c.cfg.SFTP.Dirs.VendorOut }

func main() {
	logger.Init()
	log := logger.Log
	log.Info("AutoReconcile starting...")

	configPath := os.Getenv("CONFIG_FILE")
	if configPath == "" {
		configPath = filepath.Join("./", "config.yaml")
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		log.WithError(err).Fatal("failed to load config")
	}

	db, err := sql.Open("postgres", cfg.DB.DSN)
	if err != nil {
		log.WithError(err).Fatal("connect to db")
	}
	if err = db.Ping(); err != nil {
		log.WithError(err).Fatal("db ping")
	}
	if err := migrate(db); err != nil {
		log.WithError(err).Fatal("migrate")
	}
	log.WithField("dsn", cfg.DB.DSN).Info("DB connected and migrated")

	sftpClient, err := sftp.New(cfg)
	if err != nil {
		log.WithError(err).Fatal("sftp init")
	}
	defer sftpClient.Close()
	log.WithFields(map[string]interface{}{
		"host": cfg.SFTP.Host,
		"port": cfg.SFTP.Port,
	}).Info("SFTP client initialized")

	brtAdapter := brtpay.New(nil, cfg.BRTPay.BaseURL, cfg.BRTPay.PartnerID)
	dbtAdapter := dbtpay.New(nil, cfg.DBTPay.BaseURL, cfg.DBTPay.PartnerID)
	absAdapter, err := abs.New(cfg)
	if err != nil {
		log.WithError(err).Fatal("failed to init ABS adapter")
	}

	notifierClient := notifier.New(nil, cfg.Telegram.Token, cfg.Telegram.ChatID)

	regRepo := repository.NewRegistryRepo(db)
	discRepo := repository.NewDiscrepancyRepo(db)

	reconciler := usecase.NewReconciler(
		brtAdapter,
		dbtAdapter,
		sftpClient,
		regRepo,
		discRepo,
		absAdapter,
		notifierClient,
		cfgAccessor{cfg: cfg},
	)

	pollEvery, err := cfg.ParsePollEvery()
	if err != nil {
		log.WithError(err).Fatal("invalid poll_every")
	}
	loc, err := time.LoadLocation("Asia/Dushanbe")
	if err != nil {
		log.WithError(err).Fatal("failed to load timezone")
	}

	hour := 0
	minute := 0
	scheduler := usecase.NewScheduler(reconciler, cfgAccessor{cfg: cfg}, hour, minute, pollEvery, loc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go scheduler.Start(ctx)
	log.Info("Scheduler started")

	// Gin сервер
	router := gin.Default()
	router.GET("/healthz", func(c *gin.Context) {
		c.String(200, "OK")
	})

	serverPort := ":8080"

	go func() {
		log.WithField("addr", serverPort).Info("Gin HTTP server starting")
		if err := router.Run(serverPort); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.WithError(err).Fatal("Gin server failed")
		}
	}()

	// Graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh
	log.WithField("signal", sig.String()).Info("Shutting down...")
	cancel()
	time.Sleep(1 * time.Second)
	log.Info("Bye")
}

func migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS registry_files (
			id UUID PRIMARY KEY,
			file_name TEXT UNIQUE NOT NULL,
			file_type TEXT NOT NULL,
			direction TEXT NOT NULL,
			file_date DATE NOT NULL,
			file_hash TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`,
		`CREATE TABLE IF NOT EXISTS transactions (
			id UUID PRIMARY KEY,
			date DATE NOT NULL,
			amount NUMERIC(18,2) NOT NULL,
			currency TEXT NOT NULL,
			account TEXT NOT NULL,
			payment_id TEXT,
			humo_id TEXT NOT NULL,
			source TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS discrepancies (
			id UUID PRIMARY KEY,
			registry_file_id UUID NOT NULL REFERENCES registry_files(id),
			transaction_id UUID NOT NULL REFERENCES transactions(id),
			reason TEXT NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}
