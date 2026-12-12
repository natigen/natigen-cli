package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/natigen/natigen-cli/internal/backend"
	"github.com/natigen/natigen-cli/internal/contract"
)

// binDir holds the fake worker under both backend names, with .exe on Windows.
var binDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "natigen-fakeworker")
	if err != nil {
		panic(err)
	}
	binDir = dir
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	for _, b := range backend.All {
		out := filepath.Join(dir, b.BinaryName()+exe)
		cmd := exec.Command("go", "build", "-o", out, "./testdata/fakeworker")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if msg, err := cmd.CombinedOutput(); err != nil {
			panic(fmt.Sprintf("building the fake worker: %v\n%s", err, msg))
		}
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func workerPath(b backend.Backend) string {
	p := filepath.Join(binDir, b.BinaryName())
	if runtime.GOOS == "windows" {
		p += ".exe"
	}
	return p
}

// hostWith is the real host, with nothing next to the CLI and PATH lookups only in binDir when withPath.
func hostWith(withPath bool) backend.Host {
	h := backend.CurrentHost(runtime.GOOS, func(string) (string, error) { return "", exec.ErrNotFound })
	h.ExeDir = ""
	h.Getenv = func(string) string { return "" }
	if withPath {
		h.LookPath = func(name string) (string, error) {
			p := filepath.Join(binDir, name)
			if runtime.GOOS == "windows" {
				p += ".exe"
			}
			if _, err := os.Stat(p); err != nil {
				return "", exec.ErrNotFound
			}
			return p, nil
		}
	}
	return h
}

func writeConfig(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	cfg := map[string]any{
		"name":   name,
		"output": "out",
		"platforms": map[string]any{
			"linux": map[string]any{"driver": "c", "headers": []string{"include/a.h"}, "compiler_options": []string{"-DX=1"}},
			"macos": map[string]any{"driver": "c", "headers": []string{"include/a.h"}, "sysroot": "/sdk"},
		},
	}
	data, _ := json.Marshal(cfg)
	p := filepath.Join(dir, "natigen.json")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func cli(t *testing.T, host backend.Host, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb, host)
	return code, out.String(), errb.String()
}

func TestBothBackendsReceiveTheSameRequest(t *testing.T) {
	var requests []string
	for _, b := range backend.All {
		cfg := writeConfig(t, "demo")
		code, _, stderr := cli(t, hostWith(false), "generate", "--backend", string(b), "--backend-path", workerPath(b), "--config", cfg)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", b, code, stderr)
		}
		if !strings.Contains(stderr, "include/a.h:1:1: warning: fake worker") {
			t.Errorf("%s: diagnostics not printed: %q", b, stderr)
		}
		base := filepath.Dir(cfg)
		got, err := os.ReadFile(filepath.Join(base, "out", "demo.txt"))
		if err != nil || string(got) != "linux\nmacos\n" {
			t.Fatalf("%s: demo.txt = %q, %v", b, got, err)
		}
		raw, err := os.ReadFile(filepath.Join(base, "out", "nested", "request.json"))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("\r")) || bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) || !bytes.HasSuffix(raw, []byte("\n")) {
			t.Errorf("%s: request bytes are not BOM-free LF JSON", b)
		}
		var req map[string]any
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		baseDir, _ := req["base_dir"].(string)
		if strings.Contains(baseDir, "\\") || baseDir != filepath.ToSlash(base) {
			t.Errorf("%s: base_dir = %q, want %q", b, baseDir, filepath.ToSlash(base))
		}
		if req["contract_version"] != float64(contract.Version) {
			t.Errorf("%s: contract_version = %v", b, req["contract_version"])
		}
		// The request must not depend on the backend: drop base_dir (a temp dir) and compare.
		requests = append(requests, strings.Replace(string(raw), baseDir, "BASE", 1))
	}
	if requests[0] != requests[1] {
		t.Errorf("kotlin and dart requests differ:\n%s\n%s", requests[0], requests[1])
	}
}

