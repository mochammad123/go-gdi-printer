package printer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"print-service/config"
	"print-service/templating"
	"print-service/winapi"
)

// DocumentData holds key-value pairs for dynamic variable interpolation
type DocumentData = templating.DocumentData

// PrintRequest defines the API payload for /api/print and /api/preview
type PrintRequest struct {
	// Format snake_case (Konsisten & Utama)
	PrinterNameSnake    string         `json:"printer_name,omitempty"`
	TemplateNameSnake   string         `json:"template_name,omitempty"`
	TemplateDirSnake    string         `json:"template_dir,omitempty"`
	TemplateSourceSnake string         `json:"template_source,omitempty"` // "local"|"synology"|""
	EnvironmentSnake    string         `json:"environment,omitempty"`     // "staging"|"production" (synology saja)
	ModeSnake           string         `json:"mode,omitempty"`            // "label" (fixed size) atau "receipt" (dynamic auto_height)
	PaperSizeSnake      string         `json:"paper_size,omitempty"`      // "A4" / "custom" (override template)
	OrientationSnake    string         `json:"orientation,omitempty"`     // "portrait" / "landscape" (A4)
	AutoHeightSnake     *bool          `json:"auto_height,omitempty"`
	AutoCutSnake        *bool          `json:"auto_cut,omitempty"`
	OutputFileSnake     string         `json:"output_file,omitempty"`
	OutputDirSnake      string         `json:"output_dir,omitempty"`
	AskOutputPathSnake  *bool          `json:"ask_output_path,omitempty"`
	FallbackToPDFSnake  *bool          `json:"fallback_to_pdf,omitempty"`
	DataSnake           []DocumentData `json:"data,omitempty"`
	TemplateJSONSnake   json.RawMessage `json:"template_json,omitempty"`

	// Backward compatibility: PascalCase
	PrinterName    string         `json:"PrinterName,omitempty"`
	TemplateName   string         `json:"TemplateName,omitempty"`
	Template       string         `json:"Template,omitempty"`
	TemplateDir    string         `json:"TemplateDir,omitempty"`
	TemplateSource string         `json:"TemplateSource,omitempty"`
	Environment    string         `json:"Environment,omitempty"`
	Mode           string         `json:"Mode,omitempty"`
	PaperSize      string         `json:"PaperSize,omitempty"`
	Orientation    string         `json:"Orientation,omitempty"`
	AutoHeight     *bool          `json:"AutoHeight,omitempty"`
	AutoCut        *bool          `json:"AutoCut,omitempty"`
	OutputFile     string         `json:"OutputFile,omitempty"`
	OutputDir      string         `json:"OutputDir,omitempty"`
	AskOutputPath  *bool          `json:"AskOutputPath,omitempty"`
	FallbackToPDF  *bool          `json:"FallbackToPDF,omitempty"`
	Data           []DocumentData `json:"Data,omitempty"`
	TemplateJSON   json.RawMessage `json:"TemplateJSON,omitempty"`
}

// RequestError marks invalid caller input (mapped to HTTP 400 by the server).
type RequestError struct {
	Message string
}

func (e *RequestError) Error() string {
	return e.Message
}

// NewRequestError builds an invalid-request error.
func NewRequestError(format string, args ...interface{}) error {
	return &RequestError{Message: fmt.Sprintf(format, args...)}
}

// GetPrinterName returns the target printer name
func (r *PrintRequest) GetPrinterName() string {
	if s := strings.TrimSpace(r.PrinterNameSnake); s != "" {
		return s
	}
	return strings.TrimSpace(r.PrinterName)
}

// GetTemplateName returns the template name
func (r *PrintRequest) GetTemplateName() string {
	if s := strings.TrimSpace(r.TemplateNameSnake); s != "" {
		return s
	}
	if s := strings.TrimSpace(r.TemplateName); s != "" {
		return s
	}
	return strings.TrimSpace(r.Template)
}

// GetTemplateDir returns the template directory override
func (r *PrintRequest) GetTemplateDir() string {
	if s := strings.TrimSpace(r.TemplateDirSnake); s != "" {
		return s
	}
	return strings.TrimSpace(r.TemplateDir)
}

