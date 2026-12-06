package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"timbangan/internal/config"
	"timbangan/internal/db"
	"timbangan/internal/handlers"
	"timbangan/internal/server"
	"timbangan/migrations"
)

func main() {
	cfg := config.Load()

	// Shift boundaries and daily totals follow the plant's time zone, not the container's UTC.
	if loc, err := time.LoadLocation(cfg.TimeZone); err == nil {
		time.Local = loc
	} else {
		log.Printf("unknown time zone %q, keeping the default: %v", cfg.TimeZone, err)
	}

	pool, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("failed to connect to database: ", err)
	}
	defer pool.Close()

	if err := db.Migrate(context.Background(), pool, migrations.FS, "."); err != nil {
		log.Fatal("migrations failed: ", err)
	}

	if created, err := handlers.BootstrapAdmin(context.Background(), pool, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		log.Fatal("bootstrap admin failed: ", err)
	} else if created {
		log.Printf("created first Plant Manager account %q from ADMIN_USERNAME/ADMIN_PASSWORD", cfg.AdminUsername)
	}

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: server.NewRouter(pool, cfg), ReadHeaderTimeout: 10 * time.Second}

	go func() {
		log.Printf("API listening on :%s (time zone %s)", cfg.Port, time.Local)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
