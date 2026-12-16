package pdfkit

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/shopspring/decimal"
)

// FontConfig selects a core PDF font or an optional UTF-8 TrueType font per template.
type FontConfig struct {
	Family       string
	UTF8FontPath string
}

// NewPDF initializes an fpdf document with standard margins, page numbering alias, and font encoding.
func NewPDF(orientation, paper string, marginL, marginT, marginR, marginB float64, font FontConfig) (*fpdf.Fpdf, func(string) string, error) {
	if strings.TrimSpace(font.Family) == "" {
		font.Family = "Helvetica"
	}
	var pdf *fpdf.Fpdf
	if paper == "A1" {
		// fpdf has no built-in A1.
		pdf = fpdf.NewCustom(&fpdf.InitType{OrientationStr: orientation, UnitStr: "mm", Size: fpdf.SizeType{Wd: 594, Ht: 841}})
	} else {
		pdf = fpdf.New(orientation, "mm", paper, "")
	}
	pdf.SetMargins(marginL, marginT, marginR)
	pdf.SetAutoPageBreak(false, marginB)
	pdf.AliasNbPages("{nb}")
	pdf.SetDrawColor(0, 0, 0)
	pdf.SetLineWidth(0.2)

	var tr func(string) string
	if font.UTF8FontPath != "" {
		pdf.AddUTF8Font(font.Family, "", font.UTF8FontPath)
		pdf.AddUTF8Font(font.Family, "B", font.UTF8FontPath)
		pdf.AddUTF8Font(font.Family, "I", font.UTF8FontPath)
		if err := pdf.Error(); err != nil {
			return nil, nil, err
		}
		tr = func(s string) string { return s }
	} else {
		tr = pdf.UnicodeTranslatorFromDescriptor("")
	}
	return pdf, tr, nil
}

// SplitWrapped wraps raw text safely using SplitText for UTF-8 fonts or SplitLines for codepage fonts.
func SplitWrapped(pdf *fpdf.Fpdf, tr func(string) string, isUTF8 bool, raw string, w float64) []string {
	translated := tr(raw)
	if isUTF8 {
		lines := pdf.SplitText(translated, w)
		if len(lines) == 0 {
			return []string{""}
		}
		return lines
	}
	rawLines := pdf.SplitLines([]byte(translated), w)
	if len(rawLines) == 0 {
		return []string{""}
	}
	lines := make([]string, len(rawLines))
	for i, b := range rawLines {
		lines[i] = string(b)
	}
	return lines
}

// DrawPageNumberFooter writes right-aligned "Page X of {nb}" in the bottom margin.
func DrawPageNumberFooter(pdf *fpdf.Fpdf, tr func(string) string, family string, fontPt, tableW float64, leftText string) {
	pdf.SetY(-8)
	pdf.SetFont(family, "", fontPt)
	pdf.SetTextColor(60, 60, 60)
	if leftText != "" {
		leftW := tableW * 0.65
		pdf.CellFormat(leftW, 4, tr(leftText), "", 0, "L", false, 0, "")
		pdf.CellFormat(tableW-leftW, 4, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	} else {
		pdf.CellFormat(tableW, 4, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	}
	pdf.SetTextColor(0, 0, 0)
}

// DrawLogo decodes a base64/data-URI image (PNG, JPEG, or GIF) and draws it proportionally
// within (maxW, maxH) at (x, y), returning the rendered height in mm.
func DrawLogo(pdf *fpdf.Fpdf, raw string, x, y, maxW, maxH float64) (float64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	imgBytes, imgType, err := DecodeLogo(raw)
	if err != nil {
		return 0, err
	}
	info := pdf.RegisterImageOptionsReader("logo", fpdf.ImageOptions{ImageType: imgType}, bytes.NewReader(imgBytes))
	if info == nil || info.Width() <= 0 || info.Height() <= 0 {
		return 0, nil
	}
	drawW := maxW
	drawH := drawW * (info.Height() / info.Width())
	if drawH > maxH {
		drawH = maxH
		drawW = drawH * (info.Width() / info.Height())
	}
	pdf.ImageOptions("logo", x, y, drawW, drawH, false, fpdf.ImageOptions{ImageType: imgType}, 0, "")
	return drawH, nil
}

// DecodeLogo decodes a base64 or data URI PNG/JPEG/GIF logo payload.
func DecodeLogo(raw string) ([]byte, string, error) {
	s := strings.TrimSpace(raw)
	var hint string
	if strings.HasPrefix(s, "data:image/") {
		header, payload, ok := strings.Cut(s, ",")
		if !ok {
			return nil, "", fmt.Errorf("malformed data URI")
		}
		switch {
		case strings.Contains(header, "png"):
			hint = "PNG"
		case strings.Contains(header, "jpeg"), strings.Contains(header, "jpg"):
			hint = "JPG"
		case strings.Contains(header, "gif"):
			hint = "GIF"
		}
		s = payload
	}

	decoded, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(s)
		if err != nil {
			return nil, "", err
		}
	}

	switch {
	case len(decoded) >= 8 && string(decoded[:8]) == "\x89PNG\r\n\x1a\n":
		return decoded, "PNG", nil
	case len(decoded) >= 3 && decoded[0] == 0xff && decoded[1] == 0xd8 && decoded[2] == 0xff:
		return decoded, "JPG", nil
	case len(decoded) >= 6 && (string(decoded[:6]) == "GIF87a" || string(decoded[:6]) == "GIF89a"):
		return decoded, "GIF", nil
	case hint != "":
		return decoded, hint, nil
	default:
		return nil, "", fmt.Errorf("unsupported image format (expected PNG, JPEG, or GIF)")
	}
}

// NormalizePaper validates and normalizes paper size ("A4", "A3" or "A1").
func NormalizePaper(paper string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(paper)) {
	case "", "A4":
		return "A4", nil
	case "A3":
		return "A3", nil
	case "A1":
		return "A1", nil
	default:
		return "", fmt.Errorf("unsupported paper size %q (allowed: A4, A3, A1)", paper)
	}
}