// GetTemplateSource returns the per-request template source override ("local"/"synology"/"" = mode standar)
func (r *PrintRequest) GetTemplateSource() string {
	if s := strings.TrimSpace(r.TemplateSourceSnake); s != "" {
		return s
	}
	return strings.TrimSpace(r.TemplateSource)
}

// GetEnvironment returns the Synology environment override ("staging"/"production", "" = default config)
func (r *PrintRequest) GetEnvironment() string {
	if s := strings.TrimSpace(r.EnvironmentSnake); s != "" {
		return s
	}
	return strings.TrimSpace(r.Environment)
}

// GetSourceSpec resolves the template source decision for this request (whitelist-validated)
func (r *PrintRequest) GetSourceSpec() (templating.SourceSpec, error) {
	return templating.ResolveSourceSpec(r.GetTemplateSource(), r.GetEnvironment(), r.GetTemplateDir())
}

// GetMode returns the print mode ("label" or "receipt")
func (r *PrintRequest) GetMode() string {
	if s := strings.TrimSpace(r.ModeSnake); s != "" {
		return strings.ToLower(s)
	}
	return strings.ToLower(strings.TrimSpace(r.Mode))
}

// GetPaperSize returns the per-request paper size override ("A4" / "custom" / "" = template)
func (r *PrintRequest) GetPaperSize() string {
	if s := strings.TrimSpace(r.PaperSizeSnake); s != "" {
		return s
	}
	return strings.TrimSpace(r.PaperSize)
}

// GetOrientation returns the per-request orientation override ("portrait"/"landscape"/"" = template)
func (r *PrintRequest) GetOrientation() string {
	if s := strings.TrimSpace(r.OrientationSnake); s != "" {
		return s
	}
	return strings.TrimSpace(r.Orientation)
}

// GetAutoHeight returns whether auto_height is enabled, checking mode, payload, then fallback to template
func (r *PrintRequest) GetAutoHeight(defaultVal bool) bool {
	if r.GetMode() == "receipt" {
		return true
	}
	if r.GetMode() == "label" {
		return false
	}
	if r.AutoHeightSnake != nil {
		return *r.AutoHeightSnake
	}
	if r.AutoHeight != nil {
		return *r.AutoHeight
	}
	return defaultVal
}

// GetAutoCut returns whether auto_cut is enabled
func (r *PrintRequest) GetAutoCut(defaultVal bool) bool {
	if r.GetMode() == "label" {
		return false
	}
	if r.AutoCutSnake != nil {
		return *r.AutoCutSnake
	}
	if r.AutoCut != nil {
		return *r.AutoCut
	}
	return defaultVal
}

// GetData returns the array of document data
func (r *PrintRequest) GetData() []DocumentData {
	if len(r.DataSnake) > 0 {
		return r.DataSnake
	}
	return r.Data
}

// GetTemplateJSON returns inline template JSON from the request body (designer / draft cetak).
func (r *PrintRequest) GetTemplateJSON() json.RawMessage {
	if r == nil {
		return nil
	}
	if inlineTemplateJSONPresent(r.TemplateJSONSnake) {
		return r.TemplateJSONSnake
	}
	return r.TemplateJSON
}

// HasInlineTemplate reports whether template_json was supplied and is non-empty.
func (r *PrintRequest) HasInlineTemplate() bool {
	return inlineTemplateJSONPresent(r.GetTemplateJSON())
}

// ParseInlineTemplate unmarshals and validates template_json from the request.
func (r *PrintRequest) ParseInlineTemplate() (*templating.DocumentTemplate, error) {
	tpl, err := templating.ParseTemplateJSON(r.GetTemplateJSON())
	if err != nil {
		return nil, NewRequestError("%s", err.Error())
	}
	return tpl, nil
}

func inlineTemplateJSONPresent(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	return len(b) > 0 && !bytes.Equal(b, []byte("null"))
}

// GetOutputFile returns the requested output file path for PDF printing.
func (r *PrintRequest) GetOutputFile() string {
	if s := strings.TrimSpace(r.OutputFileSnake); s != "" {
		return s
	}
	return strings.TrimSpace(r.OutputFile)
}

// GetOutputDir returns the requested output directory for PDF printing.
func (r *PrintRequest) GetOutputDir() string {
	if s := strings.TrimSpace(r.OutputDirSnake); s != "" {
		return s
	}
	return strings.TrimSpace(r.OutputDir)
}

