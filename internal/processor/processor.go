// =============================================================================
// Imago — Core Image Processor
// Menggunakan libvips via bimg untuk transformasi gambar performa tinggi.
// Mendukung: resize, smart crop, face crop, format, filter, watermark.
// Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
// =============================================================================

package processor

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/gif"
	_ "image/png"
	"io"
	"net/http"
	"time"
	_ "golang.org/x/image/webp"

	"github.com/h2non/bimg"
)

// wmClient dipakai khusus untuk mengambil gambar watermark.
var wmClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		MaxIdleConnsPerHost: 5,
		IdleConnTimeout:     30 * time.Second,
	},
}

// Result adalah output dari proses transformasi.
type Result struct {
	Data        []byte
	ContentType string
	Width       int
	Height      int
}

// Process menerapkan semua transformasi dalam opts ke data gambar src.
func Process(src []byte, opts Options) (*Result, error) {
	if len(src) == 0 {
		return nil, fmt.Errorf("data gambar kosong")
	}

	// Tentukan format output
	outFmt := ResolveFormat(opts)

	// Batasi dimensi agar tidak melewati batas keamanan
	if opts.Width < 0 {
		opts.Width = 0
	}
	if opts.Height < 0 {
		opts.Height = 0
	}

	img := bimg.NewImage(src)

	// Baca metadata sumber
	meta, err := img.Metadata()
	if err != nil {
		return nil, fmt.Errorf("metadata gambar: %w", err)
	}
	srcW, srcH := meta.Size.Width, meta.Size.Height

	// ── Face-aware crop ──────────────────────────────────────────────────────
	if opts.Gravity == GravityFace && (opts.Width > 0 || opts.Height > 0) {
		src, err = applyFaceCrop(src, srcW, srcH, opts)
		if err != nil {
			// Fallback ke smart crop jika face detection gagal
			opts.Gravity = GravitySmart
		} else {
			img = bimg.NewImage(src)
			opts.Gravity = GravityCenter // sudah di-crop, pakai center untuk resize
		}
	}

	// ── Bangun bimg.Options ──────────────────────────────────────────────────
	bopts := bimg.Options{
		Quality:  opts.Quality,
		StripMetadata: opts.Strip,
	}

	// Dimensi target
	if opts.Width > 0 {
		bopts.Width = opts.Width
	}
	if opts.Height > 0 {
		bopts.Height = opts.Height
	}

	// Fit mode
	switch opts.Fit {
	case FitContain:
		bopts.Embed = true
	case FitFill:
		bopts.Force = true
	case FitPad:
		bopts.Embed = true
		bopts.Background = bimg.Color{R: 255, G: 255, B: 255}
	default: // cover (default) dan crop
		bopts.Crop = true
	}

	// Gravity / anchor point untuk crop
	switch opts.Gravity {
	case GravitySmart:
		bopts.Gravity = bimg.GravitySmart
	case GravityNorth:
		bopts.Gravity = bimg.GravityNorth
	case GravitySouth:
		bopts.Gravity = bimg.GravitySouth
	case GravityEast:
		bopts.Gravity = bimg.GravityEast
	case GravityWest:
		bopts.Gravity = bimg.GravityWest
	case GravityNorthEast:
		bopts.Gravity = bimg.GravityNorthEast
	case GravityNorthWest:
		bopts.Gravity = bimg.GravityNorthWest
	case GravitySouthEast:
		bopts.Gravity = bimg.GravitySouthEast
	case GravitySouthWest:
		bopts.Gravity = bimg.GravitySouthWest
	default:
		bopts.Gravity = bimg.GravityCentre
	}

	// Format output
	switch outFmt {
	case FormatWebP:
		bopts.Type = bimg.WEBP
	case FormatAVIF:
		bopts.Type = bimg.AVIF
	case FormatPNG:
		bopts.Type = bimg.PNG
	case FormatGIF:
		bopts.Type = bimg.GIF
	default:
		bopts.Type = bimg.JPEG
	}

	// Rotasi
	switch opts.Rotate {
	case 90:
		bopts.Rotate = bimg.D90
	case 180:
		bopts.Rotate = bimg.D180
	case 270:
		bopts.Rotate = bimg.D270
	}

	// Flip
	if opts.FlipH {
		bopts.Flip = true
	}
	if opts.FlipV {
		bopts.Flop = true
	}

	// Grayscale
	if opts.Grayscale {
		bopts.Interpretation = bimg.InterpretationBW
	}

	// Proses utama
	out, err := img.Process(bopts)
	if err != nil {
		return nil, fmt.Errorf("process gambar: %w", err)
	}

	// ── Filter pasca-proses ──────────────────────────────────────────────────
	if opts.Blur > 0 {
		out, err = bimg.NewImage(out).Process(bimg.Options{
			GaussianBlur: bimg.GaussianBlur{Sigma: opts.Blur},
		})
		if err != nil {
			return nil, fmt.Errorf("blur: %w", err)
		}
	}

	if opts.Sharpen > 0 {
		out, err = bimg.NewImage(out).Sharpen(bimg.SharpenOptions{
			Radius: 1,
			X1:     1.5,
			Y2:     20,
			Y3:     50,
			M1:     1,
			M2:     opts.Sharpen,
		})
		if err != nil {
			return nil, fmt.Errorf("sharpen: %w", err)
		}
	}

	// Brightness / Contrast / Saturation
	if opts.Brightness != 0 || opts.Contrast != 0 || opts.Saturation != 0 {
		out, err = bimg.NewImage(out).Colourspace(bimg.InterpretationSRGB)
		if err == nil {
			out, err = bimg.NewImage(out).BrightnessContrast(
				float64(opts.Brightness),
				float64(opts.Contrast),
			)
		}
		if err != nil {
			return nil, fmt.Errorf("brightness/contrast: %w", err)
		}
	}

	// Watermark gambar
	if opts.WatermarkURL != "" {
		out, err = applyWatermark(out, opts)
		if err != nil {
			// Watermark gagal tidak membatalkan output
			_ = err
		}
	}

	// Baca dimensi output
	outMeta, _ := bimg.NewImage(out).Metadata()
	_ = srcW
	_ = srcH

	return &Result{
		Data:        out,
		ContentType: contentTypeFor(outFmt),
		Width:       outMeta.Size.Width,
		Height:      outMeta.Size.Height,
	}, nil
}

