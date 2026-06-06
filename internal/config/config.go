// =============================================================================
// Imago — Konfigurasi
// Semua nilai dibaca dari environment variable dengan prefix IMAGO_.
// Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
// =============================================================================

package config

import (
	"os"
	"strconv"
	"strings"
)

// Config menyimpan seluruh konfigurasi runtime Imago.
type Config struct {
	// Port HTTP server (default: 8080).
	Port string

	// SignKey adalah kunci HMAC-SHA256 untuk verifikasi URL signature.
	// Kosongkan untuk menonaktifkan signing (hanya untuk jaringan terpercaya).
	SignKey string

	// MaxSrcBytes adalah batas ukuran file sumber yang diizinkan (bytes).
	MaxSrcBytes int64

	// AllowedSources adalah daftar hostname sumber yang diizinkan.
	// Kosong berarti semua sumber diizinkan.
	AllowedSources []string

	// FfmpegPath adalah path ke binary ffmpeg (default: "ffmpeg").
	FfmpegPath string

	// CacheTTL adalah durasi Cache-Control max-age dalam detik.
	CacheTTL int

	// MaxWidth dan MaxHeight membatasi dimensi output maksimum.
	MaxWidth  int
	MaxHeight int

	// ConcurrentLimit membatasi jumlah proses gambar paralel.
	ConcurrentLimit int

	// UserAgent dipakai saat mengambil gambar sumber.
	UserAgent string
}

// Load membaca konfigurasi dari environment.
func Load() *Config {
	return &Config{
		Port:            getEnv("IMAGO_PORT", "8080"),
		SignKey:         getEnv("IMAGO_KEY", ""),
		MaxSrcBytes:     getEnvInt64("IMAGO_MAX_SRC_SIZE", 50*1024*1024),
		AllowedSources:  getEnvList("IMAGO_ALLOWED_SOURCES", ""),
		FfmpegPath:      getEnv("IMAGO_FFMPEG_PATH", "ffmpeg"),
		CacheTTL:        getEnvInt("IMAGO_CACHE_TTL", 365*24*3600),
		MaxWidth:        getEnvInt("IMAGO_MAX_WIDTH", 8000),
		MaxHeight:       getEnvInt("IMAGO_MAX_HEIGHT", 8000),
		ConcurrentLimit: getEnvInt("IMAGO_CONCURRENT", 10),
		UserAgent:       getEnv("IMAGO_USER_AGENT", "imago/1.0"),
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getEnvInt64(key string, def int64) int64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return def
}

func getEnvList(key, def string) []string {
	v := getEnv(key, def)
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
