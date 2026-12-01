package middleware

import (
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"strings"
)

// ErrPayloadTooLarge indicates the compressed or decompressed request body exceeded MAX_BODY_MB.
var ErrPayloadTooLarge = errors.New("payload too large")

type bodyReadCloser struct {
	reader   io.Reader
	maxBytes int64
	read     int64
	metrics  *RequestMetrics
	closers  []io.Closer
}

func (b *bodyReadCloser) Read(p []byte) (int, error) {
	n, err := b.reader.Read(p)
	b.read += int64(n)
	if b.metrics != nil {
		b.metrics.PayloadSize = b.read
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) || b.read > b.maxBytes {
		return n, ErrPayloadTooLarge
	}
	return n, err
}

func (b *bodyReadCloser) Close() error {
	var firstErr error
	for _, c := range b.closers {
		if err := c.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// DecompressAndLimit enforces maxBodyMB on both raw and gzip-decompressed request bodies.
func DecompressAndLimit(maxBodyMB int) func(http.Handler) http.Handler {
	return DecompressAndLimitBytes(int64(maxBodyMB) * 1024 * 1024)
}

// DecompressAndLimitBytes enforces maxBytes on both raw and gzip-decompressed request bodies.
func DecompressAndLimitBytes(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawBody := http.MaxBytesReader(w, r.Body, maxBytes)
			metrics := MetricsFromContext(r.Context())

			enc := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding")))
			switch enc {
			case "", "identity":
				r.Body = &bodyReadCloser{
					reader:   io.LimitReader(rawBody, maxBytes+1),
					maxBytes: maxBytes,
					metrics:  metrics,
					closers:  []io.Closer{rawBody},
				}
			case "gzip":
				gz, err := gzip.NewReader(rawBody)
				if err != nil {
					var maxErr *http.MaxBytesError
					if errors.As(err, &maxErr) {
						WriteJSONError(w, http.StatusRequestEntityTooLarge, "payload too large")
						return
					}
					WriteJSONError(w, http.StatusBadRequest, "invalid gzip payload")
					return
				}
				r.Body = &bodyReadCloser{
					reader:   io.LimitReader(gz, maxBytes+1),
					maxBytes: maxBytes,
					metrics:  metrics,
					closers:  []io.Closer{gz, rawBody},
				}
			default:
				WriteJSONError(w, http.StatusBadRequest, "unsupported Content-Encoding")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
