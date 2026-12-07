//go:build staging

package config

// BuildEnvironment dipilih saat build:
//
//	go build -tags staging -o print-service-staging.exe .
//
// Nilai ini tidak bisa diubah via API (baked-in).
const BuildEnvironment = EnvStaging

// BakedNAS returns the NAS connection values baked into this build:
// (base_url, base/volume, template_path fallback)
// Nilai tidak dapat diubah saat runtime; perubahan nilai = build ulang binary.
func BakedNAS() (baseURL, base, templatePath string) {
	return "http://192.168.20.25:8101/", "Program_Holis", "TESTING/Inventori Website/template-cetakan"
}

// IsStagingBuild reports whether this binary was built for the staging environment
func IsStagingBuild() bool {
	return BuildEnvironment == EnvStaging
}
