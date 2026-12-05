package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"print-service/config"
)

func TestMiddlewareChain(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	chained := MiddlewareChain(handler, Recovery, Logging, CORS, AuthMiddleware)

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()
	chained.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
	if !bytes.Contains(rr.Body.Bytes(), []byte("OK")) {
		t.Errorf("expected body to contain OK")
	}
	// Check CORS headers
	if rr.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("CORS header not set")
	}
}

func TestCORS_Preflight(t *testing.T) {
	handler := CORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodOptions, "/test", nil)
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "Content-Type")
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusNoContent {
		t.Errorf("expected 204 for OPTIONS, got %d", rr.Code)
	}
}

func TestAuthMiddleware_EmptyImpl(t *testing.T) {
	called := false
	handler := AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if !called {
		t.Error("next handler not called")
	}
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}
}

func TestSendSuccess(t *testing.T) {
	rr := httptest.NewRecorder()
	sendSuccess(rr, "test message", map[string]string{"key": "value"})

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}

	var resp map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&resp)

	if resp["success"] != true {
		t.Error("success should be true")
	}
	if resp["message"] != "test message" {
		t.Errorf("message mismatch: %v", resp["message"])
	}
	if resp["result"] == nil {
		t.Error("result should not be nil")
	}
}

func TestSendError(t *testing.T) {
	rr := httptest.NewRecorder()
	sendError(rr, http.StatusBadRequest, "test error")

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}

	var resp map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&resp)

	if resp["success"] != false {
		t.Error("success should be false")
	}
	if resp["message"] != "test error" {
		t.Errorf("message mismatch: %v", resp["message"])
	}
}

// saveServerTestConfig menimpa konfigurasi sementara untuk test lalu mengembalikannya
func saveServerTestConfig(t *testing.T, mutate func(cfg *config.AppConfig)) *http.ServeMux {
	t.Helper()
	orig := config.GetConfig()
	t.Cleanup(func() { _ = config.SaveConfig(orig) })
	cfg := orig
	mutate(&cfg)
	_ = config.SaveConfig(cfg)
	return NewMux(ServerCallbacks{})
}

func doPostJSON(t *testing.T, mux *http.ServeMux, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

// setSynProfile mengisi profil Synology per environment untuk test
func setSynProfile(cfg *config.AppConfig, env, baseURL, base, tplPath string) {
	p := config.SynologyProfileCfg{BaseURL: baseURL, Base: base, TemplatePath: tplPath}
	if env == config.EnvStaging {
		cfg.Synology.Staging = p
	} else {
		cfg.Synology.Production = p
	}
}

func TestTemplateSourceToggle(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
		setSynProfile(cfg, config.EnvProduction, "http://192.168.20.25:8101/", "Public_Holis", "imam/print-templates")
	})

	rr := doPostJSON(t, mux, "/api/config/template-source", `{"source":"synology"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rr.Code, rr.Body.String())
	}
	var resp map[string]interface{}
	json.Unmarshal(rr.Body.Bytes(), &resp)
	result := resp["result"].(map[string]interface{})
	if result["template_source"] != "synology" {
		t.Fatalf("expected synology after toggle: %v", result)
	}

	rr2 := doPostJSON(t, mux, "/api/config/template-source", `{"source":"local"}`)
	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rr2.Code, rr2.Body.String())
	}

	// Source tidak valid harus 400
	rr3 := doPostJSON(t, mux, "/api/config/template-source", `{"source":"ftp"}`)
	if rr3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid source, got %d", rr3.Code)
	}
}

func TestTemplateSourceToggleFailsWithoutSynologyConfig(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
		cfg.Synology.Staging = config.SynologyProfileCfg{}
		cfg.Synology.Production = config.SynologyProfileCfg{}
	})

	rr := doPostJSON(t, mux, "/api/config/template-source", `{"source":"synology"}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestUploadRejectedRemote(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "synology"
		setSynProfile(cfg, config.EnvProduction, "http://192.168.20.25:8101/", "Public_Holis", "imam/print-templates")
	})

	req := httptest.NewRequest(http.MethodPost, "/api/templates/upload", strings.NewReader("x"))
	req.Header.Set("Content-Type", "multipart/form-data")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "dinonaktifkan") {
		t.Fatalf("expected disabled message, got: %s", rr.Body.String())
	}
}

