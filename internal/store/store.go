package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

var (
	ErrUnknownMake  = errors.New("unknown car make")
	ErrUnknownModel = errors.New("unknown model")
	ErrUnknownColor = errors.New("unknown color code")
)

type AddStatus int

const (
	AddStatusAddedNew AddStatus = iota
	AddStatusSelectedExisting
	AddStatusAlreadySelected
	AddStatusEmpty
)

type AddResult struct {
	Status    AddStatus
	Canonical string
}

type Store struct {
	mu                 sync.RWMutex
	catalogPath        string
	selectedPath       string
	colorsCatalogPath  string
	selectedColorsPath string
	catalog            map[string][]string
	selected           map[string][]string
	colorsCatalog      map[string][]string
	selectedColors     map[string]map[string][]string
}

func New(catalogPath, selectedPath, colorsCatalogPath, selectedColorsPath string) (*Store, error) {
	catalog, err := readJSONMap(catalogPath, false)
	if err != nil {
		return nil, fmt.Errorf("load catalog %q: %w", catalogPath, err)
	}
	selected, err := readJSONMap(selectedPath, true)
	if err != nil {
		return nil, fmt.Errorf("load selected %q: %w", selectedPath, err)
	}
	colorsCatalog, err := readJSONMap(colorsCatalogPath, true)
	if err != nil {
		return nil, fmt.Errorf("load colors catalog %q: %w", colorsCatalogPath, err)
	}
	selectedColors, err := readJSONNestedMap(selectedColorsPath, true)
	if err != nil {
		return nil, fmt.Errorf("load selected colors %q: %w", selectedColorsPath, err)
	}

	for makeName, models := range catalog {
		catalog[makeName] = normalizeList(models)
	}

	normalizedSelected := make(map[string][]string, len(catalog))
	normalizedColorsCatalog := make(map[string][]string, len(catalog))
	normalizedSelectedColors := make(map[string]map[string][]string, len(catalog))

	for makeName := range catalog {
		items := normalizeList(selected[makeName])
		for _, item := range items {
			if _, ok := findCaseInsensitive(catalog[makeName], item); !ok {
				catalog[makeName] = append(catalog[makeName], item)
			}
		}
		catalog[makeName] = normalizeList(catalog[makeName])
		normalizedSelected[makeName] = items

		makeColors := normalizeList(colorsCatalog[makeName])
		makeSelectedColors := make(map[string][]string)
		for modelName, modelColors := range selectedColors[makeName] {
			canonicalModel := modelName
			if c, ok := findCaseInsensitive(catalog[makeName], modelName); ok {
				canonicalModel = c
			}
			normColors := normalizeList(modelColors)
			for _, color := range normColors {
				if _, ok := findCaseInsensitive(makeColors, color); !ok {
					makeColors = append(makeColors, color)
				}
			}
			makeSelectedColors[canonicalModel] = normColors
		}
		normalizedColorsCatalog[makeName] = normalizeList(makeColors)
		normalizedSelectedColors[makeName] = makeSelectedColors
	}

	return &Store{
		catalogPath:        catalogPath,
		selectedPath:       selectedPath,
		colorsCatalogPath:  colorsCatalogPath,
		selectedColorsPath: selectedColorsPath,
		catalog:            catalog,
		selected:           normalizedSelected,
		colorsCatalog:      normalizedColorsCatalog,
		selectedColors:     normalizedSelectedColors,
	}, nil
}

func (s *Store) Makes() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	makes := make([]string, 0, len(s.catalog))
	for m := range s.catalog {
		makes = append(makes, m)
	}
	sortAlpha(makes)
	return makes
}

func (s *Store) HasMake(makeName string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.catalog[makeName]
	return ok
}

// FindSelectedModel checks if a model is currently in the make's selected list
// and returns its canonical name.
func (s *Store) FindSelectedModel(makeName, modelName string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return findCaseInsensitive(s.selected[makeName], strings.TrimSpace(modelName))
}

func (s *Store) State(makeName string) (selected []string, available []string, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	catalogModels, ok := s.catalog[makeName]
	if !ok {
		return nil, nil, fmt.Errorf("%w: %s", ErrUnknownMake, makeName)
	}

	sel := slices.Clone(s.selected[makeName])
	sortAlpha(sel)

	selectedSet := make(map[string]struct{}, len(sel))
	for _, item := range sel {
		selectedSet[strings.ToLower(item)] = struct{}{}
	}

	avail := make([]string, 0, len(catalogModels))
	for _, item := range catalogModels {
		if _, exists := selectedSet[strings.ToLower(item)]; !exists {
			avail = append(avail, item)
		}
	}
	sortAlpha(avail)

	return sel, avail, nil
}

