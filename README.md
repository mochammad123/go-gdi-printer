# Knitto Print Service v2

Windows Native GDI Printing Service — System Tray + Native Control Panel + REST API

## Features

- **Single Port with Auto-Fallback**: Config port → OS-assigned port (bind :0) → persist to config.json
- **System Tray + Native Delphi-style GUI**: Lightweight background service with familiar Windows control panel (printer, port, test print)
- **REST API**: Print, preview, printer/config/template management
- **Template Engine**: JSON templates (v1 compatible), embedded fallback, local folder / UNC SMB / **Synology REST API (read-only)** sources
- **Per-request Template Source Override**: `template_source` + `environment` + `template_dir` di payload `/api/print` & `/api/preview`; konfigurasi NAS (base_url, base, template_path) **dibake saat build** — `go build -tags staging` (staging, indikator `[STAGING]` di tray) atau `go build` (production, tanpa indikator); tidak bisa diubah via API
- **Base64 PNG Preview API** (`POST /api/preview`): render WYSIWYG via GDI memory-DC untuk modal web/React
- **GDI Printing**: Native Windows printing, auto-height (receipt), band/table rendering, multi-table (master + detail) dengan pergeseran Y otomatis
- **A4 Multi-page**: `pagination` + `printRegion` — header/footer tiap halaman, tabel lanjut dengan header kolom berulang
- **A4 Support**: Template/payload `paper_size: "A4"` + `orientation` portrait/landscape, DEVMODE standar + auto-offset margin printer
- **PDF Fallback**: Printer tidak tersedia → otomatis ke Microsoft Print to PDF (`pdf_fallback`, `pdf_printer`, `pdf_output_dir` di `config.json`); `output_file`/`output_dir` per request; dialog Save As otomatis saat `printer_name` eksplisit PDF printer (bisa dimatikan via `ask_output_path: false`)
- **Graceful Shutdown**: SIGTERM → drain HTTP → finish print jobs → clean exit
- **Auto-Deploy**: Installs to `%LocalAppData%\Knitto\PrintService` with single-instance mutex
- **Auto-Start**: Windows boot persistence via registry

## Quick Start

```bash
# Build (console mode for development)
go build -o print-service.exe .

# Build (GUI mode - no console window)
go build -ldflags="-H=windowsgui" -o print-service.exe .

# Run
./print-service.exe
```

## Run & Build Environments

Konfigurasi NAS (`base_url`, `base`/volume, `template_path` fallback) dan
environment aktif **dibake saat build** — tidak bisa diubah via API maupun file.
`config.json` hanya menyimpan port, default printer, dan setting lokal.

### Cara run development

```bash
go build -o print-service.exe .      # build production (default)
.\print-service.exe -portable
```

> **Kenapa `-portable` dan bukan `go run .`?** `go run` menaruh exe di folder
> temp go-build (config tersimpan nyempil & hilang tiap rebuild), atau auto-deploy
> ke `%LocalAppData%\Knitto\PrintService`. Dengan `-portable`, exe di folder
> project membaca `config.json` di folder yang sama.
>
> `config.json` sekarang **minimal** (hanya field runtime): `port`,
> `default_printer`, `template_source`, `template_dir`. Konfigurasi NAS tidak
> ada di file ini — semuanya dibake saat build (lihat bawah).

### Cara build staging

```bash
go build -tags staging -o print-service-staging.exe .
```

- Environment aktif: `staging`, nilai NAS dari `config/env_staging.go`
- Tray tooltip, balloon notifikasi, context menu, dan jendela Control Panel
  berlabel **`[STAGING]`**
- Request `/api/print` dengan `environment: "production"` ditolak 400

### Cara build production (default)

```bash
go build -o print-service.exe .
# atau versi GUI tanpa console:
go build -ldflags="-H=windowsgui" -o print-service.exe .
```

- Environment aktif: `production`, nilai NAS dari `config/env_production.go`
- **Tanpa indikator apa pun** di tray/GUI
- Request dengan `environment: "staging"` ditolak 400

> Ganti nilai NAS staging/production dengan mengedit
> `config/env_staging.go` / `config/env_production.go`, lalu build ulang.
> Dua build tidak bisa jalan bersamaan di satu PC (single-instance mutex).

## Version Info exe

Kedua build (staging & production) meng-embed `resource.syso` — berisi ikon
(`assets/icon.ico`) dan metadata file version yang terlihat di Windows
klik-kanan → Properties → Details, misal:

