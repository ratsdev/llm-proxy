// Embedded bundle tests: the console document, its assets and the converter
// fallback list the browser renders when the API is unavailable.

package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/ratsdev/llm-proxy/internal/convert"
)

// The console renders a fallback converter list when the API is unavailable, so
// the bundle and the Go registry must agree; otherwise an operator edits a
// provider with a converter the server would reject (or misses a new one).
func TestEmbeddedConsoleListsEveryConverter(t *testing.T) {
	t.Parallel()

	var bundle strings.Builder
	err := fs.WalkDir(assets, "js", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(name, ".js") {
			return err
		}
		data, readErr := fs.ReadFile(assets, name)
		if readErr != nil {
			return readErr
		}
		bundle.Write(data)
		return nil
	})
	if err != nil {
		t.Fatalf("read console modules: %v", err)
	}
	for _, definition := range convert.Definitions() {
		if !strings.Contains(bundle.String(), definition.ID) {
			t.Errorf("console bundle does not mention converter %q", definition.ID)
		}
	}
	for _, format := range convert.Formats() {
		if !strings.Contains(bundle.String(), string(format)) {
			t.Errorf("console bundle does not mention wire format %q", format)
		}
	}
}

// Every asset the document references must ship in the same embed FS; a typo
// here would otherwise surface as a 404 long after the binary was built.
func TestIndexReferencesEmbeddedAssets(t *testing.T) {
	t.Parallel()

	pattern := regexp.MustCompile(`(?:href|src)="/assets/([^"]+)"`)
	for _, match := range pattern.FindAllStringSubmatch(string(indexHTML), -1) {
		if _, err := fs.Stat(assets, match[1]); err != nil {
			t.Errorf("index.html references missing asset %q: %v", match[1], err)
		}
	}
}

func TestEmbeddedConsoleServesIndexAndAssets(t *testing.T) {
	t.Parallel()

	if !strings.Contains(string(indexHTML), "/assets/js/main.js") {
		t.Fatal("index.html does not load the console entry module")
	}
	for _, name := range []string{"js/main.js", "js/format.js", "css/base.css", "css/layout.css", "css/components.css", "css/views.css"} {
		if _, ok := assetETags[name]; !ok {
			t.Errorf("asset %q has no ETag entry", name)
		}
	}
}

// The console ships ETags, so a browser that already has an asset must be able
// to revalidate it instead of downloading the whole bundle again.
func TestAssetRevalidationReturnsNotModified(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	New().Register(mux)

	first := httptest.NewRecorder()
	mux.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/assets/js/main.js", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("asset status = %d, want %d", first.Code, http.StatusOK)
	}
	etag := first.Header().Get("etag")
	if etag == "" {
		t.Fatal("asset response is missing an etag")
	}

	request := httptest.NewRequest(http.MethodGet, "/assets/js/main.js", nil)
	request.Header.Set("If-None-Match", etag)
	cached := httptest.NewRecorder()
	mux.ServeHTTP(cached, request)
	if cached.Code != http.StatusNotModified {
		t.Fatalf("revalidation status = %d, want %d", cached.Code, http.StatusNotModified)
	}
}
