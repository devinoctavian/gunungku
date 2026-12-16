package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/db"
	"github.com/devinoctavian/gunungku/internal/web"
)

func main() {
	config.LoadDotEnv()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("DB_DSN is required")
	}

	conn, err := db.Open(dsn)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := db.Migrate(ctx, conn); err != nil {
		cancel()
		log.Fatalf("run migrations: %v", err)
	}
	if strings.EqualFold(os.Getenv("RUN_SEED"), "true") {
		now := time.Now().In(config.WIBLocation())
		if err := db.Seed(ctx, conn, now); err != nil {
			cancel()
			log.Fatalf("run demo seed: %v", err)
		}
	}
	cancel()

	app, err := web.New(web.Config{
		DB:        conn,
		NodeName:  os.Getenv("NODE_NAME"),
		JWTSecret: os.Getenv("JWT_SECRET"),
	})
	if err != nil {
		log.Fatalf("init web app: %v", err)
	}

	srv := web.NewHTTPServer(":"+port, app.Handler())

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("GunungKu listening on :%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-stop
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
