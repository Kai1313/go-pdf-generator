package model

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// ErrInvalidPayload indicates malformed JSON, unknown template, or missing required fields.
var ErrInvalidPayload = errors.New("invalid payload")

// TemplateMode identifies how a template consumes its JSON payload.
type TemplateMode string

const (
	ModeStream   TemplateMode = "stream"
	ModeDocument TemplateMode = "document"
)

// RenderedJob is the common output contract for both streaming and document templates.
type RenderedJob interface {
	Filename() string
	Disposition() string
	RenderTo(w io.Writer) error
}

// TemplateJob is implemented by streaming row-based report renderers.
type TemplateJob interface {
	RenderedJob
	InitMeta(rawMeta json.RawMessage) error
	DecodeRow(dec *json.Decoder) error
}

// DocumentJob is implemented by structured multi-section document renderers (e.g. invoices).
type DocumentJob interface {
	RenderedJob
	InitDocument(rawDoc json.RawMessage) error
}

// TemplateSpec binds a template mode to its freshly constructed job.
type TemplateSpec struct {
	Mode   TemplateMode
	Stream TemplateJob
	Doc    DocumentJob
}

// ProcessReport parses a templated report JSON request for either stream or document templates.
// fallbackTemplate is used when "template" is omitted from the JSON body (e.g. from URL path).
// For stream templates, when "template" and explicit "meta" precede "data"/"model", rows stream in O(1) RAM;
// otherwise row arrays spool to tmpDir to maintain O(1) RAM.
func ProcessReport(
	r io.Reader,
	tmpDir string,
	fallbackTemplate string,
	openTemplate func(name string) (TemplateSpec, error),
) (string, RenderedJob, int, error) {
	dec := json.NewDecoder(r)

	tok, err := dec.Token()
	if err != nil {
		return "", nil, 0, wrapJSONErr("read root object", err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return "", nil, 0, fmt.Errorf("%w: expected JSON object", ErrInvalidPayload)
	}

	var (
		tplName    string
		hasTpl     bool
		hasMeta    bool
		metaInited bool
		hasData    bool
		dataKey    string
		rawMeta    json.RawMessage
		topFields  = make(map[string]json.RawMessage)
		spec       TemplateSpec
		spoolFile  *os.File
		rows       int
	)
	defer func() {
		if spoolFile != nil {
			name := spoolFile.Name()
			_ = spoolFile.Close()
			_ = os.Remove(name)
		}
	}()

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return tplName, nil, rows, wrapJSONErr("read object key", err)
		}
		key, ok := keyTok.(string)
		if !ok {
			return tplName, nil, rows, fmt.Errorf("%w: expected string key", ErrInvalidPayload)
		}

		switch key {
		case "template":
			if hasTpl {
				return tplName, nil, rows, fmt.Errorf("%w: duplicate template field", ErrInvalidPayload)
			}
			var t string
			if err := dec.Decode(&t); err != nil {
				return tplName, nil, rows, wrapJSONErr("decode template", err)
			}
			tplName = strings.TrimSpace(t)
			if tplName == "" {
				return tplName, nil, rows, fmt.Errorf("%w: template is required", ErrInvalidPayload)
			}
			hasTpl = true

			spec, err = openTemplate(tplName)
			if err != nil {
				return tplName, nil, rows, err
			}
			if spec.Mode == ModeStream && hasMeta && len(topFields) == 0 && !hasData {
				if err := spec.Stream.InitMeta(rawMeta); err != nil {
					return tplName, nil, rows, err
				}
				metaInited = true
			}

		case "meta":
			if hasMeta {
				return tplName, nil, rows, fmt.Errorf("%w: duplicate meta field", ErrInvalidPayload)
			}
			if err := dec.Decode(&rawMeta); err != nil {
				return tplName, nil, rows, wrapJSONErr("decode meta", err)
			}
			hasMeta = true
			if hasTpl && spec.Mode == ModeStream && len(topFields) == 0 && !hasData {
				if err := spec.Stream.InitMeta(rawMeta); err != nil {
					return tplName, nil, rows, err
				}
				metaInited = true
			}

		case "data", "model", "balance", "profitloss", "rkp", "generalledger", "profitAndLosses", "customerTopUp", "outstandingDP", "cndn", "taxNumber":
			if hasTpl && spec.Mode == ModeDocument {
				var val json.RawMessage
				if err := dec.Decode(&val); err != nil {
					return tplName, nil, rows, wrapJSONErr("decode top-level field", err)
				}
				topFields[key] = val
				continue
			}
			if hasData {
				return tplName, nil, rows, fmt.Errorf("%w: duplicate data/model field", ErrInvalidPayload)
			}
			arrTok, err := dec.Token()
			if err != nil {
				return tplName, nil, rows, wrapJSONErr("read data array", err)
			}
			if delim, ok := arrTok.(json.Delim); !ok || delim != '[' {
				return tplName, nil, rows, fmt.Errorf("%w: data must be a JSON array", ErrInvalidPayload)
			}

			if hasTpl && spec.Mode == ModeStream && metaInited {
				for dec.More() {
					if err := spec.Stream.DecodeRow(dec); err != nil {
						return tplName, nil, rows, wrapJSONErr("decode data row", err)
					}
					rows++
				}
			} else {
				spoolFile, err = spoolArrayToTempFile(dec, tmpDir)
				if err != nil {
					return tplName, nil, rows, err
				}
				dataKey = key
			}

			endArr, err := dec.Token()
			if err != nil {
				return tplName, nil, rows, wrapJSONErr("close data array", err)
			}
			if delim, ok := endArr.(json.Delim); !ok || delim != ']' {
				return tplName, nil, rows, fmt.Errorf("%w: expected closing ']'", ErrInvalidPayload)
			}
			hasData = true

		default:
			var val json.RawMessage
			if err := dec.Decode(&val); err != nil {
				return tplName, nil, rows, wrapJSONErr("decode top-level field", err)
			}
			topFields[key] = val
		}
	}

	endObj, err := dec.Token()
	if err != nil {
		return tplName, nil, rows, wrapJSONErr("close root object", err)
	}
	if delim, ok := endObj.(json.Delim); !ok || delim != '}' {
		return tplName, nil, rows, fmt.Errorf("%w: expected closing '}'", ErrInvalidPayload)
	}
	if _, err := dec.Token(); err != io.EOF {
		return tplName, nil, rows, fmt.Errorf("%w: unexpected trailing JSON content", ErrInvalidPayload)
	}

	if !hasTpl {
		tplName = strings.TrimSpace(fallbackTemplate)
		if tplName == "" {
			return tplName, nil, rows, fmt.Errorf("%w: missing template field", ErrInvalidPayload)
		}
		spec, err = openTemplate(tplName)
		if err != nil {
			return tplName, nil, rows, err
		}
	}

	if spec.Mode == ModeDocument {
		if spoolFile != nil {
			if _, err := spoolFile.Seek(0, io.SeekStart); err != nil {
				return tplName, nil, rows, fmt.Errorf("seek spool file: %w", err)
			}
			spooled, err := io.ReadAll(spoolFile)
			if err != nil {
				return tplName, nil, rows, fmt.Errorf("read spool file: %w", err)
			}
			topFields[dataKey] = spooled
		}
		mergedDoc, err := mergeMetaJSON(rawMeta, topFields)
		if err != nil {
			return tplName, nil, rows, err
		}
		if err := spec.Doc.InitDocument(mergedDoc); err != nil {
			return tplName, nil, rows, err
		}
		return tplName, spec.Doc, 1, nil
	}

	if !hasMeta && len(topFields) == 0 {
		return tplName, nil, rows, fmt.Errorf("%w: missing meta object", ErrInvalidPayload)
	}
	if !hasData {
		return tplName, nil, rows, fmt.Errorf("%w: missing data array", ErrInvalidPayload)
	}

	if !metaInited {
		merged, err := mergeMetaJSON(rawMeta, topFields)
		if err != nil {
			return tplName, nil, rows, err
		}
		if err := spec.Stream.InitMeta(merged); err != nil {
			return tplName, nil, rows, err
		}
	}

	if spoolFile != nil {
		if _, err := spoolFile.Seek(0, io.SeekStart); err != nil {
			return tplName, nil, rows, fmt.Errorf("seek spool file: %w", err)
		}
		spoolDec := json.NewDecoder(bufio.NewReaderSize(spoolFile, 64*1024))
		arrTok, err := spoolDec.Token()
		if err != nil {
			return tplName, nil, rows, fmt.Errorf("read spool start: %w", err)
		}
		if delim, ok := arrTok.(json.Delim); !ok || delim != '[' {
			return tplName, nil, rows, fmt.Errorf("invalid spool start")
		}
		for spoolDec.More() {
			if err := spec.Stream.DecodeRow(spoolDec); err != nil {
				return tplName, nil, rows, wrapJSONErr("decode data row", err)
			}
			rows++
		}
		if _, err := spoolDec.Token(); err != nil {
			return tplName, nil, rows, fmt.Errorf("read spool end: %w", err)
		}
	}

	return tplName, spec.Stream, rows, nil
}

