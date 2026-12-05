# Knitto Print Service — API Contract

REST API reference for Knitto Print Service. This document is the source of
truth for request/response shapes; see [`README.md`](README.md) for build, CLI,
and architecture details.

## Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/` (dan `/dashboard`) | Health check JSON fallback untuk API client |
| GET | `/api/status` | Service status |
| GET | `/api/printers` | List printers |
| GET | `/api/templates` | List templates |
| POST | `/api/print` | Print documents |
| POST | `/api/preview` | Render base64 PNG preview (WYSIWYG, sama dengan engine cetak) |
| POST | `/api/config/printer` | Set default printer |
| POST | `/api/config/port` | Change HTTP port |
| POST | `/api/config/autostart` | Toggle Windows auto-start |
| POST | `/api/config/template-dir` | Change template directory (mode local saja) |
| POST | `/api/config/template-source` | Toggle template source: `local` / `synology` |
| POST | `/api/templates/upload` | Upload template JSON (ditolak saat source = synology) |
| POST | `/api/templates/open-dir` | Open template folder / URL Synology di browser |

## Base URL & Common Response

Base URL is `http://localhost:<port>` — the active port defaults to `8367`, but may
fall back to an OS-assigned port if `8367` is taken (see `port` in `/api/status`).

Every endpoint returns the same JSON envelope:

```json
{
  "success": true,
  "message": "Human readable message",
  "result": { }
}
```

On failure the HTTP status is `4xx`/`5xx`, `success` is `false`, and `result` is `null`:

```json
{ "success": false, "message": "template_name wajib diisi!", "result": null }
```

> Windows PowerShell note: use `curl.exe` (plain `curl` is aliased to `Invoke-WebRequest`).
> All examples below assume the service runs on port `8367`.

---

## GET /api/status

Current service status. No parameters.

```bash
curl.exe http://localhost:8367/api/status
```

```json
{
  "success": true,
  "message": "Print Service status",
  "result": {
    "status": "online",
    "service": "Print Service (Windows Native GDI)",
    "build_mode": "Full Bundle (Embedded Templates)",
    "version": "1.0.0",
    "build_environment": "production",
    "default_printer": "\\\\192.168.21.21\\ZDesigner GC420t (EPL)",
    "port": 8367,
    "configured_port": 8367,
    "template_dir": "C:\\Program Files\\Knitto\\PrintService\\template",
    "template_source": "local",
    "synology": {
      "default_environment": "production",
      "staging": {
        "base_url": "http://192.168.20.25:8101/",
        "base": "Program_Holis",
        "template_path": "TESTING/Inventori Website/template-cetakan",
        "cache_ttl_sec": 60
      },
      "production": {
        "base_url": "http://192.168.20.25:8101/",
        "base": "Program_Holis",
        "template_path": "imam/print-templates",
        "cache_ttl_sec": 60
      }
    },
    "templates": ["label_kain_80x30.json"],
    "autostart": true
  }
}
```

> `template_source` menentukan lokasi template **default**: `"local"` (folder disk /
> UNC) atau `"synology"` (REST API, read-only). `template_dir` adalah lokasi
> aktif sesuai sumber tersebut. Objek `synology` berisi 2 profil
> environment (`staging` / `production`) — read-only. Nilai NAS
> (`base_url`, `base`, `template_path`) **dibake saat build** via build tag:
> `go build -tags staging` (staging) atau `go build` (production) — tidak bisa
> diubah via API atau file. Service hanya menerima `environment` yang sesuai build.

---

## GET / (Health Check)

Payload sama dengan `/api/status` (plus daftar `endpoints`). Path lain yang
tidak dikenal di-respons `404` dengan JSON standar, dan `/dashboard` juga
mengembalikan JSON ini (service tidak menyediakan web dashboard HTML).

```bash
curl.exe http://localhost:8367/
```

```json
{
  "success": true,
  "message": "Print Service online",
  "result": {
    "status": "online",
    "service": "Print Service (Windows Native GDI)",
    "build_mode": "Full Bundle (Embedded Templates)",
    "default_printer": "\\\\192.168.21.21\\ZDesigner GC420t (EPL)",
    "port": 8367,
    "template_dir": "C:\\Program Files\\Knitto\\PrintService\\template",
    "templates": ["label_kain_80x30.json"],
    "autostart": true,
    "endpoints": ["GET  /", "GET  /api/status", "POST /api/print", "..."]
  }
}
```

