# Imago

High-performance image processing service — resize, crop, face-aware smart crop, video thumbnails, WebP/AVIF conversion.

## Fitur

| Fitur | Keterangan |
|---|---|
| Resize | `w_800`, `h_600`, dengan berbagai fit mode |
| Format | JPEG, PNG, WebP, AVIF, GIF — auto via Accept header |
| Smart Crop | Berbasis entropi libvips (`g_sm`) |
| **Face-Aware Crop** | Deteksi wajah otomatis (`g_face`) |
| **Video Thumbnail** | Ekstrak frame dari video via ffmpeg (`t_5`) |
| Blur / Sharpen | `bl_5`, `sh_1` |
| Grayscale | `gray` |
| Rotate / Flip | `rot_90`, `flip_h`, `flip_v` |
| Brightness/Contrast | `bri_10`, `con_-5` |
| DPR | `dpr_2` — kalikan dimensi untuk layar retina |
| Strip EXIF | `strip` |
| Watermark | `wm_{url}:{opacity}:{pos}` |
| URL Signing | HMAC-SHA256, optional |
| Cache headers | ETag, Cache-Control immutable |
| Concurrency limit | Mencegah overload VPS |

## Format URL

```
/img/{opsi}/{url-sumber}
```

Contoh:
```
# Resize ke 800×600, WebP, quality 80
/img/w_800,h_600,q_80,f_webp/https://example.com/foto.jpg

# Face-aware crop 400×400
/img/w_400,h_400,g_face/https://example.com/orang.jpg

# Smart crop berbasis entropi
/img/w_600,h_400,g_sm/https://example.com/panorama.jpg

# Video thumbnail pada detik ke-5
/img/w_640,h_360,t_5/https://example.com/video.mp4

# Blur + grayscale
/img/w_800,bl_5,gray/https://example.com/foto.jpg

# DPR 2× untuk layar retina
/img/w_400,dpr_2/https://example.com/foto.jpg
```

## Opsi Lengkap

| Parameter | Contoh | Keterangan |
|---|---|---|
| `w_N` | `w_800` | Lebar output (px) |
| `h_N` | `h_600` | Tinggi output (px) |
| `q_N` | `q_80` | Quality 1–100 |
| `f_FORMAT` | `f_webp` | Format: jpeg, png, webp, avif, gif, auto |
| `fit_MODE` | `fit_cover` | cover, contain, fill, crop, pad |
| `g_GRAVITY` | `g_face` | face, sm, c, n, s, e, w, ne, nw, se, sw |
| `bl_N` | `bl_3` | Gaussian blur sigma |
| `sh_N` | `sh_1` | Sharpen strength |
| `gray` | `gray` | Grayscale |
| `rot_N` | `rot_90` | Rotasi: 90, 180, 270 |
| `flip_h` | `flip_h` | Flip horizontal |
| `flip_v` | `flip_v` | Flip vertikal |
| `bri_N` | `bri_10` | Brightness -100 sampai +100 |
| `con_N` | `con_-5` | Contrast -100 sampai +100 |
| `dpr_N` | `dpr_2` | Device pixel ratio |
| `strip` | `strip` | Strip metadata EXIF |
| `t_N` | `t_5` | Timestamp video (detik) |
| `wm_URL:opacity:pos` | `wm_https://…:0.5:se` | Watermark |

## URL Signing

Aktifkan dengan `IMAGO_KEY`:

```bash
# Generate key
openssl rand -hex 32

# Set di .env
IMAGO_KEY=your-secret-key
```

Format URL bertanda tangan:
```
/img/sig_{HMAC_HEX}/{opsi}/{url-sumber}
```

Generate signature (contoh Node.js):
```js
const crypto = require('crypto');
const key = process.env.IMAGO_KEY;
const message = '/w_800,f_webp/https://example.com/img.jpg';
const sig = crypto.createHmac('sha256', key).update(message).digest('hex');
const url = `/img/sig_${sig}/w_800,f_webp/https://example.com/img.jpg`;
```

## Deploy

### Docker

```bash
cp .env.example .env
# Edit .env sesuai kebutuhan
docker-compose up -d
```

### Binary langsung

```bash
# Pastikan libvips dan ffmpeg terinstall
apt-get install libvips-dev ffmpeg

# Build
go build -o imago ./cmd/imago

# Jalankan
IMAGO_PORT=8088 ./imago
```

### Nginx proxy

```nginx
location /img/ {
    proxy_pass http://127.0.0.1:8088;
    proxy_cache_bypass $http_pragma;
    proxy_cache_valid 200 1y;
    add_header X-Cache-Status $upstream_cache_status;
}
```

## Konfigurasi

| Variable | Default | Keterangan |
|---|---|---|
| `IMAGO_PORT` | `8080` | Port HTTP |
| `IMAGO_KEY` | _(kosong)_ | HMAC key, kosong = signing nonaktif |
| `IMAGO_MAX_SRC_SIZE` | `52428800` | Batas ukuran sumber (bytes) |
| `IMAGO_ALLOWED_SOURCES` | _(semua)_ | Hostname sumber diizinkan, pisah koma |
| `IMAGO_CACHE_TTL` | `31536000` | Cache-Control max-age (detik) |
| `IMAGO_MAX_WIDTH` | `8000` | Lebar output maksimum |
| `IMAGO_MAX_HEIGHT` | `8000` | Tinggi output maksimum |
| `IMAGO_CONCURRENT` | `10` | Proses paralel maksimum |
| `IMAGO_FFMPEG_PATH` | `ffmpeg` | Path binary ffmpeg |

## Persyaratan Sistem

- **libvips** ≥ 8.12 (Ubuntu 22.04+: `apt install libvips42`)
- **ffmpeg** (untuk video thumbnail): `apt install ffmpeg`
- **Go** ≥ 1.21 (hanya untuk build)

---

Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