- ProductName: GO Knitto Print Tray
- CompanyName: PT Knitto Tekstil Indonesia
- FileVersion / ProductVersion: ikut `versioninfo.json`

Naik versi aplikasi:

```bash
# 1. Ubah versi di dua tempat (harus sinkron):
#    - config/version.go              (const AppVersion) → tampil di /api/status
#    - versioninfo.json               (FileVersion & ProductVersion) → tampil di Properties exe
# 2. Regenerate resource.syso (butuh network pertama kali):
go generate .       # dir: root project (file generate.go)
# 3. Build ulang
go build -o print-service.exe .
```

Cek versi/service dari jauh: `GET /api/status` mengembalikan
`"version"` dan `"build_environment"` (`staging`/`production`).

> **Aturan `go generate`:** hanya perlu dijalankan saat versi atau ikon
> berubah (untuk memperbarui `resource.syso`). Build biasa **tidak perlu
> generate** — `resource.syso` di-commit di repo dan otomatis ter-embed
> ke semua build (prod maupun `-tags staging`). Jika `go generate` dilewatkan
> setelah mengubah `versioninfo.json`, versi di Properties exe akan tertinggal.

## CLI Flags

| Flag | Description |
|------|-------------|
| `-port <n>` | HTTP API port (0 = auto-assign) |
| `-tray <bool>` | Enable system tray (default: true) |
| `-test -template <name>` | Test print with template |
| `-info -template <name>` | Show printer/template info |
| `-printers` | List installed printers |
| `-templates` | List available templates |
| `-add-template <path>` | Copy template to service folder |
| `-open-templates` | Open template folder in Explorer |
| `-template-dir` | Show template directory path |
| `-autostart <true/false>` | Enable/disable Windows auto-start |
| `-portable` | Run in current folder (no auto-deploy) |
| `-install` | Force install to %LocalAppData% |

## API

The service exposes a local REST API on `http://localhost:8367` (falls back to an
OS-assigned port if `8367` is taken — check `port` in `GET /api/status`).

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/` (dan `/dashboard`) | Health check JSON fallback untuk API client |
| GET | `/api/status` | Service status |
| GET | `/api/printers` | List printers |
| GET | `/api/templates` | List templates |
| POST | `/api/print` | Print documents |
| POST | `/api/preview` | Render base64 PNG preview (WYSIWYG GDI) |
| POST | `/api/config/printer` | Set default printer |
| POST | `/api/config/port` | Change HTTP port |
| POST | `/api/config/autostart` | Toggle Windows auto-start |
| POST | `/api/config/template-dir` | Change template directory (mode local) |
| POST | `/api/config/template-source` | Toggle template source default: `local` / `synology` |
| POST | `/api/templates/upload` | Upload template JSON (ditolak di mode synology) |
| POST | `/api/templates/open-dir` | Open template folder / URL Synology |

> Full contract — base URL, common response envelope, request/response examples,
> and `curl`/PowerShell snippets per endpoint — is in
> [`README_API_CONTRACT.md`](README_API_CONTRACT.md).

## Template Format

JSON templates compatible with v1 (`go-gdi-printer`). See `template/` folder for examples.

## Architecture

```
print-service/
├── main.go                 # Entry, CLI, lifecycle
├── generate.go             # go:generate → resource.syso (version info + ikon exe)
├── versioninfo.json        # Metadata PE (ProductName, CompanyName, versi, IconPath)
├── resource.syso           # Generated, di-commit — otomatis ter-embed saat build
├── service.go              # Runtime wiring: HTTP + tray + live port switch
├── bundle_embed.go         # Full-bundle build (embeds template/*.json + assets)
├── bundle_nobundle.go      # External-templates build
├── config/                 # Config + port resolution
├── server/                 # HTTP server + middleware (auth hook ready)
├── printer/                # GDI print engine
├── templating/             # Template load/render + Synology REST client (read-only)
├── template/               # Template JSON data (runtime folder, NOT Go code)
├── tray/                   # System tray + native GUI
├── winapi/                 # Win32 bindings (GDI, printer, deploy, etc.)
└── shutdown/               # Graceful shutdown coordinator
```

> Note: `templating/` holds the Go source package, while `template/` holds the
> JSON template files the service reads at runtime. They are intentionally
> separate directories.

## Requirements

- Windows 10/11
- Go 1.25+ (for building)
- Printer with Windows driver installed

## License

Internal use only.