// Add handles creating a new model or auto-selecting an existing catalog model.
func (s *Store) Add(makeName, rawValue string) (AddResult, error) {
	trimmed := strings.TrimSpace(rawValue)
	if trimmed == "" {
		return AddResult{Status: AddStatusEmpty}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	catalogModels, ok := s.catalog[makeName]
	if !ok {
		return AddResult{}, fmt.Errorf("%w: %s", ErrUnknownMake, makeName)
	}

	if existing, found := findCaseInsensitive(s.selected[makeName], trimmed); found {
		return AddResult{Status: AddStatusAlreadySelected, Canonical: existing}, nil
	}

	if canonical, found := findCaseInsensitive(catalogModels, trimmed); found {
		nextSelected := append(slices.Clone(s.selected[makeName]), canonical)
		sortAlpha(nextSelected)

		nextSelectedMap := cloneMap(s.selected)
		nextSelectedMap[makeName] = nextSelected
		if err := writeJSONAtomic(s.selectedPath, nextSelectedMap); err != nil {
			return AddResult{}, err
		}
		s.selected = nextSelectedMap
		return AddResult{Status: AddStatusSelectedExisting, Canonical: canonical}, nil
	}

	nextCatalog := append(slices.Clone(catalogModels), trimmed)
	sortAlpha(nextCatalog)
	nextCatalogMap := cloneMap(s.catalog)
	nextCatalogMap[makeName] = nextCatalog

	nextSelected := append(slices.Clone(s.selected[makeName]), trimmed)
	sortAlpha(nextSelected)
	nextSelectedMap := cloneMap(s.selected)
	nextSelectedMap[makeName] = nextSelected

	if err := writeJSONAtomic(s.catalogPath, nextCatalogMap); err != nil {
		return AddResult{}, err
	}
	if err := writeJSONAtomic(s.selectedPath, nextSelectedMap); err != nil {
		_ = writeJSONAtomic(s.catalogPath, s.catalog)
		return AddResult{}, err
	}

	s.catalog = nextCatalogMap
	s.selected = nextSelectedMap
	return AddResult{Status: AddStatusAddedNew, Canonical: trimmed}, nil
}

// Select selects an existing model from the catalog into the selected list.
func (s *Store) Select(makeName, rawValue string) error {
	trimmed := strings.TrimSpace(rawValue)
	if trimmed == "" {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	catalogModels, ok := s.catalog[makeName]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownMake, makeName)
	}

	canonical, found := findCaseInsensitive(catalogModels, trimmed)
	if !found {
		return fmt.Errorf("%w: %s", ErrUnknownModel, trimmed)
	}

	if _, already := findCaseInsensitive(s.selected[makeName], canonical); already {
		return nil
	}

	nextSelected := append(slices.Clone(s.selected[makeName]), canonical)
	sortAlpha(nextSelected)
	nextSelectedMap := cloneMap(s.selected)
	nextSelectedMap[makeName] = nextSelected

	if err := writeJSONAtomic(s.selectedPath, nextSelectedMap); err != nil {
		return err
	}
	s.selected = nextSelectedMap
	return nil
}

