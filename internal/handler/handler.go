// =============================================================================
// Imago — HTTP Handler
//
// Endpoint:
//   GET /img/{opsi}/{url-sumber}          — proses gambar
//   GET /img/sig_{hmac}/{opsi}/{url}      — proses gambar (signed)
//   GET /health                           — status server
//   GET /version                          — versi build
//
// URL sumber dapat berupa URL absolut (https://...) atau path relatif.
// Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
// =============================================================================

package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/samsurijal/imago/internal/config"
	"github.com/samsurijal/imago/internal/processor"
	"github.com/samsurijal/imago/internal/security"
)

const version = "1.0.0"

// Handler menyimpan dependensi untuk semua HTTP handler.
type Handler struct {
	cfg     *config.Config
	sem     chan struct{}
	client  *http.Client
	mu      sync.Mutex
}

// New membuat Handler baru.
func New(cfg *config.Config) *Handler {
	return &Handler{
		cfg: cfg,
		sem: make(chan struct{}, cfg.ConcurrentLimit),
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 20,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

// Health mengembalikan status server.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprintf(w, `{"status":"ok","version":"%s"}`, version)
}

// Version mengembalikan versi build.
func (h *Handler) Version(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"version":"%s"}`, version)
}

// Image adalah handler utama pemrosesan gambar.
// Format path: /img/{[sig_{hmac}/]opsi}/{url-sumber}
func (h *Handler) Image(w http.ResponseWriter, r *http.Request) {
	// Pakai RequestURI (raw) bukan r.URL.Path yang sudah di-normalize.
	// ServeMux sudah di-bypass di main.go, jadi RequestURI mengandung
	// URL sumber yang utuh termasuk "https://".
	path := strings.TrimPrefix(r.RequestURI, "/img/")
	if path == "" {
		http.Error(w, "path tidak lengkap", http.StatusBadRequest)
		return
	}

	// ── Verifikasi signature jika key dikonfigurasi ──────────────────────────
	if h.cfg.SignKey != "" {
		sig, rest, hasSig := security.ParseSignedPath(path)
		if !hasSig {
			http.Error(w, "URL tidak bertanda tangan", http.StatusForbidden)
			return
		}
		if !security.Verify(h.cfg.SignKey, "/"+rest, sig) {
			http.Error(w, "signature tidak valid", http.StatusForbidden)
			return
		}
		path = rest
	}

	// ── Pisahkan opsi dan URL sumber ─────────────────────────────────────────
	// Format: {opsi}/{url-sumber}
	// URL sumber dimulai setelah komponen pertama (opsi)
	optStr, srcRaw, err := splitPath(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// ── Validasi URL sumber ──────────────────────────────────────────────────
	srcURL, err := h.validateSource(srcRaw)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// ── Parse opsi transformasi ──────────────────────────────────────────────
	opts := processor.Parse(optStr)
	opts.AcceptHeader = r.Header.Get("Accept")

	// Batasi dimensi maksimum
	if h.cfg.MaxWidth > 0 && opts.Width > h.cfg.MaxWidth {
		opts.Width = h.cfg.MaxWidth
	}
	if h.cfg.MaxHeight > 0 && opts.Height > h.cfg.MaxHeight {
		opts.Height = h.cfg.MaxHeight
	}

	// ── Ambil gambar sumber ──────────────────────────────────────────────────
	srcData, srcExt, err := h.fetchSource(r.Context(), srcURL)
	if err != nil {
		log.Printf("fetch source %s: %v", srcURL, err)
		http.Error(w, "gagal mengambil sumber", http.StatusBadGateway)
		return
	}

	// ── Concurrency limiter ──────────────────────────────────────────────────
	h.sem <- struct{}{}
	defer func() { <-h.sem }()

	// ── Video: ekstrak frame terlebih dahulu ─────────────────────────────────
	if processor.IsVideoURL(srcURL) || processor.IsVideoURL(srcExt) {
		tmpFile, err := writeTempFile(srcData, srcExt)
		if err != nil {
			http.Error(w, "gagal menulis file temp", http.StatusInternalServerError)
			return
		}
		defer os.Remove(tmpFile)

		srcData, err = processor.ExtractFrame(h.cfg.FfmpegPath, tmpFile, opts.Timestamp)
		if err != nil {
			log.Printf("extract frame %s: %v", srcURL, err)
			http.Error(w, "gagal mengekstrak frame video", http.StatusUnprocessableEntity)
			return
		}
	}

	// ── Proses gambar ────────────────────────────────────────────────────────
	result, err := processor.Process(srcData, opts)
	if err != nil {
		log.Printf("process %s opts=%s: %v", srcURL, optStr, err)
		http.Error(w, "gagal memproses gambar", http.StatusInternalServerError)
		return
	}

	// ── Cache headers ────────────────────────────────────────────────────────
	etag := `"` + etagFor(result.Data) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d, immutable", h.cfg.CacheTTL))
	w.Header().Set("Vary", "Accept")
	w.Header().Set("X-Imago-Width", fmt.Sprint(result.Width))
	w.Header().Set("X-Imago-Height", fmt.Sprint(result.Height))

	// 304 Not Modified
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", result.ContentType)
	w.Header().Set("Content-Length", fmt.Sprint(len(result.Data)))
	w.WriteHeader(http.StatusOK)
	w.Write(result.Data)
}