func TestPlatformFilter(t *testing.T) {
	cfg := writeConfig(t, "demo")
	code, _, stderr := cli(t, hostWith(false), "generate", "--backend", "kotlin", "--backend-path", workerPath(backend.Kotlin), "--config", cfg, "--platform", "linux")
	if code != 0 {
		t.Fatal(stderr)
	}
	got, _ := os.ReadFile(filepath.Join(filepath.Dir(cfg), "out", "demo.txt"))
	if string(got) != "linux\n" {
		t.Errorf("demo.txt = %q", got)
	}
	if code, _, _ := cli(t, hostWith(false), "generate", "--backend", "kotlin", "--backend-path", workerPath(backend.Kotlin), "--config", cfg, "--platform", "web"); code != contract.ExitBadRequest {
		t.Errorf("unknown --platform: exit %d", code)
	}
}

func TestExitCodeMapping(t *testing.T) {
	cases := map[string]int{
		"parse_error":              contract.ExitParseError,
		"unsupported":              contract.ExitUnsupported,
		"bad_json":                 contract.ExitProtocol,
		"bom":                      contract.ExitProtocol,
		"escape":                   contract.ExitProtocol,
		"backslash":                contract.ExitProtocol,
		"absolute":                 contract.ExitProtocol,
		"drive":                    contract.ExitProtocol,
		"crlf":                     contract.ExitProtocol,
		"bad_exit":                 contract.ExitProtocol,
		"wrong_version":            contract.ExitProtocol,
		"ok_with_error":            contract.ExitProtocol,
		"error_with_files":         contract.ExitProtocol,
		"error_without_diagnostic": contract.ExitProtocol,
		"unknown_field":            contract.ExitProtocol,
	}
	for _, b := range backend.All {
		for name, want := range cases {
			t.Run(string(b)+"/"+name, func(t *testing.T) {
				cfg := writeConfig(t, name)
				code, _, stderr := cli(t, hostWith(false), "generate", "--backend", string(b), "--backend-path", workerPath(b), "--config", cfg)
				if code != want {
					t.Errorf("exit %d, want %d; stderr: %s", code, want, stderr)
				}
				if _, err := os.Stat(filepath.Join(filepath.Dir(cfg), "out")); code != 0 && err == nil {
					t.Errorf("files were written on failure")
				}
				if _, err := os.Stat(filepath.Join(filepath.Dir(filepath.Dir(cfg)), "evil.txt")); err == nil {
					t.Errorf("a file escaped base_dir")
				}
			})
		}
	}
}

func TestUsageErrors(t *testing.T) {
	cfg := writeConfig(t, "demo")
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no command", nil, contract.ExitBadRequest},
		{"unknown command", []string{"frobnicate"}, contract.ExitBadRequest},
		{"missing backend", []string{"generate", "--config", cfg}, contract.ExitBadRequest},
		{"unknown backend", []string{"generate", "--backend", "swift", "--config", cfg}, contract.ExitBadRequest},
		{"positional header", []string{"generate", "--backend", "kotlin", "--config", cfg, "a.h"}, contract.ExitBadRequest},
		{"missing config", []string{"generate", "--backend", "kotlin", "--config", filepath.Join(t.TempDir(), "none.json")}, contract.ExitIO},
		{"missing binary", []string{"generate", "--backend", "kotlin", "--config", cfg}, contract.ExitNoBackend},
		{"bad backend path", []string{"generate", "--backend", "kotlin", "--backend-path", filepath.Join(t.TempDir(), "nope"), "--config", cfg}, contract.ExitNoBackend},
	}
	for _, c := range cases {
		if code, _, _ := cli(t, hostWith(false), c.args...); code != c.want {
			t.Errorf("%s: exit %d, want %d", c.name, code, c.want)
		}
	}
}

func TestInvalidConfigurations(t *testing.T) {
	for name, cfg := range map[string]string{
		"not json":          "{",
		"missing platforms": `{"name":"a","output":"out"}`,
		"unknown field":     `{"name":"a","output":"out","platforms":{},"extra":1}`,
		"unknown driver":    `{"name":"a","output":"out","platforms":{"linux":{"driver":"rust"}}}`,
		"sets version":      `{"contract_version":1,"name":"a","output":"out","platforms":{}}`,
		"sets base_dir":     `{"base_dir":"/x","name":"a","output":"out","platforms":{}}`,
	} {
		p := filepath.Join(t.TempDir(), "natigen.json")
		os.WriteFile(p, []byte(cfg), 0o644)
		if code, _, _ := cli(t, hostWith(false), "generate", "--backend", "dart", "--backend-path", workerPath(backend.Dart), "--config", p); code != contract.ExitBadRequest {
			t.Errorf("%s: exit %d, want 2", name, code)
		}
	}
}