// Remove removes a model from the selected list while keeping it in the catalog.
func (s *Store) Remove(makeName, rawValue string) error {
	trimmed := strings.TrimSpace(rawValue)
	if trimmed == "" {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.catalog[makeName]; !ok {
		return fmt.Errorf("%w: %s", ErrUnknownMake, makeName)
	}

	current := s.selected[makeName]
	nextSelected := make([]string, 0, len(current))
	removed := false
	for _, item := range current {
		if strings.EqualFold(item, trimmed) {
			removed = true
			continue
		}
		nextSelected = append(nextSelected, item)
	}
	if !removed {
		return nil
	}

	sortAlpha(nextSelected)
	nextSelectedMap := cloneMap(s.selected)
	nextSelectedMap[makeName] = nextSelected

	if err := writeJSONAtomic(s.selectedPath, nextSelectedMap); err != nil {
		return err
	}
	s.selected = nextSelectedMap
	return nil
}

// ColorState returns the selected color codes for (makeName, modelName) and the
// remaining available color codes from makeName's color catalog.
func (s *Store) ColorState(makeName, modelName string) (selected []string, available []string, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	catalogModels, ok := s.catalog[makeName]
	if !ok {
		return nil, nil, fmt.Errorf("%w: %s", ErrUnknownMake, makeName)
	}
	canonicalModel, found := findCaseInsensitive(catalogModels, strings.TrimSpace(modelName))
	if !found {
		return nil, nil, fmt.Errorf("%w: %s", ErrUnknownModel, modelName)
	}

	makeColors := s.colorsCatalog[makeName]
	sel := slices.Clone(s.selectedColors[makeName][canonicalModel])
	sortAlpha(sel)

	selectedSet := make(map[string]struct{}, len(sel))
	for _, c := range sel {
		selectedSet[strings.ToLower(c)] = struct{}{}
	}

	avail := make([]string, 0, len(makeColors))
	for _, c := range makeColors {
		if _, exists := selectedSet[strings.ToLower(c)]; !exists {
			avail = append(avail, c)
		}
	}
	sortAlpha(avail)

	return sel, avail, nil
}

// AddColor adds a new color code (make-specific) or auto-selects an existing
// color code from that make's color catalog for the given model.
func (s *Store) AddColor(makeName, modelName, rawValue string) (AddResult, error) {
	trimmed := strings.TrimSpace(rawValue)
	if trimmed == "" {
		return AddResult{Status: AddStatusEmpty}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	catalogModels, ok := s.catalog[makeName]
	if !ok {
		return AddResult{}, fmt.Errorf("%w: %s", ErrUnknownMake, makeName)
	}
	canonicalModel, found := findCaseInsensitive(catalogModels, strings.TrimSpace(modelName))
	if !found {
		return AddResult{}, fmt.Errorf("%w: %s", ErrUnknownModel, modelName)
	}

	currentSelected := s.selectedColors[makeName][canonicalModel]
	if existing, already := findCaseInsensitive(currentSelected, trimmed); already {
		return AddResult{Status: AddStatusAlreadySelected, Canonical: existing}, nil
	}

	makeColors := s.colorsCatalog[makeName]
	if canonicalColor, exists := findCaseInsensitive(makeColors, trimmed); exists {
		nextModelColors := append(slices.Clone(currentSelected), canonicalColor)
		sortAlpha(nextModelColors)

		nextSelectedColors := cloneNestedMap(s.selectedColors)
		if nextSelectedColors[makeName] == nil {
			nextSelectedColors[makeName] = map[string][]string{}
		}
		nextSelectedColors[makeName][canonicalModel] = nextModelColors

		if err := writeJSONAtomic(s.selectedColorsPath, nextSelectedColors); err != nil {
			return AddResult{}, err
		}
		s.selectedColors = nextSelectedColors
		return AddResult{Status: AddStatusSelectedExisting, Canonical: canonicalColor}, nil
	}

	nextMakeColors := append(slices.Clone(makeColors), trimmed)
	sortAlpha(nextMakeColors)
	nextColorsCatalog := cloneMap(s.colorsCatalog)
	nextColorsCatalog[makeName] = nextMakeColors

	nextModelColors := append(slices.Clone(currentSelected), trimmed)
	sortAlpha(nextModelColors)
	nextSelectedColors := cloneNestedMap(s.selectedColors)
	if nextSelectedColors[makeName] == nil {
		nextSelectedColors[makeName] = map[string][]string{}
	}
	nextSelectedColors[makeName][canonicalModel] = nextModelColors

	if err := writeJSONAtomic(s.colorsCatalogPath, nextColorsCatalog); err != nil {
		return AddResult{}, err
	}
	if err := writeJSONAtomic(s.selectedColorsPath, nextSelectedColors); err != nil {
		_ = writeJSONAtomic(s.colorsCatalogPath, s.colorsCatalog)
		return AddResult{}, err
	}

	s.colorsCatalog = nextColorsCatalog
	s.selectedColors = nextSelectedColors
	return AddResult{Status: AddStatusAddedNew, Canonical: trimmed}, nil
}

// SelectColor selects an existing color code from makeName's color catalog for modelName.
func (s *Store) SelectColor(makeName, modelName, rawValue string) error {
	trimmed := strings.TrimSpace(rawValue)
	if trimmed == "" {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	catalogModels, ok := s.catalog[makeName]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownMake, makeName)
	}
	canonicalModel, found := findCaseInsensitive(catalogModels, strings.TrimSpace(modelName))
	if !found {
		return fmt.Errorf("%w: %s", ErrUnknownModel, modelName)
	}

	canonicalColor, found := findCaseInsensitive(s.colorsCatalog[makeName], trimmed)
	if !found {
		return fmt.Errorf("%w: %s", ErrUnknownColor, trimmed)
	}

	currentSelected := s.selectedColors[makeName][canonicalModel]
	if _, already := findCaseInsensitive(currentSelected, canonicalColor); already {
		return nil
	}

	nextModelColors := append(slices.Clone(currentSelected), canonicalColor)
	sortAlpha(nextModelColors)
	nextSelectedColors := cloneNestedMap(s.selectedColors)
	if nextSelectedColors[makeName] == nil {
		nextSelectedColors[makeName] = map[string][]string{}
	}
	nextSelectedColors[makeName][canonicalModel] = nextModelColors

	if err := writeJSONAtomic(s.selectedColorsPath, nextSelectedColors); err != nil {
		return err
	}
	s.selectedColors = nextSelectedColors
	return nil
}

// RemoveColor removes a color code from (makeName, modelName) while keeping it in makeName's catalog.
func (s *Store) RemoveColor(makeName, modelName, rawValue string) error {
	trimmed := strings.TrimSpace(rawValue)
	if trimmed == "" {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	catalogModels, ok := s.catalog[makeName]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownMake, makeName)
	}
	canonicalModel, found := findCaseInsensitive(catalogModels, strings.TrimSpace(modelName))
	if !found {
		return fmt.Errorf("%w: %s", ErrUnknownModel, modelName)
	}

	current := s.selectedColors[makeName][canonicalModel]
	nextModelColors := make([]string, 0, len(current))
	removed := false
	for _, item := range current {
		if strings.EqualFold(item, trimmed) {
			removed = true
			continue
		}
		nextModelColors = append(nextModelColors, item)
	}
	if !removed {
		return nil
	}

	sortAlpha(nextModelColors)
	nextSelectedColors := cloneNestedMap(s.selectedColors)
	if nextSelectedColors[makeName] == nil {
		nextSelectedColors[makeName] = map[string][]string{}
	}
	nextSelectedColors[makeName][canonicalModel] = nextModelColors

	if err := writeJSONAtomic(s.selectedColorsPath, nextSelectedColors); err != nil {
		return err
	}
	s.selectedColors = nextSelectedColors
	return nil
}

