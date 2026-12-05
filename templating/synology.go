package templating

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"print-service/config"
)

const (
	synHTTPTimeout  = 10 * time.Second
	synMaxBodyBytes = 10 << 20 // 10 MB
)

// Synology is a read-only client for the Synology REST file API (base_url + directory endpoints).
// There are intentionally NO upload/delete/create operations: template files are managed manually on the NAS.
type Synology struct {
	BaseURL      string
	Base         string
	TemplatePath string
	ListType     string
	CacheTTLSec  int
}

// NewSynology builds a Synology client from one environment profile value
func NewSynology(cfg config.SynologyProfileCfg) *Synology {
	return &Synology{
		BaseURL:      config.NormalizeSynologyBaseURL(cfg.BaseURL),
		Base:         strings.TrimSpace(cfg.Base),
		TemplatePath: strings.Trim(strings.Trim(cfg.TemplatePath, " "), "/"),
		ListType:     strings.TrimSpace(cfg.ListType),
		CacheTTLSec:  cfg.CacheTTLSec,
	}
}

// SynologyFromConfig builds a Synology client from a profile of the in-memory config ("" = default environment)
func SynologyFromConfig(env string) *Synology {
	return NewSynology(config.GetConfig().Synology.Profile(env))
}

// RemoteActive reports whether the active template source is the Synology REST API
func RemoteActive() bool {
	cfg := config.GetConfig()
	if strings.ToLower(strings.TrimSpace(cfg.TemplateSource)) != "synology" {
		return false
	}
	p := cfg.Synology.Profile("")
	return p.BaseURL != "" && strings.TrimSpace(p.Base) != ""
}

// RemoteProfile validates a per-request environment override ("" = default environment)
// and reports whether the synology download path is usable for that profile
func RemoteProfile(env string) (config.SynologyProfileCfg, error) {
	cfg := config.GetConfig()
	if !config.ValidSynologyEnvironment(env) && strings.TrimSpace(env) != "" {
		return config.SynologyProfileCfg{}, fmt.Errorf("environment harus '%s' atau '%s'", config.EnvStaging, config.EnvProduction)
	}
	p := cfg.Synology.Profile(env)
	if p.BaseURL == "" || strings.TrimSpace(p.Base) == "" {
		name := env
		if name == "" {
			name = "default"
		}
		return config.SynologyProfileCfg{}, fmt.Errorf("konfigurasi Synology environment '%s' belum lengkap (base_url/base) — atur via POST /api/config/synology", name)
	}
	return p, nil
}

// synCacheEntry holds a downloaded remote file together with its fetch time
type synCacheEntry struct {
	data      []byte
	fetchedAt time.Time
}

var (
	synCacheMu sync.RWMutex
	synCache   = map[string]synCacheEntry{}
)

// ClearSynologyCache drops all cached remote template downloads (dipanggil saat konfigurasi berubah)
func ClearSynologyCache() {
	synCacheMu.Lock()
	defer synCacheMu.Unlock()
	synCache = map[string]synCacheEntry{}
}

func synCacheGet(key string, ttl time.Duration) ([]byte, bool) {
	synCacheMu.RLock()
	defer synCacheMu.RUnlock()
	e, ok := synCache[key]
	if !ok {
		return nil, false
	}
	if ttl > 0 && time.Since(e.fetchedAt) > ttl {
		return nil, false
	}
	return e.data, true
}

func synCacheStaleGet(key string) ([]byte, bool) {
	synCacheMu.RLock()
	defer synCacheMu.RUnlock()
	e, ok := synCache[key]
	if !ok {
		return nil, false
	}
	return e.data, true
}

func synCachePut(key string, data []byte) {
	synCacheMu.Lock()
	defer synCacheMu.Unlock()
	synCache[key] = synCacheEntry{data: data, fetchedAt: time.Now()}
}

