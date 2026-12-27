package store

import (
	"fmt"
	"slices"
	"strings"
)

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