---

## GET /api/printers

List printers installed in Windows plus the current default. No parameters.

```bash
curl.exe http://localhost:8367/api/printers
```

```json
{
  "success": true,
  "message": "Berhasil mengambil daftar printer",
  "result": {
    "default": "\\\\192.168.21.21\\ZDesigner GC420t (EPL)",
    "printers": [
      "Microsoft Print to PDF",
      "EPSON TM-T82X Receipt",
      "\\\\192.168.21.21\\ZDesigner GC420t (EPL)"
    ]
  }
}
```

---

## GET /api/templates

List `.json` template files found in the active template directory. No parameters.

```bash
curl.exe http://localhost:8367/api/templates
```

```json
{
  "success": true,
  "message": "Berhasil mengambil daftar template",
  "result": ["label_kain_80x30.json"]
}
```

---

## POST /api/print

Print one or more documents using a template.

**Body fields** (wajib salah satu: `template_name` **atau** `template_json`):

| Field | Type | Description |
|-------|------|-------------|
| `printer_name` | string | Target printer. If empty → Windows default printer. |
| `template_name` | string | Nama file template (dengan/tanpa `.json`). Mode `local`: boleh full path/UNC. Mode `synology`: nama file, boleh dengan subfolder remote (mis. `struk/cetak_struk_kasir`); path disk (drive/UNC/URL) ditolak `400`. Wajib jika `template_json` tidak dikirim. |
| `template_json` | object | **Opsional (Print Layout Designer).** Objek template lengkap (sama seperti file `.json` export designer). Jika diisi, engine memakai JSON inline dan **tidak** memuat file disk/Synology untuk body template. Boleh dikirim bersama `template_name` untuk log/nama file PDF (nama inline mengikuti field `name` di JSON bila `template_name` kosong). Inventori resmi / integrasi NAS biasanya **tanpa** field ini. |
| `template_source` | string | Override sumber template per-request: `"local"`, `"synology"`, atau dikosongkan (= mode standar dari config). Nilai lain → `400`. |
| `environment` | string | Hanya saat `template_source: "synology"`: `"staging"` / `"production"` — harus sesuai environment build service. Kosong → environment build. Profil memilih base_url/base/template_path milik service (dibake saat build; kredensial tidak bisa dioverride payload). |
| `template_dir` | string | Per-request template folder override. Mode `local`: path disk/UNC/mapped drive. Mode `synology`: subfolder remote di bawah `base` profil environment (mis. `imam/print-templates/struk`); kosong → folder default dari profil. Path disk (UNC/drive/URL) di mode synology ditolak `400`. |
| `mode` | string | `"label"` (fixed paper size) or `"receipt"` (dynamic auto-height roll). |
| `paper_size` | string | Override ukuran kertas: `"A4"` atau `"custom"` (kosong = ikut template). A4 memakai dimensi kanonik dan mengabaikan `width_mm`/`height_mm` template. |
| `orientation` | string | Hanya untuk A4: `"portrait"` / `"landscape"` (kosong = ikut template, default portrait). |
| `auto_height` | bool | Override paper height to follow content. Ignored when `mode` is set or paper is A4. |
| `auto_cut` | bool | Override auto-cut. Ignored when `mode` is `"label"`. |
| `output_file` | string | Path file PDF persis (best-effort; lihat catatan Microsoft Print to PDF). |
| `output_dir` | string | Folder output PDF; nama file dibuat otomatis `{template}_{yyyyMMdd_HHmmss}.pdf`. |
| `ask_output_path` | bool | Override dialog **Save As** untuk PDF. Default: `true` bila `printer_name` eksplisit adalah PDF printer; `false` untuk fallback PDF / printer default (tetap silent). Set `false` untuk mematikan dialog, atau `true` untuk memaksa dialog pada fallback. User membatalkan → `400`. |
| `fallback_to_pdf` | bool | Izinkan fallback otomatis ke PDF printer saat printer target tidak tersedia. Default dari `config.json` (`pdf_fallback`, default `true`). |
| `data` | array | Array of objects; each object is one document. Keys are interpolated into `{{Key}}` placeholders. |