// GetAskOutputPath returns whether the user should pick the PDF location via a Save As dialog.
func (r *PrintRequest) GetAskOutputPath(defaultVal bool) bool {
	if r.AskOutputPathSnake != nil {
		return *r.AskOutputPathSnake
	}
	if r.AskOutputPath != nil {
		return *r.AskOutputPath
	}
	return defaultVal
}

// GetFallbackToPDF returns whether automatic PDF fallback is allowed for this request.
func (r *PrintRequest) GetFallbackToPDF(defaultVal bool) bool {
	if r.FallbackToPDFSnake != nil {
		return *r.FallbackToPDFSnake
	}
	if r.FallbackToPDF != nil {
		return *r.FallbackToPDF
	}
	return defaultVal
}

// PrintDocuments prints one or more documents using the specified template to the printer
func PrintDocuments(targetPrinter string, templateName string, documents []DocumentData) error {
	return PrintDocumentsWithDir(targetPrinter, templateName, "", documents)
}

// PrintDocumentsWithDir prints documents with an optional template directory override
func PrintDocumentsWithDir(targetPrinter string, templateName string, templateDir string, documents []DocumentData) error {
	return PrintDocumentsWithRequest(nil, targetPrinter, templateName, templateDir, documents)
}

// PrintDocumentsWithRequest prints documents with request overrides (mode, paper, fallback).
func PrintDocumentsWithRequest(req *PrintRequest, targetPrinter string, templateName string, templateDir string, documents []DocumentData) error {
	if req == nil {
		req = &PrintRequest{}
	}
	if strings.TrimSpace(req.GetTemplateDir()) == "" && strings.TrimSpace(templateDir) != "" {
		req.TemplateDirSnake = templateDir
	}
	_, err := PrintWithResult(req, targetPrinter, templateName, documents)
	return err
}

