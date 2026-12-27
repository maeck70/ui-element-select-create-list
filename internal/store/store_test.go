package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func setupTestStore(t *testing.T) (*Store, string, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	catalogPath := filepath.Join(dir, "catalog.json")
	selectedPath := filepath.Join(dir, "selected.json")
	colorsCatalogPath := filepath.Join(dir, "colors.json")
	selectedColorsPath := filepath.Join(dir, "selected_colors.json")

	catalogJSON := `{
  "BMW": ["1-Series", "3-Series", "XM", "iX"],
  "Toyota": ["Camry", "RAV4"]
}`
	selectedJSON := `{
  "BMW": ["XM", "1-Series"],
  "Toyota": ["Camry"]
}`
	colorsJSON := `{
  "BMW": ["300 - Alpine White", "475 - Black Sapphire Metallic"],
  "Toyota": ["040 - Super White", "1G3 - Magnetic Gray Metallic"]
}`
	selectedColorsJSON := `{
  "BMW": {
    "1-Series": ["300 - Alpine White"]
  },
  "Toyota": {}
}`
	for path, content := range map[string]string{
		catalogPath:        catalogJSON,
		selectedPath:       selectedJSON,
		colorsCatalogPath:  colorsJSON,
		selectedColorsPath: selectedColorsJSON,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s, err := New(catalogPath, selectedPath, colorsCatalogPath, selectedColorsPath)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return s, catalogPath, selectedPath, colorsCatalogPath, selectedColorsPath
}

func TestStoreLifecycle(t *testing.T) {
	s, catalogPath, selectedPath, colorsPath, selColorsPath := setupTestStore(t)

	sel, avail, err := s.State("BMW")
	if err != nil {
		t.Fatalf("State(BMW) error = %v", err)
	}
	if !slices.Equal(sel, []string{"1-Series", "XM"}) {
		t.Fatalf("unexpected selected: %v", sel)
	}
	if !slices.Equal(avail, []string{"3-Series", "iX"}) {
		t.Fatalf("unexpected available: %v", avail)
	}

	res, err := s.Add("BMW", "  xm ")
	if err != nil {
		t.Fatalf("Add duplicate error = %v", err)
	}
	if res.Status != AddStatusAlreadySelected || res.Canonical != "XM" {
		t.Fatalf("expected already selected XM, got %+v", res)
	}

	res, err = s.Add("BMW", "ix")
	if err != nil {
		t.Fatalf("Add existing error = %v", err)
	}
	if res.Status != AddStatusSelectedExisting || res.Canonical != "iX" {
		t.Fatalf("expected selected existing iX, got %+v", res)
	}

	res, err = s.Add("BMW", "M2")
	if err != nil {
		t.Fatalf("Add new error = %v", err)
	}
	if res.Status != AddStatusAddedNew || res.Canonical != "M2" {
		t.Fatalf("expected added new M2, got %+v", res)
	}

	if err := s.Remove("BMW", "m2"); err != nil {
		t.Fatalf("Remove error = %v", err)
	}
	sel, avail, err = s.State("BMW")
	if err != nil {
		t.Fatalf("State after remove error = %v", err)
	}
	if !slices.Equal(sel, []string{"1-Series", "iX", "XM"}) {
		t.Fatalf("unexpected selected after remove: %v", sel)
	}
	if !slices.Equal(avail, []string{"3-Series", "M2"}) {
		t.Fatalf("expected M2 to remain available in catalog, got: %v", avail)
	}

	reloaded, err := New(catalogPath, selectedPath, colorsPath, selColorsPath)
	if err != nil {
		t.Fatalf("reload New() error = %v", err)
	}
	sel2, avail2, err := reloaded.State("BMW")
	if err != nil {
		t.Fatalf("reloaded State error = %v", err)
	}
	if !slices.Equal(sel, sel2) || !slices.Equal(avail, avail2) {
		t.Fatalf("reloaded state mismatch: got sel=%v avail=%v", sel2, avail2)
	}

	if err := reloaded.Select("BMW", "M2"); err != nil {
		t.Fatalf("Select error = %v", err)
	}
	sel3, _, err := reloaded.State("BMW")
	if err != nil {
		t.Fatalf("State after Select error = %v", err)
	}
	if !slices.Equal(sel3, []string{"1-Series", "iX", "M2", "XM"}) {
		t.Fatalf("unexpected selected after Select: %v", sel3)
	}
}

func TestColorStoreIsolationAndPersistence(t *testing.T) {
	s, catalogPath, selectedPath, colorsPath, selColorsPath := setupTestStore(t)

	// Initial BMW 1-Series color state.
	sel, avail, err := s.ColorState("BMW", "1-Series")
	if err != nil {
		t.Fatalf("ColorState error = %v", err)
	}
	if !slices.Equal(sel, []string{"300 - Alpine White"}) {
		t.Fatalf("unexpected selected colors: %v", sel)
	}
	if !slices.Equal(avail, []string{"475 - Black Sapphire Metallic"}) {
		t.Fatalf("unexpected available colors: %v", avail)
	}

	// Add a brand-new BMW color code.
	res, err := s.AddColor("BMW", "1-Series", "C31 - Portimao Blue Metallic")
	if err != nil {
		t.Fatalf("AddColor error = %v", err)
	}
	if res.Status != AddStatusAddedNew {
		t.Fatalf("expected AddStatusAddedNew, got %+v", res)
	}

	// Verify it appears as available for another BMW model (XM), NOT for Toyota (Camry).
	_, bmwXMAvail, err := s.ColorState("BMW", "XM")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(bmwXMAvail, "C31 - Portimao Blue Metallic") {
		t.Fatalf("expected new BMW color available for BMW XM, got %v", bmwXMAvail)
	}

	_, toyotaAvail, err := s.ColorState("Toyota", "Camry")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(toyotaAvail, "C31 - Portimao Blue Metallic") || slices.Contains(toyotaAvail, "300 - Alpine White") {
		t.Fatalf("BMW colors must not cross over to Toyota, got %v", toyotaAvail)
	}

	// Duplicate color add returns AddStatusAlreadySelected.
	res, err = s.AddColor("BMW", "1-Series", "300 - alpine white")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != AddStatusAlreadySelected || res.Canonical != "300 - Alpine White" {
		t.Fatalf("expected already selected 300 - Alpine White, got %+v", res)
	}

	// Select existing color from dropdown.
	if err := s.SelectColor("BMW", "1-Series", "475 - Black Sapphire Metallic"); err != nil {
		t.Fatal(err)
	}

	// Remove custom color keeps it in BMW catalog.
	if err := s.RemoveColor("BMW", "1-Series", "C31 - Portimao Blue Metallic"); err != nil {
		t.Fatal(err)
	}

	reloaded, err := New(catalogPath, selectedPath, colorsPath, selColorsPath)
	if err != nil {
		t.Fatal(err)
	}
	sel2, avail2, err := reloaded.ColorState("BMW", "1-Series")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sel2, []string{"300 - Alpine White", "475 - Black Sapphire Metallic"}) {
		t.Fatalf("unexpected reloaded selected colors: %v", sel2)
	}
	if !slices.Equal(avail2, []string{"C31 - Portimao Blue Metallic"}) {
		t.Fatalf("expected custom color to remain in BMW catalog: %v", avail2)
	}
}
