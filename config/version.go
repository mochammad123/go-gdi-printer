package config

// AppVersion adalah versi aplikasi yang ditampilkan di /api/status (dan health check).
// Jika versi dinaikkan, selaraskan juga versioninfo.json (FileDescription PE) lalu
// jalankan: go generate ./... (memperbarui resource.syso yang di-embed ke exe).
const AppVersion = "1.0.0"

// AppBuildEnvironment dipakai server untuk menampilkan environment build
// di /api/status — nilai datang dari build tag di env_staging.go/env_production.go
func AppBuildEnvironment() string {
	return BuildEnvironment
}
