package config

import "testing"

func TestDefaultSynologyConfig(t *testing.T) {
	cfg := DefaultSynologyConfig()
	if cfg.DefaultEnvironment != EnvProduction {
		t.Fatalf("default_environment = %q", cfg.DefaultEnvironment)
	}
	if cfg.Profile("") != cfg.Production {
		t.Fatal("Profile(\"\") harus kembali ke profil production")
	}
	if cfg.Profile(EnvStaging) != cfg.Staging {
		t.Fatal("Profile(staging) harus kembali ke profil staging")
	}
	if !ValidSynologyEnvironment("STAGING ") || !ValidSynologyEnvironment("production") {
		t.Fatal("ValidSynologyEnvironment case-insensitive")
	}
	if ValidSynologyEnvironment("dev") || ValidSynologyEnvironment("") {
		t.Fatal("env lain harus invalid")
	}
}

func TestNormalizeSynologyConfig(t *testing.T) {
	cfg := DefaultSynologyConfig()
	cfg.DefaultEnvironment = "dev"
	cfg.Staging.BaseURL = "192.168.20.25:8101"
	cfg.Staging.TemplatePath = "/imam/print-templates/"
	normalizeSynologyConfig(&cfg)

	if cfg.DefaultEnvironment != EnvProduction {
		t.Fatalf("env invalid harus kembali ke production, got %q", cfg.DefaultEnvironment)
	}
	if cfg.Staging.BaseURL != "http://192.168.20.25:8101/" || cfg.Staging.TemplatePath != "imam/print-templates" {
		t.Fatalf("normalisasi profil salah: %+v", cfg.Staging)
	}
}

// Konfigurasi NAS kini dibake saat build (env_staging.go/env_production.go) —
// kode & test migrasi legacy flat dihapus.