> PascalCase aliases are also accepted for backward compatibility:
> `PrinterName`, `TemplateName` / `Template`, `TemplateDir`, `TemplateSource`, `Environment`, `Mode`, `PaperSize`, `Orientation`, `AutoHeight`, `AutoCut`, `OutputFile`, `OutputDir`, `AskOutputPath`, `FallbackToPDF`, `Data`, `TemplateJSON`.
> snake_case wins when both are provided.

**Example — draft dari Print Layout Designer (tanpa upload Synology):**

```json
{
  "template_name": "layout_draft_80x30",
  "template_json": {
    "name": "Label Draft",
    "width_mm": 80,
    "height_mm": 30,
    "elements": [
      { "id": "el_1", "type": "text", "x": 2, "y": 2, "text": "{{roll_induk}}", "fontSize": 10 }
    ]
  },
  "data": [{ "roll_induk": "IND-SAMPLE-001" }]
}
```

**Example — label template with a repeated band (`dataKey: "data"`):**

```bash
curl.exe -X POST http://localhost:8367/api/print \
  -H "Content-Type: application/json" \
  -d "{\"template_name\":\"label_kain_80x30\",\"data\":[{\"NoRoll\":\"SO202609250088\",\"nama\":\"PT KNITTO TEXTILE\",\"data\":[{\"kain\":\"COTTON COMBED 30S\",\"qty\":\"25.4\"},{\"kain\":\"RIB COMBED 30S\",\"qty\":\"1.2\"}]}]}"
```

Equivalent pretty-printed JSON body:

```json
{
  "printer_name": "\\\\192.168.21.21\\ZDesigner GC420t (EPL)",
  "template_name": "label_kain_80x30",
  "data": [
    {
      "NoRoll": "SO202609250088",
      "nama": "PT KNITTO TEXTILE",
      "data": [
        { "kain": "COTTON COMBED 30S", "qty": "25.4" },
        { "kain": "RIB COMBED 30S", "qty": "1.2" }
      ]
    }
  ]
}
```

**Example — receipt/roll mode (auto-height), folder UNC/SMB (hanya berlaku saat `template_source = local`; upload dulu template struk via `POST /api/templates/upload`, lalu cetak):**

```json
{
  "template_name": "cetak_struk_kasir",
  "template_dir": "\\\\192.168.20.2\\faisal\\template",
  "mode": "receipt",
  "data": [
    {
      "toko": "PT KNITTO TEXTIL INDONESIA",
      "nopenjualan": "KS010426003",
      "items": [
        { "identitas": "COTTON COMBED 30S - JET BLACK", "berat": "25.40 Kg", "total": "2.997.200" }
      ],
      "ppn": "662.442"
    }
  ]
}
```

**Example — Synology mode via per-request override (disarankan):**

```json
{
  "template_name": "label_barcode_aset",
  "template_source": "synology",
  "environment": "production",
  "template_dir": "",
  "data": [ { "barcode": "SO202609250088", "nama_barang": "KAIN GERING", "kode_barang": "KB-001" } ]
}
```

Aturan override `template_source` / `environment` / `template_dir`:

| Payload | Perilaku |
|---------|----------|
| `template_source: "synology"` | Force download via REST API NAS; `environment` kosong → environment build; folder = `template_dir` payload, kosong → `template_path` profil |
| `template_source: "synology"` + `environment` sesuai build | Pakai profil environment tersebut (base_url/base dibake saat build) |
| `template_source: "local"` | Force folder disk/UNC (config `template_dir` + `template_dir` payload) |
| field tidak ada | Mode standar = ikut config (`template_source` config) |
| nilai di luar whitelist | Ditolak `400` |

Kredensial NAS (`base_url`, `base`) **tidak bisa** dioverride lewat payload —
caller hanya memilih environment & folder. Nilai NAS **dibake saat build**
(`go build -tags staging` = staging, `go build` = production) dan tidak bisa
diubah via API maupun file; environment yang tidak sesuai build ditolak `400`.