// ── Helper functions ─────────────────────────────────────────────────────────

// splitPath memisahkan "{opsi}/{url-sumber}" menjadi dua bagian.
// URL sumber bisa merupakan URL absolut atau path multi-segment.
func splitPath(path string) (optStr, src string, err error) {
	// Cari komponen opsi (sebelum '/')
	idx := strings.Index(path, "/")
	if idx < 0 {
		return "", "", fmt.Errorf("format path tidak valid: butuh {opsi}/{url}")
	}
	optStr = path[:idx]
	src = path[idx+1:]
	if src == "" {
		return "", "", fmt.Errorf("URL sumber kosong")
	}
	// Jika src belum punya scheme, prepend IMAGO_BASE_URL (default https://).
	// Ini memungkinkan path-only seperti "2026/04/image.jpg" tanpa embed "://"
	// yang akan di-collapse oleh Cloudflare URL normalization.
	if !strings.Contains(src, "://") {
		base := strings.TrimRight(os.Getenv("IMAGO_BASE_URL"), "/")
		if base == "" {
			base = "https://static.portalnetwork.id"
		}
		src = base + "/" + strings.TrimLeft(src, "/")
	}
	return optStr, src, nil
}

// validateSource memeriksa apakah URL sumber diizinkan.
func (h *Handler) validateSource(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("URL sumber tidak valid: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("scheme tidak didukung: %s", u.Scheme)
	}
	if len(h.cfg.AllowedSources) > 0 {
		allowed := false
		for _, src := range h.cfg.AllowedSources {
			if strings.HasSuffix(u.Hostname(), src) {
				allowed = true
				break
			}
		}
		if !allowed {
			return "", fmt.Errorf("sumber tidak diizinkan: %s", u.Hostname())
		}
	}
	return u.String(), nil
}

// fetchSource mengunduh data gambar dari URL.
func (h *Handler) fetchSource(ctx interface{ Done() <-chan struct{} }, srcURL string) ([]byte, string, error) {
	req, err := http.NewRequest(http.MethodGet, srcURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", h.cfg.UserAgent)

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("sumber HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, h.cfg.MaxSrcBytes))
	if err != nil {
		return nil, "", err
	}

	ext := filepath.Ext(srcURL)
	return data, ext, nil
}

// writeTempFile menyimpan data ke file sementara dan mengembalikan path-nya.
func writeTempFile(data []byte, ext string) (string, error) {
	tmp, err := os.CreateTemp("", "imago-src-*"+ext)
	if err != nil {
		return "", err
	}
	defer tmp.Close()
	if _, err := tmp.Write(data); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// etagFor menghasilkan ETag dari hash SHA-256 data.
func etagFor(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:8])
}
