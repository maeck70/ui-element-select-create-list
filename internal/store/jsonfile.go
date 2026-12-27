package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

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