Untuk contoh payload di atas, template diambil dari
`GET {base_url}directory/imam/print-templates/label_barcode_aset.json/download?base=Program_Holis`
(build production). Hasil download di-cache 60 detik; fallback cache basi →
template embedded di binary.

**Subfolder remote** (template berada di subfolder NAS): `template_name: "struk/cetak_struk_kasir"` atau `template_dir: "imam/print-templates/struk"`.

**Perilaku mode synology yang perlu diketahui oleh backend caller:**

| Aksi | Perilaku |
|------|----------|
| `/api/print`, `/api/preview` | Tanpa `template_source` → ikut config; dengan `template_source: "synology"` → download dari NAS environment ybs |
| `/api/templates` | List `.json` dari `directory/lists` di NAS (folder default profil aktif config) |
| `/api/templates/upload`, `/api/config/template-dir` | Ditolak `400` saat mode default config = synology — template dikelola manual di NAS |
| NAS tidak terjangkau saat cetak | Fallback: cache basi (≤ TTL dari config) → template embedded → error |

**Example — multiple documents in one request (3 labels):**

```json
{
  "template_name": "label_kain_80x30",
  "data": [
    { "roll_induk": "IND-0001", "roll_pecahan": "PC-0001", "nama_kain": "COTTON COMBED 30S", "warna_kain": "HITAM", "kode_verifikasi": "V-001", "kode_spk": "SPK-001" },
    { "roll_induk": "IND-0002", "roll_pecahan": "PC-0002", "nama_kain": "RIB COMBED 30S", "warna_kain": "PUTIH", "kode_verifikasi": "V-002", "kode_spk": "SPK-002" },
    { "roll_induk": "IND-0003", "roll_pecahan": "PC-0003", "nama_kain": "FLEECE", "warna_kain": "NAVY", "kode_verifikasi": "V-003", "kode_spk": "SPK-003" }
  ]
}
```

**Response:**

```json
{
  "success": true,
  "message": "Berhasil mencetak 1 dokumen menggunakan template 'label_kain_80x30' ke \\\\192.168.21.21\\ZDesigner GC420t (EPL)",
  "result": {
    "printer_used": "\\\\192.168.21.21\\ZDesigner GC420t (EPL)",
    "documents": 1,
    "fallback_used": false
  }
}
```

### A4 portrait / landscape

Template A4 cukup mendeklarasikan `paper_size` dan `orientation`:

```json
{
  "name": "Faktur A4",
  "paper_size": "A4",
  "orientation": "landscape",
  "elements": [ ... ]
}
```

Atau override per request:

```json
{
  "template_name": "faktur_a4",
  "paper_size": "A4",
  "orientation": "portrait",
  "data": [{ "no_faktur": "F001", "master": [ ... ], "detail": [ ... ] }]
}
```

- Dimensi kanonik: portrait `210x297` mm, landscape `297x210` mm.
- `auto_height` selalu nonaktif dan `mode: "receipt"` ditolak `400` untuk A4.
- Konten digeser otomatis melewati area non-printable driver (`PHYSICALOFFSET`) agar tidak terpotong margin.

### Multi-page A4 (header/footer + tabel lanjut)

Aktifkan di template dengan `pagination.enabled: true` (hanya berlaku saat `paper_size: "A4"`).
Elemen statis ditandai `printRegion`:

| `printRegion` | Perilaku |
|---------------|----------|
| `pageHeader` | Digambar ulang di setiap halaman (judul, meta formulir, dll.) |
| `pageFooter` | Digambar ulang di setiap halaman (mis. tanggal cetak); **Y tetap** |
| `firstPageOnly` | Hanya halaman pertama. Di hal. 2+, zona ini **dikompres**: tabel `flow` naik ke margin atas desain atau tepat di bawah `pageHeader` yang masih tampil |
| `lastPageOnly` | Hanya halaman terakhir; **Y relatif** setelah akhir tabel (jarak antar elemen tail mengikuti desain). Tinggi blok tail di-reserve dari `pageFooter` saat menghitung baris halaman terakhir |
| `flow` | Tabel yang dipotong antar halaman (`pagination.tableElementId`) |

