package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
)

// pathFields are the request fields that hold file system paths, per platform
// or at the top level. Their values are converted to forward slashes.
var (
	topPathFields      = []string{"output"}
	platformPathFields = []string{"headers", "sysroot", "framework_paths", "xml", "sources"}
)

// BuildRequest turns a configuration document (the request without
// contract_version and base_dir) into request bytes: it adds both fields,
// keeps only the selected platforms (all when none are given), converts path
// fields with filepath.ToSlash and validates the result against the schema.
func BuildRequest(config []byte, baseDir string, platforms []string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(config))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("configuration: %w", err)
	}
	if doc == nil {
		return nil, fmt.Errorf("configuration: not a JSON object")
	}
	for _, k := range []string{"contract_version", "base_dir"} {
		if _, ok := doc[k]; ok {
			return nil, fmt.Errorf("configuration: %q is set by natigen-cli and must not be in the file", k)
		}
	}
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	doc["contract_version"] = Version
	doc["base_dir"] = filepath.ToSlash(abs)
	for _, k := range topPathFields {
		slash(doc, k)
	}
	if f, ok := doc["facade"].(map[string]any); ok {
		slash(f, "library")
	}
	if ps, ok := doc["platforms"].(map[string]any); ok {
		if len(platforms) > 0 {
			keep := map[string]bool{}
			for _, p := range platforms {
				if _, ok := ps[p]; !ok {
					return nil, fmt.Errorf("--platform %s is not in the configuration (has %v)", p, keys(ps))
				}
				keep[p] = true
			}
			for k := range ps {
				if !keep[k] {
					delete(ps, k)
				}
			}
		}
		for _, p := range ps {
			if pm, ok := p.(map[string]any); ok {
				for _, k := range platformPathFields {
					slash(pm, k)
				}
				if b, ok := pm["build"].(map[string]any); ok {
					slash(b, "sources")
				}
			}
		}
	}
	data, err := Encode(doc)
	if err != nil {
		return nil, err
	}
	if err := ValidateRequest(data); err != nil {
		return nil, fmt.Errorf("request does not match schema/request.schema.json: %w", err)
	}
	return data, nil
}

func slash(m map[string]any, key string) {
	switch v := m[key].(type) {
	case string:
		m[key] = filepath.ToSlash(v)
	case []any:
		for i, x := range v {
			if s, ok := x.(string); ok {
				v[i] = filepath.ToSlash(s)
			}
		}
	}
}

func keys(m map[string]any) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
