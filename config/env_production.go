//go:build !staging

package config

// Default build = production:
//
//	go build -o print-service.exe .
//
// Nilai ini tidak bisa diubah via API (baked-in).
const BuildEnvironment = EnvProduction

// BakedNAS returns the NAS connection values baked into this build:
// (base_url, base/volume, template_path fallback)
// Sementara: base_url & volume sama dengan staging; ganti saat NAS production final.
func BakedNAS() (baseURL, base, templatePath string) {
	return "http://192.168.20.25:8101/", "Program_Holis", "imam/print-templates"
}

// IsStagingBuild reports whether this binary was built for the staging environment
func IsStagingBuild() bool {
	return BuildEnvironment == EnvStaging
}
