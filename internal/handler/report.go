package handler

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"time"

	"github.com/Kai1313/go-pdf-generator/internal/middleware"
	"github.com/Kai1313/go-pdf-generator/internal/model"
)

// TemplateOpener resolves a compiled or declarative template by name.
type TemplateOpener func(name string) (model.TemplateSpec, error)

// Reports handles POST /api/v1/reports and POST /api/v1/reports/{template}.
func Reports(tmpDir string, openTemplate TemplateOpener) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			middleware.WriteJSONError(w, http.StatusBadRequest, "Content-Type must be application/json")
			return
		}

		start := time.Now()
		fallbackTpl := r.PathValue("template")
		tplName, job, rows, err := model.ProcessReport(r.Body, tmpDir, fallbackTpl, openTemplate)
		if m := middleware.MetricsFromContext(r.Context()); m != nil {
			m.Template = tplName
			m.RowCount = rows
			m.RenderDuration = time.Since(start)
		}

		if err != nil {
			handleReportErr(w, err)
			return
		}

		pw := &pdfHeaderWriter{
			w:           w,
			filename:    job.Filename(),
			disposition: job.Disposition(),
		}
		if err := job.RenderTo(pw); err != nil {
			if !pw.wroteHeader {
				handleReportErr(w, err)
			}
			return
		}
		if m := middleware.MetricsFromContext(r.Context()); m != nil {
			m.RenderDuration = time.Since(start)
		}
	}
}

type pdfHeaderWriter struct {
	w           http.ResponseWriter
	filename    string
	disposition string
	wroteHeader bool
}

func (p *pdfHeaderWriter) Write(b []byte) (int, error) {
	if !p.wroteHeader {
		disp := p.disposition
		if disp != "inline" {
			disp = "attachment"
		}
		p.w.Header().Set("Content-Type", "application/pdf")
		p.w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename=%q`, disp, p.filename))
		p.wroteHeader = true
	}
	return p.w.Write(b)
}

func handleReportErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, middleware.ErrPayloadTooLarge):
		middleware.WriteJSONError(w, http.StatusRequestEntityTooLarge, "payload too large")
	case errors.Is(err, model.ErrInvalidPayload):
		middleware.WriteJSONError(w, http.StatusBadRequest, err.Error())
	default:
		middleware.WriteJSONError(w, http.StatusInternalServerError, "failed to render report")
	}
}
