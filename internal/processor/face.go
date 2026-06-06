// =============================================================================
// Imago — Face-Aware Smart Crop
// Menggunakan library pigo (pure Go) untuk deteksi wajah tanpa CGo.
// Cascade file di-embed ke binary saat build.
// Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
// =============================================================================

package processor

import (
	_ "embed"
	"image"
	"image/color"
	"math"

	pigo "github.com/esimov/pigo/core"
)

//go:embed cascade/facefinder
var cascadeData []byte

// FaceRect adalah kotak pembatas wajah yang terdeteksi.
type FaceRect struct {
	X, Y, W, H int
	Confidence float32
}

// DetectFaces mendeteksi wajah dalam gambar RGBA dan mengembalikan daftar kotak.
func DetectFaces(img image.Image) []FaceRect {
	bounds := img.Bounds()
	w, h := bounds.Max.X, bounds.Max.Y

	// Konversi ke grayscale float32 array yang dibutuhkan pigo
	pixels := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			// Rumus luminance ITU-R BT.601
			gray := 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(b>>8)
			pixels[y*w+x] = uint8(gray)
		}
	}

	classifier, err := pigo.NewPigo()
	if err != nil {
		return nil
	}
	classifier, err = classifier.Unpack(cascadeData)
	if err != nil {
		return nil
	}

	cParams := pigo.CascadeParams{
		MinSize:     80,
		MaxSize:     min(w, h),
		ShiftFactor: 0.1,
		ScaleFactor: 1.1,
		ImageParams: pigo.ImageParams{
			Pixels: pixels,
			Rows:   h,
			Cols:   w,
			Dim:    w,
		},
	}

	dets := classifier.RunCascade(cParams, 0.0)
	dets = classifier.ClusterDetections(dets, 0.2)

	out := make([]FaceRect, 0, len(dets))
	for _, d := range dets {
		if d.Q < 5.0 {
			continue
		}
		half := d.Scale / 2
		out = append(out, FaceRect{
			X:          d.Col - half,
			Y:          d.Row - half,
			W:          d.Scale,
			H:          d.Scale,
			Confidence: d.Q,
		})
	}
	return out
}

// FaceCropRect menghitung koordinat crop yang memusatkan semua wajah yang
// terdeteksi dalam gambar sumber berukuran (srcW × srcH), dengan dimensi
// target (dstW × dstH). Mengembalikan false jika tidak ada wajah.
func FaceCropRect(faces []FaceRect, srcW, srcH, dstW, dstH int) (x, y, w, h int, ok bool) {
	if len(faces) == 0 {
		return 0, 0, 0, 0, false
	}

	// Hitung bounding box gabungan semua wajah
	minX, minY := math.MaxInt32, math.MaxInt32
	maxX, maxY := 0, 0
	for _, f := range faces {
		if f.X < minX {
			minX = f.X
		}
		if f.Y < minY {
			minY = f.Y
		}
		if f.X+f.W > maxX {
			maxX = f.X + f.W
		}
		if f.Y+f.H > maxY {
			maxY = f.Y + f.H
		}
	}

	// Titik tengah semua wajah
	cx := (minX + maxX) / 2
	cy := (minY + maxY) / 2

	// Sesuaikan rasio output
	cropW := dstW
	cropH := dstH
	if dstW == 0 || dstH == 0 {
		// Tanpa target dimensi, pakai kotak wajah + padding 50%
		faceW := maxX - minX
		faceH := maxY - minY
		pad := int(float64(max(faceW, faceH)) * 0.5)
		cropW = faceW + pad*2
		cropH = faceH + pad*2
	} else {
		// Skalakan crop agar aspek rasio cocok dengan dstW:dstH
		scaleW := float64(srcW) / float64(dstW)
		scaleH := float64(srcH) / float64(dstH)
		scale := math.Min(scaleW, scaleH)
		cropW = int(float64(dstW) * scale)
		cropH = int(float64(dstH) * scale)
	}

	// Pusatkan crop di tengah wajah
	x = cx - cropW/2
	y = cy - cropH/2

	// Clamp agar tidak keluar batas gambar
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x+cropW > srcW {
		x = srcW - cropW
	}
	if y+cropH > srcH {
		y = srcH - cropH
	}
	if x < 0 {
		x = 0
		cropW = srcW
	}
	if y < 0 {
		y = 0
		cropH = srcH
	}

	return x, y, cropW, cropH, true
}

// GrayImage membuat image.Gray dari warna apapun.
func GrayImage(src image.Image) *image.Gray {
	b := src.Bounds()
	dst := image.NewGray(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x, y, color.GrayModel.Convert(src.At(x, y)))
		}
	}
	return dst
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
