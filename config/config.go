package config

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Environment names for the Synology REST API template source
const (
	EnvStaging    = "staging"
	EnvProduction = "production"
)

// SynologyProfileCfg stores one Synology REST API environment (read-only) used as template source
type SynologyProfileCfg struct {
	BaseURL      string `json:"base_url"`
	Base         string `json:"base"`
	TemplatePath string `json:"template_path"`
	ListType     string `json:"list_type,omitempty"`
	CacheTTLSec  int    `json:"cache_ttl_sec"`
}

// SynologyConfig groups the per-environment Synology profiles
type SynologyConfig struct {
	DefaultEnvironment string             `json:"default_environment"`
	Staging            SynologyProfileCfg `json:"staging"`
	Production         SynologyProfileCfg `json:"production"`
}

// AppConfig stores persistent service settings
type AppConfig struct {
	Port           int            `json:"port"`
	DefaultPrinter string         `json:"default_printer"`
	TemplateDir    string         `json:"template_dir,omitempty"`
	TemplateSource string         `json:"template_source,omitempty"`
	PDFFallback    bool           `json:"pdf_fallback"`
	PDFPrinter     string         `json:"pdf_printer,omitempty"`
	PDFOutputDir   string         `json:"pdf_output_dir,omitempty"`
	Synology       SynologyConfig `json:"synology"`
}

const DefaultPDFPrinter = "Microsoft Print to PDF"

// DefaultSynologyProfile is the pre-filled Synology (REST API) profile used out of the box
func DefaultSynologyProfile() SynologyProfileCfg {
	return SynologyProfileCfg{
		BaseURL:      "http://192.168.20.25:8101/",
		Base:         "Program_Holis",
		TemplatePath: "TESTING/Inventori Website/template-cetakan",
		ListType:     "file",
		CacheTTLSec:  60,
	}
}

// DefaultSynologyConfig pre-fills both environment profiles + the default environment
func DefaultSynologyConfig() SynologyConfig {
	def := DefaultSynologyProfile()
	return SynologyConfig{
		DefaultEnvironment: EnvProduction,
		Staging:            def,
		Production:         def,
	}
}

// ValidSynologyEnvironment reports whether env is a known environment name
func ValidSynologyEnvironment(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case EnvStaging, EnvProduction:
		return true
	}
	return false
}

// Profile returns the profile for the given environment ("" = default_environment)
func (c SynologyConfig) Profile(env string) SynologyProfileCfg {
	e := strings.ToLower(strings.TrimSpace(env))
	if e == "" {
		e = strings.ToLower(strings.TrimSpace(c.DefaultEnvironment))
	}
	if e == EnvStaging {
		return c.Staging
	}
	return c.Production
}

// IsEmpty reports whether a profile has no meaningful connection info
func (p SynologyProfileCfg) IsEmpty() bool {
	return strings.TrimSpace(p.BaseURL) == "" && strings.TrimSpace(p.Base) == ""
}

var (
	configMu   sync.RWMutex
	currentCfg AppConfig
	configPath string
)

// getConfigFilePath returns the path to config.json next to the executable
func getConfigFilePath() string {
	exePath, err := os.Executable()
	if err == nil {
		return filepath.Join(filepath.Dir(exePath), "config.json")
	}
	return "config.json"
}

// configFile menyimpan field config.json yang masih runtime-editable.
// Konfigurasi NAS (synology) dibake saat build — tidak tersimpan di file.
type configFile struct {
	Port           int    `json:"port"`
	DefaultPrinter string `json:"default_printer"`
	TemplateDir    string `json:"template_dir,omitempty"`
	TemplateSource string `json:"template_source,omitempty"`
	PDFFallback    *bool  `json:"pdf_fallback,omitempty"`
	PDFPrinter     string `json:"pdf_printer,omitempty"`
	PDFOutputDir   string `json:"pdf_output_dir,omitempty"`
}

