package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"select-create-list/internal/store"
)

func newTestApp(t *testing.T) (*app, string, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	catalogPath := filepath.Join(dir, "catalog.json")
	selectedPath := filepath.Join(dir, "selected.json")
	colorsPath := filepath.Join(dir, "colors.json")
	selectedColorsPath := filepath.Join(dir, "selected_colors.json")

	files := map[string]string{
		catalogPath: `{
  "BMW": ["1-Series", "2-Series", "M3"],
  "Ford": ["Bronco", "Mustang Mach-E"]
}`,
		selectedPath: `{
  "BMW": ["1-Series"],
  "Ford": []
}`,
		colorsPath: `{
  "BMW": ["300 - Alpine White", "475 - Black Sapphire Metallic"],
  "Ford": ["YZ - Oxford White", "UM - Agate Black Metallic"]
}`,
		selectedColorsPath: `{
  "BMW": {
    "1-Series": ["300 - Alpine White"]
  },
  "Ford": {}
}`,
	}
	for p, content := range files {
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s, err := store.New(catalogPath, selectedPath, colorsPath, selectedColorsPath)
	if err != nil {
		t.Fatal(err)
	}
	return &app{store: s}, catalogPath, selectedPath, colorsPath, selectedColorsPath
}

func TestHTTPWorkflow(t *testing.T) {
	a, catalogPath, selectedPath, colorsPath, selectedColorsPath := newTestApp(t)
	mux := a.routes()

	// 1. Full page render defaults to BMW without color panel open.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "1-Series") || !strings.Contains(body, "M3") {
		t.Fatalf("GET / missing expected BMW models")
	}
	if strings.Contains(body, "Color Codes") {
		t.Fatalf("expected color panel closed until a model is clicked")
	}

	// 2. Clicking a BMW model opens the second SelectCreateList to the right.
	req = httptest.NewRequest(http.MethodGet, "/?make=BMW&model=1-Series", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", workspaceID)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /?make=BMW&model=1-Series status = %d", rec.Code)
	}
	body = rec.Body.String()
	if strings.Contains(body, "<html") {
		t.Fatalf("expected workspace fragment only")
	}
	if !strings.Contains(body, "1-Series Color Codes") || !strings.Contains(body, "300 - Alpine White") || !strings.Contains(body, "475 - Black Sapphire Metallic") {
		t.Fatalf("expected BMW color panel open with BMW colors, got: %s", body)
	}
	if strings.Contains(body, "YZ - Oxford White") {
		t.Fatalf("Ford colors must not appear under BMW")
	}

	// 3. Add a custom BMW color code and select an existing BMW color code.
	form := url.Values{"value": {"C4G - Isle of Man Green"}}
	req = httptest.NewRequest(http.MethodPost, "/makes/BMW/models/1-Series/colors", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST add color status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Remove C4G - Isle of Man Green") {
		t.Fatalf("expected custom BMW color in selected color list")
	}

	// Duplicate BMW color code shows inline notice.
	form = url.Values{"value": {"c4g - isle of man green"}}
	req = httptest.NewRequest(http.MethodPost, "/makes/BMW/models/1-Series/colors", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "already in the list") {
		t.Fatalf("expected duplicate color notice")
	}

	// Remove the custom BMW color code -> remains in BMW dropdown.
	req = httptest.NewRequest(http.MethodDelete, "/makes/BMW/models/1-Series/colors?value="+url.QueryEscape("C4G - Isle of Man Green"), nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE color status = %d", rec.Code)
	}
	body = rec.Body.String()
	if strings.Contains(body, "Remove C4G - Isle of Man Green") || !strings.Contains(body, "C4G - Isle of Man Green") {
		t.Fatalf("expected removed custom color to return to dropdown")
	}

	// 4. Removing the currently active model closes the color panel via OOB swap.
	req = httptest.NewRequest(http.MethodDelete, "/makes/BMW/models?activeModel=1-Series&value=1-Series", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE active model status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `hx-swap-oob="outerHTML"`) {
		t.Fatalf("expected OOB swap to close color panel when removing active model")
	}
	if rec.Header().Get("HX-Push-Url") != "/?make=BMW" {
		t.Fatalf("expected HX-Push-Url /?make=BMW, got %q", rec.Header().Get("HX-Push-Url"))
	}

	// 5. Switch to Ford, select model with spaces ("Mustang Mach-E"), and pick a Ford color.
	form = url.Values{"value": {"Mustang Mach-E"}}
	req = httptest.NewRequest(http.MethodPost, "/makes/Ford/models/select", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST select Ford model status = %d", rec.Code)
	}

	form = url.Values{"value": {"YZ - Oxford White"}}
	req = httptest.NewRequest(http.MethodPost, "/makes/Ford/models/Mustang%20Mach-E/colors/select", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST select Ford color status = %d", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, "Remove YZ - Oxford White") {
		t.Fatalf("expected YZ - Oxford White selected for Mustang Mach-E")
	}
	if strings.Contains(body, "C4G - Isle of Man Green") || strings.Contains(body, "300 - Alpine White") {
		t.Fatalf("BMW colors must not cross over into Ford")
	}

	// 6. Verify all JSON files persisted properly.
	for _, check := range []struct {
		path string
		want string
	}{
		{catalogPath, "Mustang Mach-E"},
		{selectedPath, "Mustang Mach-E"},
		{colorsPath, "C4G - Isle of Man Green"},
		{selectedColorsPath, "YZ - Oxford White"},
	} {
		raw, err := os.ReadFile(check.path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), check.want) {
			t.Fatalf("expected %q in %s, got: %s", check.want, check.path, string(raw))
		}
	}

	// 7. Static assets served properly.
	for _, asset := range []string{
		"/static/app.css",
		"/static/htmx.min.js",
		"/static/selectcreatelist/selectcreatelist.css",
	} {
		req = httptest.NewRequest(http.MethodGet, asset, nil)
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("GET %s failed: status=%d len=%d", asset, rec.Code, rec.Body.Len())
		}
	}
}
