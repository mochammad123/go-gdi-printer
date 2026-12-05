package printer

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"strings"
	"unsafe"

	"print-service/templating"
	"print-service/winapi"
)

// RenderedBitmap stores the in-memory 32-bit DIB bitmap rendered by GDI
type RenderedBitmap struct {
	WidthPx  int32
	HeightPx int32
	BMI      winapi.BITMAPINFO
	Pixels   []byte // Top-down 32-bit BGRA pixel data
}

type previewPageContext struct {
	plan    templating.PagePlan
	flow    *templating.PaginationFlow
	regions templating.ResolvedRegions
	layout  templating.PaginationLayout
}

// PreviewDocumentResult holds one or more rendered page images per data item.
type PreviewDocumentResult struct {
	Pages []string `json:"pages"`
}

// RenderPreviewBitmap renders a single document into raw BGRA pixel buffer using Windows GDI Memory DC
func RenderPreviewBitmap(tpl *templating.DocumentTemplate, doc DocumentData, dpi int32) (*RenderedBitmap, error) {
	return renderPreviewBitmap(tpl, doc, dpi, 0, 0, nil)
}

// renderPreviewBitmap renders a document with an optional printable-area inset (mm).
func renderPreviewBitmap(tpl *templating.DocumentTemplate, doc DocumentData, dpi int32, marginXMm, marginYMm float64, pageCtx *previewPageContext) (*RenderedBitmap, error) {
	if dpi <= 0 {
		dpi = 203 // Default 203 DPI (8 dots/mm)
	}

	heightMm := tpl.HeightMm
	if pageCtx == nil && (tpl.AutoHeight || heightMm <= 0) {
		if dynH := templating.CalculateDocumentHeightMm(tpl, doc); dynH > 0 {
			heightMm = dynH
		}
	}
	if heightMm <= 0 {
		heightMm = 210
	}

	wPx := int32(tpl.WidthMm * float64(dpi) / 25.4)
	hPx := int32(heightMm * float64(dpi) / 25.4)
	if wPx <= 0 || hPx <= 0 {
		return nil, fmt.Errorf("ukuran template tidak valid untuk preview: %dx%d px", wPx, hPx)
	}

	// 1. Buat Memory DC
	hdcMem, _, err := winapi.ProcCreateCompatibleDC.Call(0)
	if hdcMem == 0 {
		return nil, fmt.Errorf("gagal membuat Compatible DC: %v", err)
	}
	defer winapi.ProcDeleteDC.Call(hdcMem)

	// 2. Buat 32-bit DIB Section agar kita punya pointer langsung ke buffer pixel
	bmi := winapi.BITMAPINFO{
		BmiHeader: winapi.BITMAPINFOHEADER{
			BiSize:        uint32(unsafe.Sizeof(winapi.BITMAPINFOHEADER{})),
			BiWidth:       wPx,
			BiHeight:      -hPx, // top-down DIB
			BiPlanes:      1,
			BiBitCount:    32,
			BiCompression: winapi.BI_RGB,
			BiSizeImage:   uint32(wPx * hPx * 4),
		},
	}

	var pvBits unsafe.Pointer
	hBmp, _, err := winapi.ProcCreateDIBSection.Call(
		hdcMem,
		uintptr(unsafe.Pointer(&bmi)),
		winapi.DIB_RGB_COLORS,
		uintptr(unsafe.Pointer(&pvBits)),
		0,
		0,
	)
	if hBmp == 0 || pvBits == nil {
		return nil, fmt.Errorf("gagal membuat DIBSection untuk preview: %v", err)
	}
	defer winapi.ProcDeleteObject.Call(hBmp)

	// Select DIB ke Memory DC
	oldBmp, _, _ := winapi.ProcSelectObject.Call(hdcMem, hBmp)
	defer winapi.ProcSelectObject.Call(hdcMem, oldBmp)

	// 3. Clear background menjadi putih bersih (kertas)
	totalBytes := int(wPx * hPx * 4)
	rawSlice := unsafe.Slice((*byte)(pvBits), totalBytes)
	for i := 0; i < totalBytes; i += 4 {
		rawSlice[i] = 255   // B
		rawSlice[i+1] = 255 // G
		rawSlice[i+2] = 255 // R
		rawSlice[i+3] = 255 // A
	}

	// Set background mode transparent untuk text
	winapi.ProcSetBkMode.Call(hdcMem, winapi.TRANSPARENT)

	// Simulasikan margin non-printable printer agar preview sama dengan hasil cetak.
	if marginXMm != 0 || marginYMm != 0 {
		offX := int32(math.Round(marginXMm * float64(dpi) / 25.4))
		offY := int32(math.Round(marginYMm * float64(dpi) / 25.4))
		if offX != 0 || offY != 0 {
			winapi.ProcSetViewportOrgEx.Call(hdcMem, uintptr(offX), uintptr(offY), 0)
		}
	}

	blackBrush, _, _ := winapi.ProcGetStockObject.Call(winapi.BLACK_BRUSH)

	// 4. Bungkus dalam GDIPrinter (sama persis dengan printer fisik)
	gdi := &winapi.GDIPrinter{
		HDC:     hdcMem,
		DpiX:    dpi,
		DpiY:    dpi,
		BlackBr: blackBrush,
	}

	// 5. Render template menggunakan engine GDI yang sama persis
	if pageCtx != nil {
		templating.RenderPage(gdi, tpl, doc, pageCtx.plan, pageCtx.flow, pageCtx.regions, pageCtx.layout)
	} else {
		templating.RenderTemplate(gdi, tpl, doc)
	}

	// 6. Copy pixel buffer agar mandiri dan bisa dipakai ulang tanpa ketergantungan DIB handle
	pixelCopy := make([]byte, totalBytes)
	copy(pixelCopy, rawSlice)

	return &RenderedBitmap{
		WidthPx:  wPx,
		HeightPx: hPx,
		BMI:      bmi,
		Pixels:   pixelCopy,
	}, nil
}

