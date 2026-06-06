// =============================================================================
// Imago — Parsing Opsi Transformasi
// Format URL: /img/{opsi}/{url-sumber}
// Opsi dipisah koma, contoh: w_800,h_600,q_80,f_webp,fit_cover,g_face
// Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
// =============================================================================

package processor

import (
	"strconv"
	"strings"
)

// Format output gambar.
type Format string

const (
	FormatAuto Format = "auto" // pilih otomatis berdasarkan Accept header
	FormatJPEG Format = "jpeg"
	FormatJPG  Format = "jpg"
	FormatPNG  Format = "png"
	FormatWebP Format = "webp"
	FormatAVIF Format = "avif"
	FormatGIF  Format = "gif"
)

// Fit menentukan cara gambar di-resize ke dalam dimensi target.
type Fit string

const (
	FitCover   Fit = "cover"   // isi penuh, crop sisi berlebih
	FitContain Fit = "contain" // muat dalam kotak, tambah padding jika perlu
	FitFill    Fit = "fill"    // regangkan ke dimensi target tepat
	FitCrop    Fit = "crop"    // crop tanpa resize terlebih dahulu
	FitPad     Fit = "pad"     // seperti contain tapi tambah background
)

// Gravity menentukan titik fokus saat crop.
type Gravity string

const (
	GravityCenter    Gravity = "c"
	GravityNorth     Gravity = "n"
	GravitySouth     Gravity = "s"
	GravityEast      Gravity = "e"
	GravityWest      Gravity = "w"
	GravityNorthEast Gravity = "ne"
	GravityNorthWest Gravity = "nw"
	GravitySouthEast Gravity = "se"
	GravitySouthWest Gravity = "sw"
	GravitySmart     Gravity = "sm"   // smart crop berbasis entropi (libvips)
	GravityFace      Gravity = "face" // face-aware crop (pigo)
)

// Options adalah set lengkap transformasi yang akan diterapkan.
type Options struct {
	Width     int
	Height    int
	Quality   int
	Format    Format
	Fit       Fit
	Gravity   Gravity

	// Filter visual
	Blur      float64
	Sharpen   float64
	Grayscale bool
	Brightness int  // -100 sampai +100
	Contrast   int  // -100 sampai +100
	Saturation int  // -100 sampai +100

	// Transformasi geometri
	Rotate int  // 0, 90, 180, 270
	FlipH  bool
	FlipV  bool

	// Device pixel ratio — kalikan dimensi dengan nilai ini
	DPR float64

	// Strip metadata EXIF/IPTC/XMP
	Strip bool

	// Timestamp frame video dalam detik (0 = awal)
	Timestamp float64

	// Watermark
	WatermarkURL     string
	WatermarkOpacity float64
	WatermarkPos     string // nw, n, ne, w, c, e, sw, s, se

	// Accept header dikirim dari handler untuk format auto
	AcceptHeader string
}

// Defaults mengembalikan opsi bawaan yang masuk akal.
func Defaults() Options {
	return Options{
		Quality:          80,
		Format:           FormatAuto,
		Fit:              FitCover,
		Gravity:          GravityCenter,
		DPR:              1.0,
		WatermarkOpacity: 0.5,
		WatermarkPos:     "se",
	}
}

// Parse mengurai string opsi dari URL path menjadi Options.
// Contoh input: "w_800,h_600,q_75,f_webp,g_face,bl_3"
func Parse(raw string) Options {
	opts := Defaults()
	if raw == "" || raw == "plain" {
		return opts
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		switch {
		case strings.HasPrefix(part, "w_"):
			opts.Width, _ = strconv.Atoi(part[2:])
		case strings.HasPrefix(part, "h_"):
			opts.Height, _ = strconv.Atoi(part[2:])
		case strings.HasPrefix(part, "q_"):
			opts.Quality, _ = strconv.Atoi(part[2:])
		case strings.HasPrefix(part, "f_"):
			opts.Format = Format(part[2:])
		case strings.HasPrefix(part, "fit_"):
			opts.Fit = Fit(part[4:])
		case strings.HasPrefix(part, "g_"):
			opts.Gravity = Gravity(part[2:])
		case strings.HasPrefix(part, "bl_"):
			opts.Blur, _ = strconv.ParseFloat(part[3:], 64)
		case strings.HasPrefix(part, "sh_"):
			opts.Sharpen, _ = strconv.ParseFloat(part[3:], 64)
		case part == "gray":
			opts.Grayscale = true
		case strings.HasPrefix(part, "rot_"):
			opts.Rotate, _ = strconv.Atoi(part[4:])
		case part == "flip_h":
			opts.FlipH = true
		case part == "flip_v":
			opts.FlipV = true
		case strings.HasPrefix(part, "dpr_"):
			if v, err := strconv.ParseFloat(part[4:], 64); err == nil && v > 0 {
				opts.DPR = v
			}
		case part == "strip":
			opts.Strip = true
		case strings.HasPrefix(part, "t_"):
			opts.Timestamp, _ = strconv.ParseFloat(part[2:], 64)
		case strings.HasPrefix(part, "bri_"):
			opts.Brightness, _ = strconv.Atoi(part[4:])
		case strings.HasPrefix(part, "con_"):
			opts.Contrast, _ = strconv.Atoi(part[4:])
		case strings.HasPrefix(part, "sat_"):
			opts.Saturation, _ = strconv.Atoi(part[4:])
		case strings.HasPrefix(part, "wm_"):
			// format: wm_https://...,0.5,se
			wmp := strings.SplitN(part[3:], ":", 3)
			if len(wmp) >= 1 {
				opts.WatermarkURL = wmp[0]
			}
			if len(wmp) >= 2 {
				opts.WatermarkOpacity, _ = strconv.ParseFloat(wmp[1], 64)
			}
			if len(wmp) >= 3 {
				opts.WatermarkPos = wmp[2]
			}
		}
	}

	// Terapkan DPR ke dimensi
	if opts.DPR > 1 {
		if opts.Width > 0 {
			opts.Width = int(float64(opts.Width) * opts.DPR)
		}
		if opts.Height > 0 {
			opts.Height = int(float64(opts.Height) * opts.DPR)
		}
	}

	return opts
}

// ResolveFormat menentukan format output berdasarkan Accept header jika FormatAuto.
// AVIF dilewati di f_auto — encoder libvips AVIF terlalu lambat (~9 detik/gambar)
// untuk penggunaan production real-time. Gunakan f_avif eksplisit jika diperlukan.
func ResolveFormat(opts Options) Format {
	if opts.Format != FormatAuto && opts.Format != "" {
		return opts.Format
	}
	accept := strings.ToLower(opts.AcceptHeader)
	if strings.Contains(accept, "image/webp") {
		return FormatWebP
	}
	return FormatJPEG
}