// encodePathSegments encodes each URL path segment (spasi, unicode, dll) lalu menggabungkannya dengan "/"
func encodePathSegments(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (s *Synology) httpClient() *http.Client {
	return &http.Client{Timeout: synHTTPTimeout}
}

// cacheKey identifies a downloaded remote file across config changes
func (s *Synology) cacheKey(folder, fileName string) string {
	return s.BaseURL + "|" + s.Base + "|" + folder + "/" + fileName
}

// remoteFolder returns the active remote folder without leading/trailing slash
func (s *Synology) remoteFolder() string {
	return strings.Trim(strings.ReplaceAll(s.TemplatePath, "\\", "/"), "/")
}

// ListJSONFiles lists .json template files in the active Synology folder
func (s *Synology) ListJSONFiles() ([]string, error) {
	if s.BaseURL == "" {
		return nil, fmt.Errorf("base_url Synology belum diisi")
	}
	if s.Base == "" {
		return nil, fmt.Errorf("base Synology belum diisi")
	}

	q := url.Values{}
	q.Set("base", s.Base)
	// API /directory/lists mewajibkan format "Parent_folder" atau "Parent_folder/subfolder"
	// (tanpa leading/trailing slash), jadi path config dinormalisasi saat dikirim
	if folderPath := strings.Trim(strings.TrimSuffix(strings.TrimSpace(s.TemplatePath), "/"), "/"); folderPath != "" {
		q.Set("folder_path", folderPath)
	}
	if s.ListType != "" {
		q.Set("type", s.ListType)
	}

	reqURL := strings.TrimSuffix(s.BaseURL, "/") + "/directory/lists?" + q.Encode()
	resp, err := s.httpClient().Get(reqURL)
	if err != nil {
		return nil, fmt.Errorf("gagal menghubungi Synology (directory/lists): %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, synMaxBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("gagal membaca response Synology: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("directory/lists HTTP %d: %.200s", resp.StatusCode, string(bytes.TrimSpace(body)))
	}

	names := parseSynologyList(body)
	if names == nil {
		return nil, fmt.Errorf("format response /directory/lists tidak dikenali: %.200s", string(bytes.TrimSpace(body)))
	}
	if len(names) == 0 {
		return []string{}, nil
	}
	return names, nil
}

// Download fetches a single file from the Synology folder (with TTL cache + stale fallback)
func (s *Synology) Download(folder, fileName string) ([]byte, error) {
	if s.BaseURL == "" || s.Base == "" {
		return nil, fmt.Errorf("konfigurasi Synology belum lengkap (base_url/base)")
	}

	folder = strings.Trim(strings.ReplaceAll(folder, "\\", "/"), "/")
	fileName = strings.TrimSpace(strings.ReplaceAll(fileName, "\\", "/"))
	if strings.Contains(fileName, "/") || fileName == "" {
		return nil, fmt.Errorf("nama file template tidak valid: %s", fileName)
	}
	if folder == "" {
		folder = s.remoteFolder()
	}
	if folder == "" {
		return nil, fmt.Errorf("folder remote Synology kosong (template_path belum diisi)")
	}

	var ttl time.Duration
	if s.CacheTTLSec > 0 {
		ttl = time.Duration(s.CacheTTLSec) * time.Second
	}
	key := s.cacheKey(folder, fileName)
	if ttl > 0 {
		if data, ok := synCacheGet(key, ttl); ok {
			return data, nil
		}
	}

	dirPath := encodePathSegments(folder + "/" + fileName)
	reqURL := strings.TrimSuffix(s.BaseURL, "/") + "/directory/" + dirPath + "/download?base=" + url.QueryEscape(s.Base)

	fetchErr := func() error {
		resp, err := s.httpClient().Get(reqURL)
		if err != nil {
			return fmt.Errorf("gagal menghubungi Synology (directory/download): %w", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(io.LimitReader(resp.Body, synMaxBodyBytes))
		if err != nil {
			return fmt.Errorf("gagal membaca response Synology: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("directory/download HTTP %d untuk '%s/%s'", resp.StatusCode, folder, fileName)
		}
		if len(bytes.TrimSpace(body)) == 0 {
			return fmt.Errorf("file template '%s/%s' kosong", folder, fileName)
		}
		synCachePut(key, body)
		return nil
	}()
	if fetchErr != nil {
		// Fallback: pakai cache basi bila pernah berhasil sebelumnya
		if data, ok := synCacheStaleGet(key); ok {
			return data, nil
		}
		return nil, fetchErr
	}

	data, _ := synCacheStaleGet(key)
	return data, nil
}

// Probe validates connectivity by calling directory/lists (GET only, read-only)
func (s *Synology) Probe() error {
	_, err := s.ListJSONFiles()
	return err
}

// parseSynologyList extracts .json file names from a tolerant set of possible list response shapes
func parseSynologyList(body []byte) []string {
	var v interface{}
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}

	arr := extractJSONArray(v)
	if arr == nil {
		return nil
	}

	seen := make(map[string]bool)
	var names []string
	for _, el := range arr {
		name := extractFileName(el)
		if name == "" {
			continue
		}
		if idx := strings.LastIndexAny(name, `/\`); idx >= 0 {
			name = name[idx+1:]
		}
		if !strings.HasSuffix(strings.ToLower(name), ".json") || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if names == nil {
		names = []string{}
	}
	return names
}

// extractJSONArray walks common wrapper fields (data/files/items/...) to find a JSON array
func extractJSONArray(v interface{}) []interface{} {
	switch t := v.(type) {
	case []interface{}:
		return t
	case map[string]interface{}:
		for _, key := range []string{"data", "files", "items", "list", "records", "result", "content", "contents", "entries", "directory", "folders"} {
			if child, ok := t[key]; ok {
				if arr := extractJSONArray(child); arr != nil {
					return arr
				}
			}
		}
	}
	return nil
}

// extractFileName pulls the first name-like field from a list element
func extractFileName(el interface{}) string {
	switch t := el.(type) {
	case string:
		return t
	case map[string]interface{}:
		for _, key := range []string{"name", "filename", "file", "fileName", "fileName_", "path", "title", "label", "displayName", "basename"} {
			if s, ok := t[key].(string); ok && strings.TrimSpace(s) != "" {
				return s
			}
		}
	}
	return ""
}
