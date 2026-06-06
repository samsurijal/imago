// =============================================================================
// Imago — Video Thumbnail
// Mengekstrak frame dari file video menggunakan ffmpeg.
// Mendukung mp4, webm, mov, avi, mkv, dan format lain yang didukung ffmpeg.
// Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
// =============================================================================

package processor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// VideoExtensions adalah daftar ekstensi file video yang dikenali.
var VideoExtensions = map[string]bool{
	".mp4": true, ".webm": true, ".mov": true, ".avi": true,
	".mkv": true, ".flv": true, ".wmv": true, ".m4v": true,
	".ogv": true, ".3gp": true, ".ts": true,
}

// IsVideoURL mengembalikan true jika URL mengarah ke file video.
func IsVideoURL(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	for ext := range VideoExtensions {
		if strings.HasSuffix(lower, ext) || strings.Contains(lower, ext+"?") {
			return true
		}
	}
	return false
}

// ExtractFrame mengekstrak satu frame dari video di path srcPath pada posisi
// timestamp detik. Mengembalikan data JPEG mentah.
func ExtractFrame(ffmpegPath, srcPath string, timestamp float64) ([]byte, error) {
	// Buat file temp untuk output JPEG
	tmp, err := os.CreateTemp("", "imago-frame-*.jpg")
	if err != nil {
		return nil, fmt.Errorf("temp file: %w", err)
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Format timestamp ss.mmm
	ts := strconv.FormatFloat(timestamp, 'f', 3, 64)

	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-ss", ts,        // seek ke posisi
		"-i", srcPath,    // input
		"-vframes", "1",  // ambil 1 frame
		"-q:v", "2",      // kualitas JPEG (2 = sangat baik)
		"-f", "image2",   // format output
		"-y",             // overwrite jika ada
		tmp.Name(),
	)

	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg: %w\n%s", err, string(out))
	}

	data, err := os.ReadFile(tmp.Name())
	if err != nil {
		return nil, fmt.Errorf("read frame: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("ffmpeg menghasilkan frame kosong pada ts=%.3f", timestamp)
	}
	return data, nil
}

// VideoMeta adalah metadata dasar dari file video.
type VideoMeta struct {
	Duration float64
	Width    int
	Height   int
	Format   string
}

// ProbeVideo membaca metadata video menggunakan ffprobe.
func ProbeVideo(ffmpegPath, srcPath string) (*VideoMeta, error) {
	ffprobePath := strings.Replace(ffmpegPath, "ffmpeg", "ffprobe", 1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, ffprobePath,
		"-v", "quiet",
		"-print_format", "json",
		"-show_streams",
		"-show_format",
		srcPath,
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe: %w", err)
	}

	// Parse sederhana tanpa import encoding/json agar tidak circular
	meta := &VideoMeta{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, `"duration"`) {
			val := extractJSONString(line)
			meta.Duration, _ = strconv.ParseFloat(val, 64)
		}
		if strings.HasPrefix(line, `"width"`) {
			val := extractJSONNumber(line)
			meta.Width, _ = strconv.Atoi(val)
		}
		if strings.HasPrefix(line, `"height"`) {
			val := extractJSONNumber(line)
			meta.Height, _ = strconv.Atoi(val)
		}
	}
	return meta, nil
}

func extractJSONString(line string) string {
	// "key": "value"  →  value
	parts := strings.SplitN(line, ":", 2)
	if len(parts) < 2 {
		return ""
	}
	v := strings.TrimSpace(parts[1])
	v = strings.Trim(v, `",`)
	return v
}

func extractJSONNumber(line string) string {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) < 2 {
		return ""
	}
	v := strings.TrimSpace(parts[1])
	v = strings.Trim(v, `,`)
	return v
}