```json
{
  "paper_size": "A4",
  "orientation": "landscape",
  "pagination": {
    "enabled": true,
    "repeatTableHeader": true,
    "tableElementId": "pg_items"
  },
  "elements": [
    { "id": "title", "type": "text", "printRegion": "pageHeader", "y": 6, "text": "FORMULIR" },
    { "id": "pg_items", "type": "table", "printRegion": "flow", "dataKey": "items", "y": 33 },
    { "id": "sig", "type": "text", "printRegion": "lastPageOnly", "y": 67.5, "text": "Dibuat Oleh" },
    { "id": "ftr", "type": "text", "printRegion": "pageFooter", "y": 199, "text": "Tgl Cetak: {{tgl_cetak}}" }
  ]
}
```

Baris tabel tidak dipotong di tengah halaman; header kolom (`showHeader`) dapat diulang tiap halaman lewat `repeatTableHeader` (default `true`).

**Alur vertikal (flow):**

- Halaman pertama: tabel mulai di `y` desain elemen tabel.
- Halaman lanjutan: jika tidak ada `pageHeader` berulang di atas tabel, tabel mulai di `min(y)` elemen di atas tabel di kanvas; jika ada `pageHeader` berulang, tabel mulai tepat di bawah bottom `pageHeader`.
- Halaman tengah: baris tabel mengisi hingga batas atas `pageFooter`.
- Halaman terakhir: baris tabel mengisi hingga `pageFooter` dikurangi tinggi blok `lastPageOnly` dan jarak desain ke blok itu; elemen `lastPageOnly` digambar di bawah akhir tabel plus jarak yang sama seperti di kanvas antara **bottom kotak tabel** (`y + height`) dan **Y teratas** blok `lastPageOnly` (offset antar elemen tail tetap mengikuti desain).
- Jika tinggi **semua sisa baris + tanda tangan** masih muat dalam budget halaman terakhir (`≤` footer − tail), lembar itu memakai slot baris yang sudah dikurangi tail. Jika baris muat penuh ke footer tetapi **tidak** cukup untuk tail, halaman pertama(−tengah) mengisi sampai footer; sisanya ke lembar terakhir bersama tanda tangan (tanpa mengosongkan halaman awal untuk reserve tail).

**Nomor halaman (footer/header teks):**

Pada elemen `text` (biasanya `printRegion: pageFooter`), service mengganti token berikut per lembar fisik saat pagination aktif:

| Token | Isi |
|-------|-----|
| `{{page}}` atau `{{page_number}}` | Nomor halaman (1-based) |
| `{{page_count}}` atau `{{page_total}}` | Total halaman dokumen |

Tanpa pagination / cetak satu lembar → `1` / `1`. Contoh: `"Halaman {{page}} / {{page_count}}"`.

### Multi-page A4 — master-detail (band + array nested)

Selain satu tabel flat, `pagination.tableElementId` boleh merujuk ke elemen **`band`** (`dataKey` = array induk, mis. `items`). Di dalam band wajib ada **tepat satu** tabel detail dengan `dataKey` nested (mis. `penawaran`) dan child lain (teks/garis) untuk meta per item.

| Blok | Perilaku |
|------|----------|
| Statis (`firstPageOnly`, dll.) | Sama seperti pagination tabel |
| Per item | Meta barang (child band) sekali, lalu header kolom + baris `penawaran[]` |
| Page break | Meta item **tidak** diulang saat penawaran lanjut halaman berikutnya; header kolom mengikuti `repeatTableHeader` |

```json
{
  "pagination": { "enabled": true, "tableElementId": "item_band", "repeatTableHeader": true },
  "elements": [
    { "id": "title", "type": "text", "printRegion": "firstPageOnly", "text": "FORMULIR" },
    { "id": "item_band", "type": "band", "printRegion": "flow", "dataKey": "items", "y": 26, "height": 28 },
    { "id": "meta", "type": "text", "bandId": "item_band", "text": "Nama Barang : {{nama_barang}}" },
    {
      "id": "penawaran_tbl",
      "type": "table",
      "bandId": "item_band",
      "dataKey": "penawaran",
      "columns": [{ "key": "supplier", "title": "Nama Supplier", "width": 40 }]
    }
  ]
}
```

