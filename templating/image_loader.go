package templating

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LoadImage loads an image from various sources: base64, file path, HTTP URL, or embedded
func LoadImage(src string) (image.Image, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, fmt.Errorf("src kosong")
	}

	// 1. Base64 data URI (data:image/png;base64,...)
	if strings.HasPrefix(src, "data:") {
		commaIdx := strings.Index(src, ",")
		if commaIdx > 0 {
			b64data := src[commaIdx+1:]
			decoded, err := base64.StdEncoding.DecodeString(b64data)
			if err == nil {
				img, _, err := image.Decode(bytes.NewReader(decoded))
				if err == nil {
					return img, nil
				}
			}
		}
	}

	// 2. HTTP/HTTPS URL
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Get(src)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == 200 {
				img, _, err := image.Decode(resp.Body)
				if err == nil {
					return img, nil
				}
			}
		}
	}

	// 3. File path (local or UNC)
	cleanSrc := NormalizePath(src)
	if fi, err := os.Stat(cleanSrc); err == nil && !fi.IsDir() {
		file, err := os.Open(cleanSrc)
		if err == nil {
			defer file.Close()
			img, _, err := image.Decode(file)
			if err == nil {
				return img, nil
			}
		}
	}

	// 4. Relative to executable directory
	exePath, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exePath)
		candidates := []string{
			filepath.Join(exeDir, cleanSrc),
			filepath.Join(exeDir, "assets", cleanSrc),
			filepath.Join(exeDir, "template", cleanSrc),
		}
		for _, c := range candidates {
			if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
				file, err := os.Open(c)
				if err == nil {
					defer file.Close()
					img, _, err := image.Decode(file)
					if err == nil {
						return img, nil
					}
				}
			}
		}
	}

	// 5. Embedded assets (fallback in binary)
	if embeddedAssetsFS != nil {
		base := filepath.Base(cleanSrc)
		candidates := []string{
			"assets/" + base,
			base,
		}
		for _, c := range candidates {
			if data, err := fs.ReadFile(embeddedAssetsFS, c); err == nil {
				img, _, err := image.Decode(bytes.NewReader(data))
				if err == nil {
					return img, nil
				}
			}
		}
	}

	return nil, fmt.Errorf("gagal memuat gambar dari: %s", src)
}

// LoadImageFromBytes loads image from raw bytes
func LoadImageFromBytes(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}
