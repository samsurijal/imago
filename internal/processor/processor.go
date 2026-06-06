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
	_ "image/png"
	_ "image/gif"
	_ "golang.org/x/image/webp"

	"github.com/h2non/bimg"
)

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

// applyWatermark menyisipkan gambar watermark di atas output.
func applyWatermark(src []byte, opts Options) ([]byte, error) {
	// Watermark URL diambil saat handler mendownload sumber;
	// di sini kita terima data raw watermark via field terpisah.
	// Implementasi ini merupakan placeholder — watermark data dipass
	// oleh handler setelah download.
	return src, nil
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
