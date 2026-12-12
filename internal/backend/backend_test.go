package backend

import (
	"errors"
	"path/filepath"
	"testing"
)

func host(goos string, files map[string]bool, env map[string]string, onPath string) Host {
	return Host{
		GOOS:   goos,
		Getenv: func(k string) string { return env[k] },
		ExeDir: filepath.FromSlash("/opt/natigen/bin"),
		LookPath: func(name string) (string, error) {
			if onPath != "" {
				return onPath, nil
			}
			return "", errors.New("not found")
		},
		IsFile: func(p string) bool { return files[filepath.ToSlash(p)] },
	}
}

func TestParse(t *testing.T) {
	for in, want := range map[string]Backend{"kotlin": Kotlin, "dart": Dart, "Dart": Dart} {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := Parse("swift"); err == nil {
		t.Error("Parse(swift) succeeded")
	}
}

func TestNames(t *testing.T) {
	if Kotlin.BinaryName() != "natigen-kotlin" || Dart.EnvVar() != "NATIGEN_DART_BIN" || Kotlin.EnvVar() != "NATIGEN_KOTLIN_BIN" {
		t.Error("binary or environment variable names changed")
	}
}

func TestLocateOrder(t *testing.T) {
	all := map[string]bool{"/explicit/w": true, "/env/w": true, "/opt/natigen/bin/natigen-kotlin": true}
	env := map[string]string{"NATIGEN_KOTLIN_BIN": "/env/w"}
	if p, _, _ := Locate(Kotlin, "/explicit/w", host("linux", all, env, "/usr/bin/natigen-kotlin")); filepath.ToSlash(p) != "/explicit/w" {
		t.Errorf("explicit: %s", p)
	}
	if p, _, _ := Locate(Kotlin, "", host("linux", all, env, "")); filepath.ToSlash(p) != "/env/w" {
		t.Errorf("env: %s", p)
	}
	if p, _, _ := Locate(Kotlin, "", host("linux", all, nil, "")); filepath.ToSlash(p) != "/opt/natigen/bin/natigen-kotlin" {
		t.Errorf("next to the CLI: %s", p)
	}
	if p, _, _ := Locate(Kotlin, "", host("linux", nil, nil, "/usr/bin/natigen-kotlin")); p != "/usr/bin/natigen-kotlin" {
		t.Errorf("PATH: %s", p)
	}
	_, tried, err := Locate(Kotlin, "", host("linux", nil, nil, ""))
	if err == nil || len(tried) != 2 {
		t.Errorf("not found: %v, tried %v", err, tried)
	}
}

func TestLocateExplicitMissingDoesNotFallBack(t *testing.T) {
	all := map[string]bool{"/opt/natigen/bin/natigen-dart": true}
	if _, _, err := Locate(Dart, "/missing", host("linux", all, nil, "")); err == nil {
		t.Error("a missing --backend-path fell back to another binary")
	}
	env := map[string]string{"NATIGEN_DART_BIN": "/missing"}
	if _, _, err := Locate(Dart, "", host("linux", all, env, "")); err == nil {
		t.Error("a missing NATIGEN_DART_BIN fell back to another binary")
	}
}

func TestLocateWindowsExe(t *testing.T) {
	files := map[string]bool{"/opt/natigen/bin/natigen-dart.exe": true, "/env/w.exe": true}
	if p, _, _ := Locate(Dart, "", host("windows", files, nil, "")); filepath.ToSlash(p) != "/opt/natigen/bin/natigen-dart.exe" {
		t.Errorf("next to the CLI: %s", p)
	}
	if p, _, _ := Locate(Dart, "/env/w", host("windows", files, nil, "")); filepath.ToSlash(p) != "/env/w.exe" {
		t.Errorf("explicit without .exe: %s", p)
	}
	if _, _, err := Locate(Dart, "/env/w", host("linux", files, nil, "")); err == nil {
		t.Error(".exe was added on linux")
	}
}