Contoh `data` (satu dokumen):

```json
{
  "nama_pengaju": "Ando",
  "keterangan": "untuk kebutuhan kantor",
  "tgl_cetak": "12/4/2026",
  "items": [
    {
      "nama_barang": "Meja Meeting",
      "jmlbrg": "1 unit",
      "penawaran": [{ "supplier": "PT. BINMA ANUGERAH", "stok": "1 unit" }]
    }
  ]
}
```

### Multi-tabel dalam satu dokumen

Satu object `data` boleh memiliki beberapa array; hubungkan tiap array ke elemen `table` lewat `dataKey`:

```json
{
  "template_name": "faktur_a4",
  "paper_size": "A4",
  "data": [{
    "no_faktur": "F001",
    "master": [{ "kode": "C01", "nama": "PT ABC" }],
    "detail": [
      { "barang": "COTTON COMBED 30S", "qty": "10" },
      { "barang": "RIB COMBED 30S", "qty": "5" }
    ]
  }]
}
```

Tabel kedua dan elemen di bawahnya ikut bergeser saat tabel di atasnya bertambah tinggi.

### Posisi vertikal sel tabel & elemen bentuk

Kolom tabel menerima `valign` (sel data) dan `headerValign` (header kolom) dengan nilai `"top"` / `"middle"` / `"bottom"`; default `middle` bila kosong.

`cellShape` mengubah sel body menjadi kotak (`"box"`) atau lingkaran (`"circle"`) — outline saja, tanpa centang dan tanpa teks. Ukuran opsional lewat `cellShapeWidth` / `cellShapeHeight` (mm):

- keduanya kosong → otomatis mengikuti tinggi baris (dikurangi padding);
- hanya salah satu diisi → bentuk persegi sebesar nilai itu;
- keduanya diisi → persegi panjang (lingkaran jadi elips); nilai di-clamp agar tidak melebihi sel.

```json
{
  "type": "table",
  "columns": [
    { "key": "barang", "title": "Barang", "width": 50, "valign": "middle", "headerValign": "bottom" },
    { "key": "acc", "title": "ACC", "width": 20, "cellShape": "box", "cellShapeWidth": 6, "cellShapeHeight": 4, "align": "center" }
  ]
}
```

Elemen `shape` menggambar bingkai kotak atau lingkaran (`shape: "rect"` / `"circle"`, `dashed` untuk garis putus-putus):

```json
{ "id": "box", "type": "shape", "shape": "rect", "x": 10, "y": 40, "width": 40, "height": 20, "dashed": false }
```

Elemen `shape` tidak memakai data dinamis, tetapi tetap dihitung tinggi & posisinya untuk auto-height dan pergeseran tabel.

### PDF fallback (printer tidak tersedia / pilih PDF)

- Jika `printer_name` tidak terpasang, offline, error, atau tidak ada printer default → service otomatis mencetak ke `pdf_printer` (default `"Microsoft Print to PDF"`) saat `fallback_to_pdf` aktif.
- Sebutkan `"printer_name": "Microsoft Print to PDF"` untuk memilih PDF secara eksplisit.
- `output_file` / `output_dir` diteruskan sebagai hint ke driver via `DOCINFO.lpszOutput`. Pada Windows/driver yang mendukung (terbukti di mesin ini) file langsung ditulis **silent** ke path tersebut.
- Jika `printer_name` eksplisit diisi PDF printer (mis. `"Microsoft Print to PDF"`), service otomatis menampilkan dialog **Save As** sebelum mencetak. Matikan dengan `"ask_output_path": false`.
- Fallback PDF (printer target tidak tersedia) tetap **silent**; set `"ask_output_path": true` bila ingin dialog juga muncul pada fallback.
- Dialog memakai default folder/nama dari `output_dir`/`output_file` atau `pdf_output_dir`; path pilihan user dikembalikan di `output_path`.
- Dialog muncul di PC tempat service berjalan dan request `/api/print` menunggu sampai user menyimpan atau membatalkan (batal → `400`).
- Response menandai `fallback_used`, `output_path`, dan `requires_user_save` jika file belum terdeteksi setelah job selesai.

