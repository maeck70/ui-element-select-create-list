package store

import (
	"errors"
	"fmt"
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