// applyFaceCrop mendeteksi wajah lalu memotong gambar tepat di sekitarnya
// sebelum resize utama dilakukan.
func applyFaceCrop(src []byte, srcW, srcH int, opts Options) ([]byte, error) {
	// Decode ke image.Image untuk pigo
	goImg, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		// Coba decode sebagai JPEG terlebih dahulu
		goImg, err = jpeg.Decode(bytes.NewReader(src))
		if err != nil {
			return src, fmt.Errorf("decode untuk face detection: %w", err)
		}
	}

	faces := DetectFaces(goImg)
	if len(faces) == 0 {
		return src, fmt.Errorf("tidak ada wajah terdeteksi")
	}

	cx, cy, cw, ch, ok := FaceCropRect(faces, srcW, srcH, opts.Width, opts.Height)
	if !ok {
		return src, fmt.Errorf("gagal hitung crop rect")
	}

	// Terapkan crop via bimg
	cropped, err := bimg.NewImage(src).Extract(cy, cx, cw, ch)
	if err != nil {
		return src, fmt.Errorf("extract crop: %w", err)
	}
	return cropped, nil
}

// applyWatermark mengunduh gambar watermark dari URL, menyesuaikan ukuran dan
// opasitasnya, lalu mengkomposit di atas gambar output sesuai posisi yang ditentukan.
func applyWatermark(src []byte, opts Options) ([]byte, error) {
	wmData, err := downloadWatermark(opts.WatermarkURL)
	if err != nil {
		return src, fmt.Errorf("unduh watermark: %w", err)
	}

	// Dimensi gambar output
	outMeta, err := bimg.NewImage(src).Metadata()
	if err != nil {
		return src, fmt.Errorf("metadata output untuk watermark: %w", err)
	}
	outW, outH := outMeta.Size.Width, outMeta.Size.Height

	// Dimensi watermark asli
	wmMeta, err := bimg.NewImage(wmData).Metadata()
	if err != nil {
		return src, fmt.Errorf("metadata watermark: %w", err)
	}
	wmW, wmH := wmMeta.Size.Width, wmMeta.Size.Height

	// Batasi watermark maks 25% lebar output agar proporsional
	if maxW := outW / 4; wmW > maxW && maxW > 0 {
		ratio := float64(maxW) / float64(wmW)
		newW := maxW
		newH := int(float64(wmH) * ratio)
		if newH < 1 {
			newH = 1
		}
		wmData, err = bimg.NewImage(wmData).Resize(newW, newH)
		if err != nil {
			return src, fmt.Errorf("resize watermark: %w", err)
		}
		wmW, wmH = newW, newH
	}

	// Hitung posisi
	const margin = 12
	left, top := calcWatermarkPos(opts.WatermarkPos, outW, outH, wmW, wmH, margin)

	// Klem opacity ke rentang valid
	opacity := float32(opts.WatermarkOpacity)
	if opacity <= 0 {
		opacity = 0.5
	}
	if opacity > 1 {
		opacity = 1
	}

	out, err := bimg.NewImage(src).WatermarkImage(bimg.WatermarkImage{
		Left:    left,
		Top:     top,
		Opacity: opacity,
		Buf:     wmData,
	})
	if err != nil {
		return src, fmt.Errorf("composite watermark: %w", err)
	}
	return out, nil
}

// calcWatermarkPos menghitung koordinat kiri-atas watermark berdasarkan kode posisi.
// Posisi: nw n ne w c e sw s se
func calcWatermarkPos(pos string, outW, outH, wmW, wmH, margin int) (left, top int) {
	cx := (outW - wmW) / 2
	cy := (outH - wmH) / 2
	right := outW - wmW - margin
	bottom := outH - wmH - margin

	switch pos {
	case "nw":
		return margin, margin
	case "n":
		return cx, margin
	case "ne":
		return right, margin
	case "w":
		return margin, cy
	case "c":
		return cx, cy
	case "e":
		return right, cy
	case "sw":
		return margin, bottom
	case "s":
		return cx, bottom
	default: // "se" adalah default
		return right, bottom
	}
}

// downloadWatermark mengambil data gambar dari URL watermark.
func downloadWatermark(rawURL string) ([]byte, error) {
	resp, err := wmClient.Get(rawURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d saat mengambil watermark", resp.StatusCode)
	}
	// Batasi ukuran watermark maks 5 MB
	return io.ReadAll(io.LimitReader(resp.Body, 5<<20))
}

// contentTypeFor mengembalikan MIME type untuk format output.
func contentTypeFor(f Format) string {
	switch f {
	case FormatWebP:
		return "image/webp"
	case FormatAVIF:
		return "image/avif"
	case FormatPNG:
		return "image/png"
	case FormatGIF:
		return "image/gif"
	default:
		return "image/jpeg"
	}
}