// PrintWithResult prints documents and reports the printer actually used plus PDF output info.
func PrintWithResult(req *PrintRequest, targetPrinter string, templateName string, documents []DocumentData) (PrintResult, error) {
	result := PrintResult{Documents: len(documents)}
	if len(documents) == 0 {
		return result, fmt.Errorf("tidak ada data dokumen yang dicetak")
	}

	spec := templating.SourceSpec{}
	if req != nil {
		resolved, err := req.GetSourceSpec()
		if err != nil {
			return result, err
		}
		spec = resolved
	}

	inlineJSON := json.RawMessage(nil)
	if req != nil {
		inlineJSON = req.GetTemplateJSON()
	}
	tpl, err := templating.ResolveTemplateFromRequest(templateName, inlineJSON, spec)
	if err != nil {
		return result, fmt.Errorf("gagal memuat template: %w", err)
	}

	paperSizeOverride, orientationOverride := "", ""
	if req != nil {
		paperSizeOverride = req.GetPaperSize()
		orientationOverride = req.GetOrientation()
	}
	paper, err := templating.ResolvePaper(tpl, paperSizeOverride, orientationOverride)
	if err != nil {
		return result, NewRequestError("ukuran kertas tidak valid: %v", err)
	}
	if paper.Standard && req != nil && req.GetMode() == "receipt" {
		return result, NewRequestError("mode 'receipt' tidak berlaku untuk ukuran kertas %s; gunakan mode 'label' atau kosongkan mode", paper.Size)
	}
	tpl = templating.ApplyPaper(tpl, paper)

	targetPrinter, fallbackUsed, pdfPrinter, err := resolvePrintTarget(targetPrinter, req)
	if err != nil {
		return result, err
	}
	result.PrinterUsed = targetPrinter
	result.FallbackUsed = fallbackUsed

	// Tentukan apakah dokumen menggunakan mode AutoHeight (seperti EndlessHeight di FastReport)
	isAutoHeight := tpl.AutoHeight
	if req != nil {
		isAutoHeight = req.GetAutoHeight(tpl.AutoHeight)
	}
	if paper.Standard {
		isAutoHeight = false
	}

	upperPrinter := strings.ToUpper(targetPrinter)
	isReceiptOrDotMatrix := strings.Contains(upperPrinter, "TM-") ||
		strings.Contains(upperPrinter, "RECEIPT") ||
		strings.Contains(upperPrinter, "POS") ||
		strings.Contains(upperPrinter, "U220") ||
		strings.Contains(upperPrinter, "T82")

	// Fallback untuk struk kasir roll jika template belum memiliki tag auto_height eksplisit
	if !isAutoHeight && !paper.Standard && (req == nil || req.GetMode() != "label") {
		// roll/receipt printer selalu auto_height agar item dinamis tidak terpotong
		if tpl.HeightMm <= 0 || isReceiptOrDotMatrix {
			isAutoHeight = true
		}
	}

	// Hitung tinggi kertas yang dibutuhkan (paperHeightMm):
	// 1. Mode Label Stiker (isAutoHeight == false): DIKUNCI MATI pada tpl.HeightMm (misal 30 mm).
	// 2. Mode Struk Roll (isAutoHeight == true): Dihitung dinamis mengikuti isi baris data belanjaan.
	paperHeightMm := tpl.HeightMm
	if isAutoHeight {
		dynMax := 0.0
		for _, doc := range documents {
			neededH := templating.CalculateDocumentHeightMm(tpl, doc)
			if neededH > dynMax {
				dynMax = neededH
			}
		}
		if dynMax > 0 {
			paperHeightMm = dynMax
		}
	}

	explicitPDFTarget := false
	if req != nil {
		requested := strings.TrimSpace(req.GetPrinterName())
		explicitPDFTarget = requested != "" && IsPDFPrinter(requested)
	}

	outputPath := ""
	if IsPDFPrinter(targetPrinter) {
		outputPath, err = resolveInteractiveOutputPath(req, tpl.Name, explicitPDFTarget)
		if err != nil {
			return result, err
		}
	}

	err = printJob(targetPrinter, tpl, documents, paper, paperHeightMm, outputPath)
	if err != nil && !fallbackUsed && !IsPDFPrinter(targetPrinter) &&
		fallbackAllowed(req, config.GetConfig().PDFFallback) {
		if ok, _ := winapi.IsPrinterAvailable(pdfPrinter); ok {
			targetPrinter = pdfPrinter
			fallbackUsed = true
			outputPath, err = resolveInteractiveOutputPath(req, tpl.Name, false)
			if err != nil {
				return result, err
			}
			result.PrinterUsed = targetPrinter
			result.FallbackUsed = true
			err = printJob(targetPrinter, tpl, documents, paper, paperHeightMm, outputPath)
		}
	}
	if err != nil {
		return result, err
	}

	if IsPDFPrinter(targetPrinter) && outputPath != "" {
		result.OutputPath = outputPath
		result.RequiresUserSave = !waitForOutputFile(outputPath, 2*time.Second)
	}

	return result, nil
}

func printJob(targetPrinter string, tpl *templating.DocumentTemplate, documents []DocumentData, paper templating.Paper, paperHeightMm float64, outputPath string) error {
	gdi, err := winapi.NewGDIPrinterWithPaper(targetPrinter, winapi.PaperOptions{
		Size:        paper.Size,
		Orientation: paper.Orientation,
		WidthMm:     paper.WidthMm,
		HeightMm:    paperHeightMm,
		AutoMargin:  paper.Standard,
	})
	if err != nil {
		return err
	}
	defer gdi.Close()

	if err := gdi.StartDocWithOutput(tpl.Name, outputPath); err != nil {
		return err
	}

	for _, doc := range documents {
		if tpl.PaginationActive(paper) {
			plans, err := templating.PlanPagesWithGDI(gdi, tpl, doc, paper)
			if err != nil {
				return err
			}
			flow, regions, pl, err := templating.PreparePagination(tpl)
			if err != nil {
				return err
			}
			for _, plan := range plans {
				gdi.StartPage()
				templating.RenderPage(gdi, tpl, doc, plan, flow, regions, pl)
				gdi.EndPage()
			}
			continue
		}
		gdi.StartPage()
		templating.RenderTemplate(gdi, tpl, doc)
		gdi.EndPage()
	}
	gdi.EndDoc()

	// Cut diserahkan sepenuhnya ke driver/printer (auto-cut bawaan sudah aktif)
	return nil
}

// PrintLabels provides backward compatibility
func PrintLabels(targetPrinter string, templateName string, labels []DocumentData) error {
	return PrintDocuments(targetPrinter, templateName, labels)
}
