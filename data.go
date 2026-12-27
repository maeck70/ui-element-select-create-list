package main

import (
	"path/filepath"

	"select-create-list/internal/store"
)

const (
	catalogFilename        = "catalog.json"
	selectedFilename       = "selected.json"
	colorsCatalogFilename  = "colors.json"
	selectedColorsFilename = "selected_colors.json"
)

// dataFilePaths holds the JSON file paths backed by the local data directory.
type dataFilePaths struct {
	Catalog        string
	Selected       string
	ColorsCatalog  string
	SelectedColors string
}

func resolveDataFiles(dataDir string) dataFilePaths {
	return dataFilePaths{
		Catalog:        filepath.Join(dataDir, catalogFilename),
		Selected:       filepath.Join(dataDir, selectedFilename),
		ColorsCatalog:  filepath.Join(dataDir, colorsCatalogFilename),
		SelectedColors: filepath.Join(dataDir, selectedColorsFilename),
	}
}

func openStore(dataDir string) (*store.Store, error) {
	files := resolveDataFiles(dataDir)
	return store.New(
		files.Catalog,
		files.Selected,
		files.ColorsCatalog,
		files.SelectedColors,
	)
}