func mergeMetaJSON(rawMeta json.RawMessage, topFields map[string]json.RawMessage) (json.RawMessage, error) {
	if len(topFields) == 0 {
		if len(rawMeta) == 0 {
			return json.RawMessage(`{}`), nil
		}
		return rawMeta, nil
	}
	merged := make(map[string]json.RawMessage, len(topFields))
	for k, v := range topFields {
		merged[k] = v
	}
	if len(rawMeta) > 0 {
		var nested map[string]json.RawMessage
		if err := json.Unmarshal(rawMeta, &nested); err != nil {
			return nil, fmt.Errorf("%w: decode meta: %v", ErrInvalidPayload, err)
		}
		for k, v := range nested {
			merged[k] = v
		}
	}
	return json.Marshal(merged)
}

func spoolArrayToTempFile(dec *json.Decoder, tmpDir string) (*os.File, error) {
	f, err := os.CreateTemp(tmpDir, "go-pdf-spool-*")
	if err != nil {
		return nil, fmt.Errorf("create spool file: %w", err)
	}
	bw := bufio.NewWriterSize(f, 64*1024)
	if err := bw.WriteByte('['); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, err
	}
	first := true
	for dec.More() {
		var elem json.RawMessage
		if err := dec.Decode(&elem); err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
			return nil, wrapJSONErr("spool data row", err)
		}
		if !first {
			if err := bw.WriteByte(','); err != nil {
				_ = f.Close()
				_ = os.Remove(f.Name())
				return nil, err
			}
		}
		first = false
		if _, err := bw.Write(elem); err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
			return nil, err
		}
	}
	if err := bw.WriteByte(']'); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, err
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, err
	}
	return f, nil
}

func wrapJSONErr(ctx string, err error) error {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.Is(err, ErrInvalidPayload):
		return err
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF),
		errors.As(err, &syntaxErr), errors.As(err, &typeErr):
		return fmt.Errorf("%w: %s: %v", ErrInvalidPayload, ctx, err)
	default:
		if _, ok := err.(*json.InvalidUnmarshalError); ok {
			return fmt.Errorf("%w: %s: %v", ErrInvalidPayload, ctx, err)
		}
		if ctx == "decode data row" || ctx == "decode meta" {
			return fmt.Errorf("%w: %s: %v", ErrInvalidPayload, ctx, err)
		}
		return fmt.Errorf("%s: %w", ctx, err)
	}
}