func TestCheck(t *testing.T) {
	cfg := writeConfig(t, "demo")
	args := []string{"generate", "--backend", "dart", "--backend-path", workerPath(backend.Dart), "--config", cfg}
	if code, _, _ := cli(t, hostWith(false), append(args, "--check")...); code != contract.ExitStale {
		t.Errorf("--check before generating: exit %d, want 1", code)
	}
	if code, _, stderr := cli(t, hostWith(false), args...); code != 0 {
		t.Fatal(stderr)
	}
	if code, _, _ := cli(t, hostWith(false), append(args, "--check")...); code != 0 {
		t.Errorf("--check after generating: exit %d, want 0", code)
	}
	os.WriteFile(filepath.Join(filepath.Dir(cfg), "out", "demo.txt"), []byte("edited\n"), 0o644)
	if code, _, stderr := cli(t, hostWith(false), append(args, "--check")...); code != contract.ExitStale || !strings.Contains(stderr, "stale: out/demo.txt") {
		t.Errorf("--check after an edit: exit %d, stderr %q", code, stderr)
	}
}

func TestDiscoveryThroughEnvAndPath(t *testing.T) {
	cfg := writeConfig(t, "demo")
	h := hostWith(false)
	h.Getenv = func(k string) string {
		if k == "NATIGEN_DART_BIN" {
			return strings.TrimSuffix(workerPath(backend.Dart), ".exe") // .exe is resolved by the CLI
		}
		return ""
	}
	if code, _, stderr := cli(t, h, "generate", "--backend", "dart", "--config", cfg); code != 0 {
		t.Errorf("NATIGEN_DART_BIN: exit %d: %s", code, stderr)
	}
	if code, _, stderr := cli(t, hostWith(true), "generate", "--backend", "kotlin", "--config", cfg); code != 0 {
		t.Errorf("PATH: exit %d: %s", code, stderr)
	}
	code, out, _ := cli(t, hostWith(true), "backends")
	if code != 0 || !strings.Contains(out, "kotlin\t") || !strings.Contains(out, "dart\t") {
		t.Errorf("backends: exit %d, %q", code, out)
	}
}

func TestUsageNamesTheContractFlags(t *testing.T) {
	_, out, _ := cli(t, hostWith(false), "help")
	for _, flag := range []string{"--backend kotlin|dart", "--backend-path", "--config", "--platform", "--check"} {
		if !strings.Contains(out, flag) {
			t.Errorf("usage does not mention %s", flag)
		}
	}
}

// The reference worker itself: what a conforming backend does with bad input.
func TestFakeWorkerRejectsBadRequests(t *testing.T) {
	for name, tc := range map[string]struct {
		args  []string
		stdin string
	}{
		"invalid json":   {[]string{"--worker"}, "{"},
		"empty stdin":    {[]string{"--worker"}, ""},
		"wrong version":  {[]string{"--worker"}, `{"contract_version":2,"base_dir":"/x","name":"a","output":"o","platforms":{}}`},
		"relative base":  {[]string{"--worker"}, `{"contract_version":1,"base_dir":"x","name":"a","output":"o","platforms":{}}`},
		"missing flag":   {nil, "{}"},
		"extra argument": {[]string{"--worker", "x"}, "{}"},
		"huge garbage":   {[]string{"--worker"}, strings.Repeat("x", 4<<20)},
	} {
		cmd := exec.Command(workerPath(backend.Kotlin), tc.args...)
		cmd.Stdin = strings.NewReader(tc.stdin)
		out, _ := cmd.Output()
		if cmd.ProcessState.ExitCode() != contract.ExitBadRequest {
			t.Errorf("%s: exit %d, want 2", name, cmd.ProcessState.ExitCode())
			continue
		}
		resp, err := contract.ParseResponse(out)
		if err != nil || !resp.HasErrors() {
			t.Errorf("%s: response %q is not a valid error response: %v", name, out, err)
		}
	}
}