// RenderPreview renders a single document into a base64 PNG data URI string using Windows GDI Memory DC
func RenderPreview(tpl *templating.DocumentTemplate, doc DocumentData, dpi int32) (string, error) {
	return renderPreview(tpl, doc, dpi, 0, 0, nil)
}

func renderPreview(tpl *templating.DocumentTemplate, doc DocumentData, dpi int32, marginXMm, marginYMm float64, pageCtx *previewPageContext) (string, error) {
	bmp, err := renderPreviewBitmap(tpl, doc, dpi, marginXMm, marginYMm, pageCtx)
	if err != nil {
		return "", err
	}

	totalBytes := len(bmp.Pixels)
	// Konversi BGRA buffer ke Go image.RGBA
	rgbaImg := image.NewRGBA(image.Rect(0, 0, int(bmp.WidthPx), int(bmp.HeightPx)))
	for i := 0; i < totalBytes; i += 4 {
		rgbaImg.Pix[i] = bmp.Pixels[i+2]   // R
		rgbaImg.Pix[i+1] = bmp.Pixels[i+1] // G
		rgbaImg.Pix[i+2] = bmp.Pixels[i]   // B
		rgbaImg.Pix[i+3] = 255             // Alpha opaque
	}

	// Encode ke PNG
	var buf bytes.Buffer
	if err := png.Encode(&buf, rgbaImg); err != nil {
		return "", fmt.Errorf("gagal encode PNG preview: %w", err)
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// previewPaperMarginMm returns the printer's unprintable inset (mm) for A4 paper.
func previewPaperMarginMm(printerName, orientation string) (float64, float64) {
	if strings.TrimSpace(printerName) == "" {
		return 0, 0
	}
	gdi, err := winapi.NewGDIPrinterWithPaper(printerName, winapi.PaperOptions{
		Size:        "A4",
		Orientation: orientation,
	})
	if err != nil {
		return 0, 0
	}
	defer gdi.Close()
	return gdi.PhysicalOffsetMm()
}

// GetTemplateDPI resolves the DPI from the target printer or defaults to 203 DPI
func GetTemplateDPI(targetPrinter string) (int32, string) {
	if targetPrinter == "" {
		targetPrinter, _ = winapi.GetDefaultPrinter()
	}
	dpi := int32(203)
	if targetPrinter != "" {
		if gdi, err := winapi.NewGDIPrinter(targetPrinter); err == nil {
			if gdi.DpiX > 0 {
				dpi = gdi.DpiX
			}
			gdi.Close()
		}
	}
	return dpi, targetPrinter
}

// GeneratePreviews renders multiple documents using the specified template.
func GeneratePreviews(templateName string, documents []DocumentData, targetPrinter string) ([]PreviewDocumentResult, error) {
	return GeneratePreviewsWithDir(templateName, "", documents, targetPrinter)
}

// GeneratePreviewsWithDir renders multiple documents using the specified template and custom directory (e.g. Synology NAS)
func GeneratePreviewsWithDir(templateName, templateDir string, documents []DocumentData, targetPrinter string) ([]PreviewDocumentResult, error) {
	return GeneratePreviewsWithSpec(templateName, templating.SourceSpec{Dir: templateDir}, documents, targetPrinter)
}

// GeneratePreviewsWithSource renders documents applying a per-request source override (source/environment/template_dir)
func GeneratePreviewsWithSource(templateName, source, environment, templateDir string, documents []DocumentData, targetPrinter string) ([]PreviewDocumentResult, error) {
	spec, err := templating.ResolveSourceSpec(source, environment, templateDir)
	if err != nil {
		return nil, err
	}
	return GeneratePreviewsWithSpec(templateName, spec, documents, targetPrinter)
}

// GeneratePreviewsWithRequest applies template source and paper overrides from the request payload.
func GeneratePreviewsWithRequest(req *PrintRequest, templateName string, spec templating.SourceSpec, documents []DocumentData, targetPrinter string) ([]PreviewDocumentResult, error) {
	paperSize, orientation := "", ""
	if req != nil {
		paperSize = req.GetPaperSize()
		orientation = req.GetOrientation()
	}
	return generatePreviews(templateName, spec, documents, targetPrinter, paperSize, orientation, req)
}

// GeneratePreviewsWithSpec renders multiple documents based on a resolved source spec
func GeneratePreviewsWithSpec(templateName string, spec templating.SourceSpec, documents []DocumentData, targetPrinter string) ([]PreviewDocumentResult, error) {
	return generatePreviews(templateName, spec, documents, targetPrinter, "", "", nil)
}

func generatePreviews(templateName string, spec templating.SourceSpec, documents []DocumentData, targetPrinter, paperSize, orientation string, req *PrintRequest) ([]PreviewDocumentResult, error) {
	if len(documents) == 0 {
		documents = []DocumentData{{}}
	}

	inlineJSON := json.RawMessage(nil)
	if req != nil {
		inlineJSON = req.GetTemplateJSON()
	}
	tpl, err := templating.ResolveTemplateFromRequest(templateName, inlineJSON, spec)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat template: %w", err)
	}

	paper, err := templating.ResolvePaper(tpl, paperSize, orientation)
	if err != nil {
		return nil, NewRequestError("ukuran kertas tidak valid: %v", err)
	}
	if paper.Standard && req != nil && req.GetMode() == "receipt" {
		return nil, NewRequestError("mode 'receipt' tidak berlaku untuk ukuran kertas %s", paper.Size)
	}
	tpl = templating.ApplyPaper(tpl, paper)

	dpi, resolvedPrinter := GetTemplateDPI(targetPrinter)
	if paper.Standard && dpi > 200 {
		dpi = 200 // batasi ukuran PNG preview A4
	}

	marginXMm, marginYMm := 0.0, 0.0
	if paper.Standard {
		marginXMm, marginYMm = previewPaperMarginMm(resolvedPrinter, paper.Orientation)
	}

	measureGDI, measureCleanup := templating.NewMeasureGDIPrinter(203)
	defer measureCleanup()

	results := make([]PreviewDocumentResult, 0, len(documents))
	for _, doc := range documents {
		if tpl.PaginationActive(paper) {
			plans, err := templating.PlanPagesWithGDI(measureGDI, tpl, doc, paper)
			if err != nil {
				return nil, err
			}
			flow, regions, pl, err := templating.PreparePagination(tpl)
			if err != nil {
				return nil, err
			}
			pages := make([]string, 0, len(plans))
			for _, plan := range plans {
				ctx := &previewPageContext{plan: plan, flow: flow, regions: regions, layout: pl}
				pngBase64, err := renderPreview(tpl, doc, dpi, marginXMm, marginYMm, ctx)
				if err != nil {
					return nil, err
				}
				pages = append(pages, pngBase64)
			}
			results = append(results, PreviewDocumentResult{Pages: pages})
			continue
		}
		pngBase64, err := renderPreview(tpl, doc, dpi, marginXMm, marginYMm, nil)
		if err != nil {
			return nil, err
		}
		results = append(results, PreviewDocumentResult{Pages: []string{pngBase64}})
	}

	return results, nil
}
