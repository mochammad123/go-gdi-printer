package templating

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"print-service/config"
)

const testTemplateJSON = `{"name":"Test Template","width_mm":80,"height_mm":30,"elements":[{"id":"e1","type":"text","x":1,"y":1,"text":"hi","fontSize":10,"bold":true,"width":10,"height":5}]}`

func synTestServer(t *testing.T, hits *atomic.Int64) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/directory/lists", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Query().Get("base") != "Public_Holis" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := r.URL.Query().Get("folder_path"); got != "imam/print-templates" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprintf(w, "folder_path=%q", got)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"name":"a.json"},{"name":"skip.txt"},{"filename":"c.json"}]}`)
	})
	mux.HandleFunc("/directory/imam/print-templates/a.json/download", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Query().Get("base") != "Public_Holis" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := r.Header.Get("Authorization"); got != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, testTemplateJSON)
	})
	mux.HandleFunc("/directory/other/folder/b.json/download", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, `{"name":"B","width_mm":40,"height_mm":20,"elements":[]}`)
	})
	return httptest.NewServer(mux)
}

func saveTestConfig(t *testing.T, mutate func(cfg *config.AppConfig)) {
	t.Helper()
	orig := config.GetConfig()
	t.Cleanup(func() { _ = config.SaveConfig(orig) })
	cfg := orig
	mutate(&cfg)
	_ = config.SaveConfig(cfg)
}

func TestSynologyListJSONFiles(t *testing.T) {
	var hits atomic.Int64
	srv := synTestServer(t, &hits)
	defer srv.Close()

	syn := NewSynology(config.SynologyProfileCfg{
		BaseURL:      srv.URL,
		Base:         "Public_Holis",
		TemplatePath: "/imam/print-templates",
		ListType:     "file",
	})

	names, err := syn.ListJSONFiles()
	if err != nil {
		t.Fatalf("ListJSONFiles error: %v", err)
	}
	if len(names) != 2 || names[0] != "a.json" || names[1] != "c.json" {
		t.Fatalf("unexpected names: %v", names)
	}
}

