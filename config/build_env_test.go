package config

import "testing"

// applyBuildOverrides memaksa DefaultEnvironment + BaseURL/Base NAS dari nilai baked build —
// apa pun yang ada di config.json harus ditimpa
func TestApplyBuildOverrides(t *testing.T) {
	cfg := DefaultSynologyConfig()
	cfg.DefaultEnvironment = EnvStaging
	cfg.Staging.BaseURL = "http://10.1.1.9:8101/"
	cfg.Staging.Base = "Other_Volume"
	cfg.Production.BaseURL = "http://10.1.1.9:8101/"
	cfg.Production.Base = "Other_Volume"

	applyBuildOverrides(&cfg)

	if cfg.DefaultEnvironment != BuildEnvironment {
		t.Fatalf("default_environment harus = environment build (%q), got %q", BuildEnvironment, cfg.DefaultEnvironment)
	}

	baseURL, base, templatePath := BakedNAS()
	for name, p := range map[string]SynologyProfileCfg{"staging": cfg.Staging, "production": cfg.Production} {
		if p.BaseURL != baseURL {
			t.Fatalf("%s base_url harus baked (%q), got %q", name, baseURL, p.BaseURL)
		}
		if p.Base != base {
			t.Fatalf("%s base harus baked (%q), got %q", name, base, p.Base)
		}
		if p.TemplatePath != templatePath {
			t.Fatalf("%s template_path harus baked (%q), got %q", name, templatePath, p.TemplatePath)
		}
	}
}

// IsStagingBuild harus konsisten dengan BuildEnvironment
func TestIsStagingBuild(t *testing.T) {
	expected := BuildEnvironment == EnvStaging
	if IsStagingBuild() != expected {
		t.Fatalf("IsStagingBuild=%v tidak cocok dengan BuildEnvironment=%q", IsStagingBuild(), BuildEnvironment)
	}
}
