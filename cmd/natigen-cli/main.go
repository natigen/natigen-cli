// Command natigen-cli generates native bindings from C, C++ and other
// platform headers by delegating to a natigen backend module loaded via FFI.
//
// This is a scaffold: FFI loading and generation are not implemented yet.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

// Backend identifies a natigen generation module.
type Backend string

const (
	BackendKotlin Backend = "kotlin" // natigen/natigen-kotlin
	BackendDart   Backend = "dart"   // natigen/natigen-dart
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

var errNotImplemented = errors.New("not implemented yet (scaffold)")

func parseBackend(s string) (Backend, error) {
	switch Backend(strings.ToLower(s)) {
	case BackendKotlin:
		return BackendKotlin, nil
	case BackendDart:
		return BackendDart, nil
	default:
		return "", fmt.Errorf("unknown backend %q (want %q or %q)", s, BackendKotlin, BackendDart)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `natigen-cli - generate bindings from native headers via natigen modules

Usage:
  natigen-cli <command> [flags]

Commands:
  generate    Parse headers and generate bindings with the selected backend
  backends    List known backends
  version     Print version

Run 'natigen-cli generate -h' for generate flags.
`)
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return exitUsage
	}
	switch args[0] {
	case "generate":
		return runGenerate(args[1:])
	case "backends":
		fmt.Println(BackendKotlin)
		fmt.Println(BackendDart)
		return exitOK
	case "version":
		fmt.Println("natigen-cli 0.0.0-dev")
		return exitOK
	case "-h", "--help", "help":
		usage()
		return exitOK
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage()
		return exitUsage
	}
}

func runGenerate(args []string) int {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	backendFlag := fs.String("backend", string(BackendKotlin), "backend module: kotlin | dart")
	out := fs.String("o", "out", "output directory")
	lang := fs.String("lang", "c", "header language: c | c++ | objc")
	target := fs.String("target", "", "target platform triple (default: host)")
	lib := fs.String("lib", "", "path to the backend shared library (default: search next to the binary)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	backend, err := parseBackend(*backendFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}
	headers := fs.Args()
	if len(headers) == 0 {
		fmt.Fprintln(os.Stderr, "generate: at least one header is required")
		return exitUsage
	}
	fmt.Fprintf(os.Stderr, "backend=%s lang=%s target=%q lib=%q out=%s headers=%v\n",
		backend, *lang, *target, *lib, *out, headers)
	// TODO: load the backend shared library via cgo (dlopen / LoadLibrary)
	// and call its generation entry point.
	fmt.Fprintln(os.Stderr, "generate:", errNotImplemented)
	return exitError
}