func TestSynologyListUnknownFormat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"weird":{"keys":true}}`)
	}))
	defer srv.Close()

	syn := NewSynology(config.SynologyProfileCfg{BaseURL: srv.URL, Base: "b", TemplatePath: "/f"})
	if _, err := syn.ListJSONFiles(); err == nil || !strings.Contains(err.Error(), "tidak dikenali") {
		t.Fatalf("expected unknown format error, got: %v", err)
	}
}

func TestSynologyDownloadCacheAndStaleFallback(t *testing.T) {
	ClearSynologyCache()
	defer ClearSynologyCache()

	var hits atomic.Int64
	srv := synTestServer(t, &hits)
	defer srv.Close()

	syn := NewSynology(config.SynologyProfileCfg{BaseURL: srv.URL, Base: "Public_Holis", TemplatePath: "/imam/print-templates", CacheTTLSec: 0})

	data, err := syn.Download("/imam/print-templates", "a.json")
	if err != nil {
		t.Fatalf("Download error: %v", err)
	}
	if string(data) != testTemplateJSON {
		t.Fatalf("unexpected body: %s", data)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 hit, got %d", hits.Load())
	}

	// Server mati → harus pakai cache basi
	srv.Close()
	data2, err := syn.Download("/imam/print-templates", "a.json")
	if err != nil {
		t.Fatalf("stale fallback error: %v", err)
	}
	if string(data2) != testTemplateJSON {
		t.Fatalf("stale fallback body mismatch: %s", data2)
	}
}

func TestSynologyDownloadFreshCache(t *testing.T) {
	ClearSynologyCache()
	defer ClearSynologyCache()

	var hits atomic.Int64
	srv := synTestServer(t, &hits)
	defer srv.Close()

	syn := NewSynology(config.SynologyProfileCfg{BaseURL: srv.URL, Base: "Public_Holis", TemplatePath: "/imam/print-templates", CacheTTLSec: 60})

	if _, err := syn.Download("/imam/print-templates", "a.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := syn.Download("/imam/print-templates", "a.json"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 {
		t.Fatalf("cache hit tidak bekerja: hits=%d", hits.Load())
	}
}

func TestSynologyDownloadNotFoundNoCache(t *testing.T) {
	ClearSynologyCache()
	defer ClearSynologyCache()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	syn := NewSynology(config.SynologyProfileCfg{BaseURL: srv.URL, Base: "b", TemplatePath: "/f"})
	if _, err := syn.Download("/f", "missing.json"); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("expected 404 error, got: %v", err)
	}
}

// setSynTestProfile mengisi profil Synology per environment untuk test
func setSynTestProfile(cfg *config.AppConfig, env, baseURL, base, tplPath string) {
	p := config.SynologyProfileCfg{BaseURL: baseURL, Base: base, TemplatePath: tplPath}
	if env == config.EnvStaging {
		cfg.Synology.Staging = p
	} else {
		cfg.Synology.Production = p
	}
}

func TestLoadTemplateWithDirRemote(t *testing.T) {
	ClearSynologyCache()
	defer ClearSynologyCache()

	var hits atomic.Int64
	srv := synTestServer(t, &hits)
	defer srv.Close()

	saveTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "synology"
		setSynTestProfile(cfg, config.EnvProduction, srv.URL, "Public_Holis", "/imam/print-templates")
	})

	if !RemoteActive() {
		t.Fatal("RemoteActive harus true")
	}
	if got := GetTemplateDir(); got != "imam/print-templates" {
		t.Fatalf("GetTemplateDir remote = %q", got)
	}

	tpl, err := LoadTemplateWithDir("a.json", "")
	if err != nil {
		t.Fatalf("LoadTemplateWithDir error: %v", err)
	}
	if tpl.Name != "Test Template" || tpl.WidthMm != 80 {
		t.Fatalf("unexpected tpl: %+v", tpl)
	}

	// Subfolder override via template_dir
	tpl2, err := LoadTemplateWithDir("b.json", "/other/folder")
	if err != nil {
		t.Fatalf("subfolder override error: %v", err)
	}
	if tpl2.Name != "B" {
		t.Fatalf("unexpectedTpl2: %+v", tpl2)
	}
}

func TestLoadTemplateRemoteInvalidDir(t *testing.T) {
	var hits atomic.Int64
	srv := synTestServer(t, &hits)
	defer srv.Close()

	saveTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "synology"
		setSynTestProfile(cfg, config.EnvProduction, srv.URL, "Public_Holis", "imam/print-templates")
	})

	if _, err := LoadTemplateWithDir("a.json", `\\192.168.20.25\share`); err == nil || !strings.Contains(err.Error(), "subfolder remote") {
		t.Fatalf("expected UNC rejection, got: %v", err)
	}
	if _, err := LoadTemplateWithDir("a.json", "C:\\tmp"); err == nil || !strings.Contains(err.Error(), "subfolder remote") {
		t.Fatalf("expected drive path rejection, got: %v", err)
	}
	// template_name ber-path disk juga ditolak
	if _, err := LoadTemplateWithDir(`C:\tmp\a.json`, ""); err == nil || !strings.Contains(err.Error(), "subfolder remote") {
		t.Fatalf("expected drive path rejection in template_name, got: %v", err)
	}
}

func TestAddTemplateFileRejectedRemote(t *testing.T) {
	saveTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "synology"
		setSynTestProfile(cfg, config.EnvProduction, "http://192.168.20.25:8101/", "Public_Holis", "")
	})

	_, err := AddTemplateFile("C:\\doesnotmatter.json")
	if err == nil || !strings.Contains(err.Error(), "dikelola manual") {
		t.Fatalf("expected manual-managed rejection, got: %v", err)
	}
}

func TestResolveSourceSpec(t *testing.T) {
	saveTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
	})

	// Source kosong → mode standar dari config (local)
	spec, err := ResolveSourceSpec("", "", "")
	if err != nil {
		t.Fatalf("empty source error: %v", err)
	}
	if spec.Kind != "local" {
		t.Fatalf("expected local default, got %+v", spec)
	}

	// Source synology + env kosong → environment build (dikunci)
	spec2, err := ResolveSourceSpec("synology", "", "")
	if err != nil {
		t.Fatalf("synology default env error: %v", err)
	}
	if spec2.Kind != "synology" || spec2.Env != config.BuildEnvironment {
		t.Fatalf("expected synology/%s, got %+v", config.BuildEnvironment, spec2)
	}

	// Source synology + env = environment build (dikunci, tetap lolos)
	spec3, err := ResolveSourceSpec("SYNOLOGY", strings.ToUpper(config.BuildEnvironment), "x/y")
	if err != nil {
		t.Fatalf("synology build env error: %v", err)
	}
	if spec3.Env != config.BuildEnvironment || spec3.Dir != "x/y" {
		t.Fatalf("unexpected spec3: %+v", spec3)
	}

	// Source tidak dikenal → error
	if _, err := ResolveSourceSpec("smb", "", ""); err == nil {
		t.Fatal("expected error for unknown source")
	}
	// Env tidak dikenal → error
	if _, err := ResolveSourceSpec("synology", "dev", ""); err == nil {
		t.Fatal("expected error for unknown environment")
	}
	// Env lain (bukan environment build) → error karena dikunci saat build
	otherEnv := config.EnvStaging
	if config.IsStagingBuild() {
		otherEnv = config.EnvProduction
	}
	if _, err := ResolveSourceSpec("synology", otherEnv, ""); err == nil {
		t.Fatalf("expected error for locked environment '%s'", otherEnv)
	}
}

func TestLoadTemplateWithSourceOverride(t *testing.T) {
	ClearSynologyCache()
	defer ClearSynologyCache()

	var hitsA, hitsB atomic.Int64
	srvA := synTestServer(t, &hitsA) // produksi
	defer srvA.Close()
	srvB := synTestServer(t, &hitsB) // staging
	defer srvB.Close()

	// Mode default = local, tapi payload override ke synology
	saveTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
		cfg.Synology.DefaultEnvironment = config.BuildEnvironment
		setSynTestProfile(cfg, config.EnvProduction, srvA.URL, "Public_Holis", "imam/print-templates")
		setSynTestProfile(cfg, config.EnvStaging, srvB.URL, "Public_Holis", "imam/print-templates")
	})

	// Server yang dipakai defaultEnv harus sesuai environment build (dikunci)
	var envHits *atomic.Int64
	if config.BuildEnvironment == config.EnvProduction {
		envHits = &hitsA
	} else {
		envHits = &hitsB
	}

	tpl, err := LoadTemplateWithSource("a.json", "synology", "", "")
	if err != nil {
		t.Fatalf("override synology error: %v", err)
	}
	if tpl.WidthMm != 80 {
		t.Fatalf("unexpected tpl: %+v", tpl)
	}
	if envHits.Load() != 1 {
		t.Fatalf("expected build-env server hit (%s), got=%d", config.BuildEnvironment, envHits.Load())
	}

	// environment eksplisit = environment build → tetap server build env
	envName := strings.ToUpper(config.BuildEnvironment)
	tpl2, err := LoadTemplateWithSource("a.json", "synology", envName, "")
	if err != nil {
		t.Fatalf("override build env (%s) error: %v", envName, err)
	}
	if tpl2.WidthMm != 80 {
		t.Fatalf("unexpected staging tpl: %+v", tpl2)
	}
	if envHits.Load() != 2 {
		t.Fatalf("cache harus tetap hit server env build: %d", envHits.Load())
	}

	// Environment lain (bukan environment build) → ditolak, tidak menyentuh NAS sama sekali
	otherEnv := config.EnvStaging
	otherHits := &hitsB
	if config.IsStagingBuild() {
		otherEnv = config.EnvProduction
		otherHits = &hitsA
	}
	beforeHit := otherHits.Load()
	if _, err := LoadTemplateWithSource("a.json", "synology", otherEnv, ""); err == nil {
		t.Fatalf("expected env '%s' ditolak oleh lock build", otherEnv)
	}
	if otherHits.Load() != beforeHit {
		t.Fatalf("request lintas environment tidak boleh menyentuh NAS")
	}

	// Source local dipaksa saat config synology
	saveTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "synology"
	})
	tpl3, err := LoadTemplateWithSource("label_kain_80x30", "local", "", "")
	if err != nil {
		t.Fatalf("override local error: %v", err)
	}
	if tpl3.WidthMm <= 0 || tpl3.HeightMm <= 0 {
		t.Fatalf("unexpected local tpl: %+v", tpl3)
	}
}

func TestConfigNormalizeSynologyBaseURL(t *testing.T) {
	cases := map[string]string{
		"":                          "",
		"192.168.20.25:8101":        "http://192.168.20.25:8101/",
		"http://192.168.20.25:8101": "http://192.168.20.25:8101/",
		" https://host/api ":        "https://host/api/",
	}
	for in, want := range cases {
		if got := config.NormalizeSynologyBaseURL(in); got != want {
			t.Errorf("NormalizeSynologyBaseURL(%q) = %q, want %q", in, got, want)
		}
	}
}