// NormalizeOrientation validates and normalizes page orientation ("L" or "P").
func NormalizeOrientation(orientation string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(orientation)) {
	case "", "landscape", "l":
		return "L", nil
	case "portrait", "p":
		return "P", nil
	default:
		return "", fmt.Errorf("unsupported orientation %q (allowed: landscape, portrait)", orientation)
	}
}

// NormalizeDisposition validates and normalizes Content-Disposition ("attachment" or "inline").
func NormalizeDisposition(disposition string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(disposition)) {
	case "", "attachment":
		return "attachment", nil
	case "inline":
		return "inline", nil
	default:
		return "", fmt.Errorf("unsupported disposition %q (allowed: attachment, inline)", disposition)
	}
}

// SafePDFFilename returns a sanitized .pdf filename using preferred, .pdf-suffixed alt, or fallback.
func SafePDFFilename(preferred, alt, fallback string) string {
	candidate := strings.TrimSpace(preferred)
	if candidate == "" && strings.HasSuffix(strings.ToLower(strings.TrimSpace(alt)), ".pdf") {
		candidate = strings.TrimSpace(alt)
	}
	if candidate != "" {
		clean := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
				return r
			}
			return '_'
		}, candidate)
		if clean != "" {
			if !strings.HasSuffix(strings.ToLower(clean), ".pdf") {
				clean += ".pdf"
			}
			return clean
		}
	}
	return fallback
}

// FormatDate formats common ISO date/datetime strings using outLayout.
func FormatDate(raw, outLayout string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, layout := range []string{
		"2006-01-02",
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.000",
		"2006-01-02T15:04:05",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format(outLayout)
		}
	}
	return s
}

// FormatDisplayDate formats common ISO dates into "02-Jan-2006".
func FormatDisplayDate(raw string) string {
	return FormatDate(raw, "02-Jan-2006")
}

// FormatDecimal formats a decimal with comma thousand separators and dot decimal (1,234.56).
func FormatDecimal(d decimal.Decimal) string {
	return formatDecimalSep(d, ',', '.')
}

// FormatDecimalEU formats a decimal with dot thousand separators and comma decimal (1.234,56).
func FormatDecimalEU(d decimal.Decimal) string {
	return formatDecimalSep(d, '.', ',')
}

func formatDecimalSep(d decimal.Decimal, thousandSep, decimalSep byte) string {
	s := d.StringFixed(2)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	intPart, fracPart, _ := strings.Cut(s, ".")
	if len(intPart) <= 3 {
		if neg {
			return "-" + intPart + string(decimalSep) + fracPart
		}
		return intPart + string(decimalSep) + fracPart
	}

	var out strings.Builder
	if neg {
		out.WriteByte('-')
	}
	rem := len(intPart) % 3
	if rem == 0 {
		rem = 3
	}
	out.WriteString(intPart[:rem])
	for i := rem; i < len(intPart); i += 3 {
		out.WriteByte(thousandSep)
		out.WriteString(intPart[i : i+3])
	}
	out.WriteByte(decimalSep)
	out.WriteString(fracPart)
	return out.String()
}

// FormatAccounting formats negative decimals in parentheses "(1,234.56)".
func FormatAccounting(d decimal.Decimal) string {
	if d.IsNegative() {
		return "(" + FormatDecimal(d.Abs()) + ")"
	}
	return FormatDecimal(d)
}