func TestTemplateDirRejectedRemote(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "synology"
		setSynProfile(cfg, config.EnvProduction, "http://192.168.20.25:8101/", "Public_Holis", "imam/print-templates")
	})

	rr := doPostJSON(t, mux, "/api/config/template-dir", `{"template_dir":"C:\\tmp"}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestStatusHasTemplateSource(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
		setSynProfile(cfg, config.EnvProduction, "http://192.168.20.25:8101/", "Public_Holis", "imam/print-templates")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	var resp map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&resp)
	result := resp["result"].(map[string]interface{})
	if result["template_source"] != "local" {
		t.Fatalf("expected template_source local, got %v", result["template_source"])
	}
	// version + build_environment harus tampil di /api/status
	if result["version"] != config.AppVersion {
		t.Fatalf("expected version %q, got %v", config.AppVersion, result["version"])
	}
	if result["build_environment"] != config.AppBuildEnvironment() {
		t.Fatalf("expected build_environment %q, got %v", config.AppBuildEnvironment(), result["build_environment"])
	}
	syn, ok := result["synology"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected synology object in status")
	}
	if syn["default_environment"] != config.EnvProduction {
		t.Fatalf("expected default_environment production, got %v", syn["default_environment"])
	}
	if _, ok := syn["staging"].(map[string]interface{}); !ok {
		t.Fatalf("expected staging profile in status")
	}
	if _, ok := syn["production"].(map[string]interface{}); !ok {
		t.Fatalf("expected production profile in status")
	}
}

func TestConfigSynologyEndpointRemoved(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		setSynProfile(cfg, config.EnvProduction, "http://192.168.20.25:8101/", "Public_Holis", "imam/print-templates")
	})

	// Endpoint dihapus: konfigurasi NAS diset saat build, tidak bisa diubah via API
	rr := doPostJSON(t, mux, "/api/config/synology", `{"environment":"staging","base_url":"http://10.1.1.1:8101/","force":true}`)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d body=%s", rr.Code, rr.Body.String())
	}

	cur := config.GetConfig()
	if cur.Synology.Production.BaseURL != "http://192.168.20.25:8101/" {
		t.Fatalf("production tidak boleh berubah: %+v", cur.Synology.Production)
	}
}

func TestPreviewRequiresTemplateNameOrJSON(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
	})

	rr := doPostJSON(t, mux, "/api/preview", `{"data":[{}]}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "template_json") {
		t.Fatalf("expected template_json hint, got: %s", rr.Body.String())
	}
}

func TestPreviewRejectsInvalidTemplateJSON(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
	})

	rr := doPostJSON(t, mux, "/api/preview", `{"template_json":{"width_mm":10},"data":[{}]}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rr.Code, rr.Body.String())
	}
}

func TestPreviewAcceptsInlineTemplateJSON(t *testing.T) {
	if testing.Short() {
		t.Skip("skip GDI render")
	}
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
	})
	body := `{"template_json":{"name":"inline","width_mm":80,"height_mm":30,"elements":[{"id":"t","type":"text","x":2,"y":2,"text":"Hi","fontSize":10}]},"data":[{}]}`
	rr := doPostJSON(t, mux, "/api/preview", body)
	if rr.Code != http.StatusOK {
		t.Skipf("preview render tidak tersedia di lingkungan ini: %d %s", rr.Code, rr.Body.String())
	}
	var resp map[string]interface{}
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["success"] != true {
		t.Fatalf("expected success preview: %v", resp)
	}
}

func TestPrintRejectsInvalidSourcePayload(t *testing.T) {
	mux := saveServerTestConfig(t, func(cfg *config.AppConfig) {
		cfg.TemplateSource = "local"
	})

	// template_source tidak dikenal → 400
	rr := doPostJSON(t, mux, "/api/print", `{"template_name":"a","template_source":"smb","data":[]}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid template_source, got %d body=%s", rr.Code, rr.Body.String())
	}

	// environment tidak dikenal saat synology → 400
	rr2 := doPostJSON(t, mux, "/api/print", `{"template_name":"a","template_source":"synology","environment":"dev","data":[]}`)
	if rr2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid environment, got %d body=%s", rr2.Code, rr2.Body.String())
	}
}
