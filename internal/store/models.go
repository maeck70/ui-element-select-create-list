package store

import (
	"fmt"
	"slices"
	"strings"
)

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
