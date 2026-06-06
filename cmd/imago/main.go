// =============================================================================
// Imago — Entry Point
// High-performance image processing service.
// Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
// =============================================================================

package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/samsurijal/imago/internal/config"
	"github.com/samsurijal/imago/internal/handler"
)

func main() {
	cfg := config.Load()
	h := handler.New(cfg)

	// Bypass http.ServeMux agar tidak menghapus "//" dari URL sumber
	// (ServeMux secara otomatis redirect path dengan double-slash ke single-slash).
	topHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uri := r.RequestURI
		switch {
		case strings.HasPrefix(uri, "/img/"):
			h.Image(w, r)
		case strings.HasPrefix(uri, "/health"):
			h.Health(w, r)
		case strings.HasPrefix(uri, "/version"):
			h.Version(w, r)
		default:
			http.NotFound(w, r)
		}
	})

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      topHandler,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("imago v1.0.0 listening on :%s", cfg.Port)
		if cfg.SignKey != "" {
			log.Printf("URL signing: aktif")
		} else {
			log.Printf("URL signing: nonaktif (set IMAGO_KEY untuk mengaktifkan)")
		}
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-quit
	log.Println("imago: shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("shutdown: %v", err)
	}
	log.Println("imago: stopped.")
}
