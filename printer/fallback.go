package printer

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"print-service/config"
	"print-service/winapi"
)

// PrintResult reports what happened during a print request.
type PrintResult struct {
	PrinterUsed      string `json:"printer_used"`
	Documents        int    `json:"documents"`
	FallbackUsed     bool   `json:"fallback_used"`
	OutputPath       string `json:"output_path,omitempty"`
	RequiresUserSave bool   `json:"requires_user_save,omitempty"`
}

var unsafeFilenameChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// IsPDFPrinter reports whether a printer name looks like a virtual PDF printer.
func IsPDFPrinter(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(lower, "pdf")
}

func fallbackAllowed(req *PrintRequest, defaultValue bool) bool {
	if req == nil {
		return defaultValue
	}
	return req.GetFallbackToPDF(defaultValue)
}

// resolvePrintTarget picks the actual printer, applying PDF fallback when needed.
func resolvePrintTarget(requested string, req *PrintRequest) (target string, fallbackUsed bool, pdfPrinter string, err error) {
	cfg := config.GetConfig()
	pdfPrinter = strings.TrimSpace(cfg.PDFPrinter)
	if pdfPrinter == "" {
		pdfPrinter = config.DefaultPDFPrinter
	}
	allowFallback := fallbackAllowed(req, cfg.PDFFallback)

	target = strings.TrimSpace(requested)
	if target == "" {
		if def, defErr := winapi.GetDefaultPrinter(); defErr == nil {
			target = def
		}
	}

	fallbackToPDF := func(reason string) (string, bool, string, error) {
		if !allowFallback {
			return "", false, pdfPrinter, fmt.Errorf("printer tidak tersedia (%s); fallback PDF dinonaktifkan", reason)
		}
		if ok, pdfReason := winapi.IsPrinterAvailable(pdfPrinter); !ok {
			return "", false, pdfPrinter, fmt.Errorf("printer '%s' tidak tersedia (%s) dan PDF printer '%s' tidak bisa dipakai: %s", target, reason, pdfPrinter, pdfReason)
		}
		return pdfPrinter, true, pdfPrinter, nil
	}

	if target == "" {
		return fallbackToPDF("tidak ada printer default")
	}
	if ok, reason := winapi.IsPrinterAvailable(target); !ok {
		return fallbackToPDF(reason)
	}
	return target, false, pdfPrinter, nil
}

func defaultPDFOutputDir() string {
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, "Documents", "Knitto Print")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "pdf-output")
	}
	return "pdf-output"
}

// resolveOutputPath returns the suggested PDF output file path.
func resolveOutputPath(req *PrintRequest, templateName string) (string, error) {
	cfg := config.GetConfig()

	if req != nil {
		if file := strings.TrimSpace(req.GetOutputFile()); file != "" {
			abs, err := filepath.Abs(file)
			if err != nil {
				return "", fmt.Errorf("output_file tidak valid: %w", err)
			}
			if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
				return "", fmt.Errorf("gagal membuat folder output PDF: %w", err)
			}
			return abs, nil
		}
	}

	dir := ""
	if req != nil {
		dir = strings.TrimSpace(req.GetOutputDir())
	}
	if dir == "" {
		dir = strings.TrimSpace(cfg.PDFOutputDir)
	}
	if dir == "" {
		dir = defaultPDFOutputDir()
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("output_dir tidak valid: %w", err)
	}
	if err := os.MkdirAll(absDir, 0755); err != nil {
		return "", fmt.Errorf("gagal membuat folder output PDF: %w", err)
	}

	base := sanitizeFileBase(templateName)
	if base == "" {
		base = "print"
	}
	filename := fmt.Sprintf("%s_%s.pdf", base, time.Now().Format("20060102_150405"))
	return filepath.Join(absDir, filename), nil
}

// resolveInteractiveOutputPath resolves the PDF path, optionally asking the user via Save As.
func resolveInteractiveOutputPath(req *PrintRequest, templateName string, askDefault bool) (string, error) {
	path, err := resolveOutputPath(req, templateName)
	if err != nil {
		return "", err
	}
	ask := askDefault
	if req != nil {
		ask = req.GetAskOutputPath(askDefault)
	}
	if !ask {
		return path, nil
	}
	selected, ok := winapi.ChoosePDFSavePath(path)
	if !ok {
		return "", NewRequestError("pemilihan lokasi simpan PDF dibatalkan")
	}
	return selected, nil
}

func sanitizeFileBase(name string) string {
	trimmed := strings.TrimSpace(name)
	trimmed = strings.TrimSuffix(trimmed, filepath.Ext(trimmed))
	trimmed = unsafeFilenameChars.ReplaceAllString(trimmed, "_")
	return strings.Trim(trimmed, "._-")
}

// waitForOutputFile waits briefly for the driver to finish writing the PDF.
func waitForOutputFile(path string, timeout time.Duration) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	deadline := time.Now().Add(timeout)
	for {
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() > 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}