func readJSONMap(path string, allowMissing bool) (map[string][]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if allowMissing && errors.Is(err, os.ErrNotExist) {
			return map[string][]string{}, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return map[string][]string{}, nil
	}
	var data map[string][]string
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string][]string{}
	}
	return data, nil
}

func readJSONNestedMap(path string, allowMissing bool) (map[string]map[string][]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if allowMissing && errors.Is(err, os.ErrNotExist) {
			return map[string]map[string][]string{}, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return map[string]map[string][]string{}, nil
	}
	var data map[string]map[string][]string
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data == nil {
		data = map[string]map[string][]string{}
	}
	return data, nil
}

func writeJSONAtomic(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".tmp-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func normalizeList(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		t := strings.TrimSpace(item)
		if t == "" {
			continue
		}
		key := strings.ToLower(t)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	sortAlpha(out)
	return out
}

func findCaseInsensitive(items []string, target string) (string, bool) {
	for _, item := range items {
		if strings.EqualFold(item, target) {
			return item, true
		}
	}
	return "", false
}

func sortAlpha(items []string) {
	slices.SortFunc(items, func(a, b string) int {
		la, lb := strings.ToLower(a), strings.ToLower(b)
		if la != lb {
			return strings.Compare(la, lb)
		}
		return strings.Compare(a, b)
	})
}

func cloneMap(src map[string][]string) map[string][]string {
	dst := make(map[string][]string, len(src))
	for k, v := range src {
		dst[k] = slices.Clone(v)
	}
	return dst
}

func cloneNestedMap(src map[string]map[string][]string) map[string]map[string][]string {
	dst := make(map[string]map[string][]string, len(src))
	for makeName, models := range src {
		inner := make(map[string][]string, len(models))
		for modelName, items := range models {
			inner[modelName] = slices.Clone(items)
		}
		dst[makeName] = inner
	}
	return dst
}