// LoadConfig loads config from config.json or creates default if not exists
func LoadConfig(overridePort int) AppConfig {
	configMu.Lock()
	defer configMu.Unlock()

	configPath = getConfigFilePath()
	currentCfg = AppConfig{
		Port:           8367,
		DefaultPrinter: "",
		TemplateDir:    "",
		TemplateSource: "local",
		PDFFallback:    true,
		PDFPrinter:     DefaultPDFPrinter,
		PDFOutputDir:   "",
		Synology:       DefaultSynologyConfig(),
	}

	data, err := os.ReadFile(configPath)
	if err == nil {
		var loaded configFile
		if err := json.Unmarshal(data, &loaded); err == nil {
			if loaded.Port > 0 {
				currentCfg.Port = loaded.Port
			}
			currentCfg.DefaultPrinter = loaded.DefaultPrinter
			currentCfg.TemplateDir = loaded.TemplateDir

			src := strings.ToLower(strings.TrimSpace(loaded.TemplateSource))
			if src == "local" || src == "synology" {
				currentCfg.TemplateSource = src
			}

			if loaded.PDFFallback != nil {
				currentCfg.PDFFallback = *loaded.PDFFallback
			}
			if p := strings.TrimSpace(loaded.PDFPrinter); p != "" {
				currentCfg.PDFPrinter = p
			}
			currentCfg.PDFOutputDir = strings.TrimSpace(loaded.PDFOutputDir)
		}
	} else {
		// Save default config
		SaveConfigLocked(currentCfg)
	}

	normalizeSynologyConfig(&currentCfg.Synology)
	applyBuildOverrides(&currentCfg.Synology)

	if overridePort > 0 {
		currentCfg.Port = overridePort
	}

	return currentCfg
}

// applyBuildOverrides memaksa nilai NAS dari build (baked-in).
// config.json tidak lagi menjadi sumber konfigurasi NAS sama sekali.
func applyBuildOverrides(cfg *SynologyConfig) {
	cfg.DefaultEnvironment = BuildEnvironment
	baseURL, base, templatePath := BakedNAS()
	normalizeSynologyProfile(&cfg.Staging)
	normalizeSynologyProfile(&cfg.Production)
	cfg.Staging.BaseURL = baseURL
	cfg.Staging.Base = base
	cfg.Staging.TemplatePath = templatePath
	cfg.Production.BaseURL = baseURL
	cfg.Production.Base = base
	cfg.Production.TemplatePath = templatePath
}

// GetConfig returns a copy of current config
func GetConfig() AppConfig {
	configMu.RLock()
	defer configMu.RUnlock()
	return currentCfg
}

// SaveConfig updates and writes the config to config.json
func SaveConfig(cfg AppConfig) error {
	configMu.Lock()
	defer configMu.Unlock()
	return SaveConfigLocked(cfg)
}

// SaveConfigLocked writes config without acquiring lock
func SaveConfigLocked(cfg AppConfig) error {
	normalizeSynologyConfig(&cfg.Synology)
	currentCfg = cfg
	if configPath == "" {
		configPath = getConfigFilePath()
	}

	fallback := cfg.PDFFallback
	data, err := json.MarshalIndent(configFile{
		Port:           cfg.Port,
		DefaultPrinter: cfg.DefaultPrinter,
		TemplateDir:    cfg.TemplateDir,
		TemplateSource: cfg.TemplateSource,
		PDFFallback:    &fallback,
		PDFPrinter:     cfg.PDFPrinter,
		PDFOutputDir:   cfg.PDFOutputDir,
	}, "", "  ")
	if err != nil {
		return err
	}

	err = os.WriteFile(configPath, data, 0644)
	if err != nil {
		log.Printf("Gagal menulis config.json: %v\n", err)
		return err
	}
	return nil
}

// NormalizeSynologyBaseURL memastikan base_url punya scheme http:// dan trailing slash
func NormalizeSynologyBaseURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return ""
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "http://" + u
	}
	return strings.TrimRight(u, "/") + "/"
}

// normalizeSynologyConfig membersihkan config synology per profil (dipanggil saat load & save)
func normalizeSynologyConfig(cfg *SynologyConfig) {
	env := strings.ToLower(strings.TrimSpace(cfg.DefaultEnvironment))
	if !ValidSynologyEnvironment(env) {
		env = EnvProduction
	}
	cfg.DefaultEnvironment = env
	normalizeSynologyProfile(&cfg.Staging)
	normalizeSynologyProfile(&cfg.Production)
}

// normalizeSynologyProfile membersihkan field satu profil Synology
func normalizeSynologyProfile(p *SynologyProfileCfg) {
	p.BaseURL = NormalizeSynologyBaseURL(p.BaseURL)
	p.Base = strings.TrimSpace(p.Base)
	// Remote path pakai forward slash tanpa leading/trailing slash (API menolak format lain;
	// dipakai untuk folder_path lists maupun path URL download)
	p.TemplatePath = strings.Trim(strings.ReplaceAll(strings.TrimSpace(p.TemplatePath), "\\", "/"), "/")
	p.ListType = strings.TrimSpace(p.ListType)
	if p.CacheTTLSec < 0 {
		p.CacheTTLSec = 0
	}
}
