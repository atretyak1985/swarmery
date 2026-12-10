package api

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serveGzip(t *testing.T, h http.HandlerFunc, path string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	gzipJSON(h).ServeHTTP(rec, req)
	return rec
}

func jsonHandler(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"v": body}, nil)
	}
}

func TestGzipJSON_CompressesJSONWhenAccepted(t *testing.T) {
	big := strings.Repeat("phase report ", 2000)
	rec := serveGzip(t, jsonHandler(big), "/api/epics", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", rec.Header().Get("Vary"))
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(plain), big) {
		t.Fatalf("decompressed body lost content (len %d)", len(plain))
	}
	if rec.Body.Len() >= len(plain)/4 {
		t.Fatalf("compressed %d bytes of %d — expected well under a quarter", rec.Body.Len(), len(plain))
	}
}

func TestGzipJSON_PassThrough(t *testing.T) {
	cases := []struct {
		name string
		path string
		hdr  map[string]string
		h    http.HandlerFunc
	}{
		{"no accept-encoding", "/api/epics", nil, jsonHandler("x")},
		{"gzip refused with q=0", "/api/epics", map[string]string{"Accept-Encoding": "gzip;q=0"}, jsonHandler("x")},
		{"not an api path", "/assets/app.js", map[string]string{"Accept-Encoding": "gzip"}, jsonHandler("x")},
		{"websocket upgrade", "/api/ws", map[string]string{"Accept-Encoding": "gzip", "Upgrade": "websocket"}, jsonHandler("x")},
		{"event stream", "/api/stream", map[string]string{"Accept-Encoding": "gzip"}, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: x\n\n")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := serveGzip(t, tc.h, tc.path, tc.hdr)
			if got := rec.Header().Get("Content-Encoding"); got != "" {
				t.Fatalf("Content-Encoding = %q, want none", got)
			}
			if rec.Body.Len() == 0 || rec.Body.Bytes()[0] == 0x1f {
				t.Fatalf("body looks compressed or empty: %q", rec.Body.String())
			}
		})
	}
}

func TestGzipJSON_ErrorStatusStillCompressedAndReadable(t *testing.T) {
	rec := serveGzip(t, func(w http.ResponseWriter, _ *http.Request) {
		writeClientErr(w, http.StatusConflict, "already running")
	}, "/api/epics/1/phases/2/run", map[string]string{"Accept-Encoding": "gzip"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	b, _ := io.ReadAll(zr)
	if !strings.Contains(string(b), "already running") {
		t.Fatalf("body = %q", b)
	}
}

func TestGzipJSON_FlushReachesClient(t *testing.T) {
	rec := serveGzip(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"a":1}`)
		http.NewResponseController(w).Flush() //nolint:errcheck
		if !recFlushed(w) {
			t.Error("underlying writer was not flushed")
		}
	}, "/api/x", map[string]string{"Accept-Encoding": "gzip"})
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("not compressed")
	}
}

// recFlushed reports whether the recorder under a gzip writer saw a Flush.
func recFlushed(w http.ResponseWriter) bool {
	if g, ok := w.(*gzipResponseWriter); ok {
		w = g.ResponseWriter
	}
	r, ok := w.(*httptest.ResponseRecorder)
	return ok && r.Flushed
}