```json
{
  "success": true,
  "message": "Printer tidak tersedia; 1 dokumen dicetak via fallback PDF ke Microsoft Print to PDF",
  "result": {
    "printer_used": "Microsoft Print to PDF",
    "documents": 1,
    "fallback_used": true,
    "output_path": "C:\\Users\\IT14\\Documents\\Knitto Print\\faktur_a4_20261022_101500.pdf",
    "requires_user_save": true
  }
}
```

Pengaturan `config.json` (edit manual saat service berhenti):

```json
{
  "pdf_fallback": true,
  "pdf_printer": "Microsoft Print to PDF",
  "pdf_output_dir": "C:\\Users\\IT14\\Documents\\Knitto Print"
}
```

PowerShell equivalent:

```powershell
$body = @{
  template_name = "label_kain_80x30"
  data = @(@{ NoRoll = "SO202609250088"; kain = "COTTON COMBED 30S"; qty = "25.4" })
} | ConvertTo-Json -Depth 5

Invoke-RestMethod -Uri "http://localhost:8367/api/print" -Method Post -ContentType "application/json" -Body $body
```

---

## POST /api/preview

Render 1..N dokumen menjadi **base64 PNG data URI** (`data:image/png;base64,...`) —
WYSIWYG: memakai engine GDI memory-DC yang sama persis dengan printer fisik.
Body sama seperti `/api/print` termasuk override `template_source`,
`environment`, `template_dir`, `paper_size`, dan `orientation` (`data` optional,
default 1 dokumen kosong). Untuk A4, DPI preview dibatasi 200 agar ukuran PNG
tetap wajar. Preview A4 juga meniru inset area non-printable printer
(`PHYSICALOFFSETX/Y`) dari `printer_name` (atau printer default), sehingga
posisi konten sama dengan hasil cetak.

```bash
curl.exe -X POST http://localhost:8367/api/preview \
  -H "Content-Type: application/json" \
  -d "{\"template_name\":\"label_kain_80x30\",\"data\":[{\"roll_induk\":\"IND-0001\"}]}"
```

```json
{
  "success": true,
  "message": "Berhasil membuat preview 1 dokumen",
  "result": [
    {
      "pages": [
        "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAA..."
      ]
    }
  ]
}
```

Satu objek per item `data[]`. Template multi-page A4 mengisi `pages` dengan beberapa string (satu PNG per halaman fisik).

> Mode synology: template didownload dari NAS (cache 60s + fallback cache basi +
> embedded). Endpoint `/api/preview-window` (preview jendela native) tidak tersedia;
> gunakan `POST /api/preview` (base64 PNG).

---

## POST /api/config/printer

Set the Windows default printer and persist it to `config.json`.

```bash
curl.exe -X POST http://localhost:8367/api/config/printer \
  -H "Content-Type: application/json" \
  -d "{\"default_printer\":\"EPSON TM-T82X Receipt\"}"
```

```json
{
  "success": true,
  "message": "Default printer berhasil diubah ke: EPSON TM-T82X Receipt",
  "result": "EPSON TM-T82X Receipt"
}
```

---

## POST /api/config/port

Change the HTTP port at runtime and persist it. Must be `1024`–`65535`.
The response is sent on the old port before the listener switches.

```bash
curl.exe -X POST http://localhost:8367/api/config/port \
  -H "Content-Type: application/json" \
  -d "{\"port\":9000}"
```

```json
{
  "success": true,
  "message": "Port 9000 berhasil diterapkan dan disimpan ke config.json",
  "result": 9000
}
```

---

## POST /api/config/template-dir

Point the service at a different template folder — local path, mapped drive, or
UNC network share (Synology SMB). Send an empty string to fall back to the local
`template/` folder next to the executable. **Mode local saja** — saat
`template_source = synology` endpoint ini menolak dengan `400`
(template dikelola di NAS).

