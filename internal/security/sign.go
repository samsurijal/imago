// =============================================================================
// Imago — URL Signing (HMAC-SHA256)
// Melindungi endpoint dari penyalahgunaan dengan memverifikasi signature
// pada setiap request. Signature ditempatkan sebagai komponen pertama path.
//
// Format URL bertanda tangan:
//   /img/sig_{HMAC_HEX}/{opsi}/{url-sumber}
//
// Cara generate signature (client):
//   message = "/{opsi}/{url-sumber}"
//   signature = HMAC-SHA256(key, message) → hex
//   url = /img/sig_{signature}/{opsi}/{url-sumber}
//
// Hak Cipta (c) 2026 Sam Rijal. Hak cipta dilindungi.
// =============================================================================

package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Sign menghasilkan signature HMAC-SHA256 (hex) untuk message.
func Sign(key, message string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify memeriksa apakah signature cocok dengan message dan key.
// Menggunakan perbandingan constant-time untuk mencegah timing attack.
func Verify(key, message, sig string) bool {
	expected := Sign(key, message)
	return hmac.Equal([]byte(expected), []byte(sig))
}

// ParseSignedPath memisahkan signature dari path yang sudah ditandatangani.
// Input:  "sig_abc123/w_800,h_600/https://example.com/img.jpg"
// Output: signature="abc123", rest="w_800,h_600/https://example.com/img.jpg"
func ParseSignedPath(path string) (signature, rest string, ok bool) {
	if !strings.HasPrefix(path, "sig_") {
		return "", path, false
	}
	path = path[4:] // strip "sig_"
	idx := strings.Index(path, "/")
	if idx < 0 {
		return path, "", true
	}
	return path[:idx], path[idx+1:], true
}

// BuildSignedURL membangun URL lengkap dengan signature.
func BuildSignedURL(key, optStr, srcURL string) string {
	message := "/" + optStr + "/" + srcURL
	sig := Sign(key, message)
	return "/img/sig_" + sig + "/" + optStr + "/" + srcURL
}
