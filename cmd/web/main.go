package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"PriceGuesser/internal/app"
	"PriceGuesser/internal/config"
	"PriceGuesser/internal/database"
	"PriceGuesser/internal/game"
	"PriceGuesser/internal/kronan"
	webapp "PriceGuesser/internal/web"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	location, err := time.LoadLocation(cfg.GameTimezone)
	if err != nil {
		log.Fatal(err)
	}

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}

	kronanClient := kronan.NewClient(cfg.KronanAPIBaseURL, cfg.KronanAPIToken, &http.Client{
		Timeout: cfg.RequestTimeout,
	})
	gameService := game.NewService(db, kronanClient, location, cfg.DailyProductGoal)
	handlers := webapp.NewHandlers(gameService, cfg.SessionCookieName, cfg.SessionCookiePath, cfg.SessionSecure)

	var schedulerStop func()
	if gameService.AutoSyncEnabled() {
		startupCtx, cancelStartup := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancelStartup()
		if _, err := gameService.EnsureTodayGame(startupCtx); err != nil {
			log.Fatal(err)
		}

		scheduler, err := app.StartDailySync(gameService, cfg.SyncSchedule, location)
		if err != nil {
			log.Fatal(err)
		}
		schedulerStop = func() {
			scheduler.Stop()
		}
	} else {
		log.Printf("KRONAN_API_TOKEN not set; automatic daily sync is disabled. Use /admin to create manual games.")
	}
	if schedulerStop != nil {
		defer schedulerStop()
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Mount("/", handlers.Router())
	r.Handle("/assets/*", http.StripPrefix("/assets/", http.FileServer(http.Dir("static"))))

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("listening on %s", cfg.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	shutdownCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	<-shutdownCtx.Done()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatal(err)
	}
}
