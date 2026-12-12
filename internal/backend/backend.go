// Package backend names the natigen backends and finds their worker binaries.
// Both backends are started the same way; only the binary differs.
package backend

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Backend identifies a natigen generation module.
type Backend string

const (
	Kotlin Backend = "kotlin" // natigen/natigen-kotlin
	Dart   Backend = "dart"   // natigen/natigen-dart
)

// All lists the backends in a stable order.
var All = []Backend{Kotlin, Dart}

// Parse maps a --backend value to a Backend.
func Parse(s string) (Backend, error) {
	for _, b := range All {
		if string(b) == strings.ToLower(s) {
			return b, nil
		}
	}
	return "", fmt.Errorf("unknown backend %q (want kotlin or dart)", s)
}

// BinaryName is the worker binary's base name without an OS suffix.
func (b Backend) BinaryName() string { return "natigen-" + string(b) }

// EnvVar names the environment variable that may hold the worker binary path.
func (b Backend) EnvVar() string { return "NATIGEN_" + strings.ToUpper(string(b)) + "_BIN" }

// Host is what Locate needs from the machine; tests replace it.
type Host struct {
	GOOS     string
	Getenv   func(string) string
	ExeDir   string                       // directory of the running natigen-cli
	LookPath func(string) (string, error) // PATH search
	IsFile   func(string) bool
}

// exeName adds ".exe" on Windows; this is the only OS difference in invocation.
func (h Host) exeName(name string) string {
	if h.GOOS == "windows" && !strings.EqualFold(filepath.Ext(name), ".exe") {
		return name + ".exe"
	}
	return name
}

// file accepts p as given, or p plus ".exe" on Windows.
func (h Host) file(p string) (string, bool) {
	if h.IsFile(p) {
		return p, true
	}
	if q := h.exeName(p); q != p && h.IsFile(q) {
		return q, true
	}
	return "", false
}

// Locate finds the worker binary: --backend-path, then the backend's environment
// variable, then next to natigen-cli, then PATH. It returns every place it looked.
func Locate(b Backend, explicit string, h Host) (string, []string, error) {
	var tried []string
	if explicit != "" {
		tried = append(tried, explicit)
		if p, ok := h.file(explicit); ok {
			return p, tried, nil
		}
		return "", tried, fmt.Errorf("--backend-path %s is not a file", explicit)
	}
	if v := h.Getenv(b.EnvVar()); v != "" {
		tried = append(tried, b.EnvVar()+"="+v)
		if p, ok := h.file(v); ok {
			return p, tried, nil
		}
		return "", tried, fmt.Errorf("%s=%s is not a file", b.EnvVar(), v)
	}
	if h.ExeDir != "" {
		p := filepath.Join(h.ExeDir, h.exeName(b.BinaryName()))
		tried = append(tried, p)
		if h.IsFile(p) {
			return p, tried, nil
		}
	}
	tried = append(tried, "PATH: "+h.exeName(b.BinaryName()))
	if p, err := h.LookPath(b.BinaryName()); err == nil {
		return p, tried, nil
	}
	return "", tried, fmt.Errorf("worker binary %s not found", b.BinaryName())
}

// CurrentHost describes the running machine.
func CurrentHost(goos string, lookPath func(string) (string, error)) Host {
	dir := ""
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	return Host{
		GOOS:     goos,
		Getenv:   os.Getenv,
		ExeDir:   dir,
		LookPath: lookPath,
		IsFile: func(p string) bool {
			st, err := os.Stat(p)
			return err == nil && st.Mode().IsRegular()
		},
	}
}
