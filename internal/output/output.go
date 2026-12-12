// Package output writes the files a worker returned, converting contract paths
// (relative, forward slashes) to the host's form.
package output

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/natigen/natigen-cli/internal/contract"
)

// Write puts every file under dir. Paths are checked again here so that a
// worker can never write outside dir.
func Write(dir string, files []contract.File) error {
	for _, f := range files {
		if err := contract.CheckRelative(f.Path); err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(f.Content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Stale returns the contract paths whose file under dir is missing or differs.
func Stale(dir string, files []contract.File) ([]string, error) {
	var stale []string
	for _, f := range files {
		if err := contract.CheckRelative(f.Path); err != nil {
			return nil, err
		}
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil || !bytes.Equal(got, []byte(f.Content)) {
			stale = append(stale, f.Path)
		}
	}
	return stale, nil
}