```bash
curl.exe -X POST http://localhost:8367/api/config/template-dir \
  -H "Content-Type: application/json" \
  -d "{\"template_dir\":\"\\\\\\\\192.168.20.2\\\\faisal\\\\template\"}"
```

```json
{
  "success": true,
  "message": "Lokasi folder template berhasil disimpan ke config.json",
  "result": {
    "template_dir": "\\\\192.168.20.2\\faisal\\template",
    "active_dir": "\\\\192.168.20.2\\faisal\\template"
  }
}
```

---

## POST /api/config/template-source

Toggle lokasi template aktif dan simpan ke `config.json` (berlaku tanpa restart):

- `"local"` — folder disk (`template_dir` / `template/` + embedded fallback)
- `"synology"` — REST API Synology **read-only** (`lists` + `download` saja), cache TTL 60s, fallback cache basi & embedded. `POST /api/templates/upload` dan `POST /api/config/template-dir` otomatis dinonaktifkan/ditolak.

```bash
curl.exe -X POST http://localhost:8367/api/config/template-source \
  -H "Content-Type: application/json" \
  -d "{\"source\":\"synology\"}"
```

```json
{
  "success": true,
  "message": "Template source diubah ke synology (REST API, read-only)",
  "result": {
    "template_source": "synology",
    "template_dir": "imam/print-templates"
  }
}
```

---

## Konfigurasi Synology (baked saat build)

Endpoint pengaturan Synology via API (dulu `POST /api/config/synology`)
**sudah dihapus**. Nilai NAS (`base_url`, `base`/volume, `template_path`
fallback) dan environment aktif **dibake saat build** lewat build tag:

```bash
go build -tags staging -o print-service-staging.exe .   # staging (tray & GUI berlabel [STAGING])
go build -o print-service.exe .                          # production (deploy default, tanpa indikator)
```

Request `/api/print` dengan `environment` yang tidak sesuai build ditolak `400`.
Untuk melihat nilai aktif, panggil `GET /api/status` (read-only).

Mapping endpoint Synology yang dipakai service (encode per segmen path):

| Operasi | Endpoint |
|---------|----------|
| List `.json` | `GET {base_url}directory/lists?type=file&folder_path={template_path}&base={base}` |
| Download template | `GET {base_url}directory/{folder}/{file}.json/download?base={base}` |

`folder_path` dikirim tanpa leading/trailing slash (API menolak leading slash),
di-normalisasi otomatis dari `template_path` config; path URL download
menghapus slash di ujung segmen. Tidak ada operasi tulis — file
template dikelola manual di NAS.

### Administrator control (tray tidak bisa mengatur ini)

User komputer **tidak** bisa mengatur sumber template lewat tray (GroupBox
template source tidak ada di Control Panel). Nilai NAS & environment
**dibake saat build** (`-tags staging` = staging, default = production) dan
tidak bisa diubah saat runtime. Endpoint yang masih bisa diubah admin:
`config.json` (port/default_printer/template_source/template_dir, edit manual
saat service stop) atau `POST /api/config/template-source` (toggle
local ↔ synology). Tray hanya memakai hasilnya untuk cetak.

---

## POST /api/templates/upload

Upload a new template `.json` (multipart form-data, field name `template_file`,
max 10 MB). The file is written to the active template folder. **Mode local
saja** — saat `template_source = synology` ditolak `400` (template dikelola
manual di NAS).

```bash
curl.exe -X POST http://localhost:8367/api/templates/upload \
  -F "template_file=@C:\path\label_baru.json"
```

```json
{
  "success": true,
  "message": "Template 'label_baru.json' berhasil diunggah ke folder template",
  "result": {
    "filename": "label_baru.json",
    "path": "C:\\Program Files\\Knitto\\PrintService\\template\\label_baru.json"
  }
}
```

---

## POST /api/templates/open-dir

Open the active template location — Windows Explorer untuk folder lokal, atau
browser ke `base_url` saat mode synology. No body.

```bash
curl.exe -X POST http://localhost:8367/api/templates/open-dir
```

```json
{
  "success": true,
  "message": "Berhasil membuka folder template di Explorer",
  "result": "C:\\Program Files\\Knitto\\PrintService\\template"
}
```
