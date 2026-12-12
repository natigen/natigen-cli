// Command natigen-cli generates bindings from C, C++, Objective-C and other
// platform headers. It is the only natigen command line: it reads a
// configuration, starts the selected backend (natigen-kotlin or natigen-dart)
// as a worker process, sends it one JSON request and writes the files it
// returns. Both backends are invoked identically; see docs/contract.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/natigen/natigen-cli/internal/backend"
	"github.com/natigen/natigen-cli/internal/contract"
	"github.com/natigen/natigen-cli/internal/output"
	"github.com/natigen/natigen-cli/internal/worker"
)

const version = "0.0.0-dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, backend.CurrentHost(runtime.GOOS, exec.LookPath)))
}

func usage(w io.Writer) {
	fmt.Fprint(w, `natigen-cli - generate bindings from native headers with a natigen backend

Usage:
  natigen-cli generate --backend kotlin|dart [--config natigen.json] [--platform NAME]... [--check] [--backend-path FILE]
  natigen-cli backends
  natigen-cli version

Commands:
  generate    Send the configuration to the backend worker and write the files it returns
  backends    List the backends and where their worker binaries were found
  version     Print the version and the worker contract version

Exit codes:
  0 ok, 1 --check found stale files, 2 bad request or usage, 3 unsupported,
  4 parse error, 5 libclang missing, 6 I/O, 7 environment,
  8 backend not found or not startable, 9 backend broke the contract, 70 backend bug
`)
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func run(args []string, stdout, stderr io.Writer, host backend.Host) int {
	if len(args) == 0 {
		usage(stderr)
		return contract.ExitBadRequest
	}
	switch args[0] {
	case "generate":
		return generate(args[1:], stdout, stderr, host)
	case "backends":
		for _, b := range backend.All {
			p, _, err := backend.Locate(b, "", host)
			if err != nil {
				p = "not found (" + b.EnvVar() + ", next to natigen-cli, or PATH)"
			}
			fmt.Fprintf(stdout, "%s\t%s\n", b, p)
		}
		return contract.ExitOK
	case "version":
		fmt.Fprintf(stdout, "natigen-cli %s (worker contract %d)\n", version, contract.Version)
		return contract.ExitOK
	case "-h", "--help", "help":
		usage(stdout)
		return contract.ExitOK
	}
	fmt.Fprintf(stderr, "natigen-cli: unknown command %q\n\n", args[0])
	usage(stderr)
	return contract.ExitBadRequest
}

func generate(args []string, stdout, stderr io.Writer, host backend.Host) int {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	backendFlag := fs.String("backend", "", "backend: kotlin or dart (required)")
	backendPath := fs.String("backend-path", "", "worker binary to run instead of searching for it")
	config := fs.String("config", "natigen.json", "configuration file (JSON, schema/request.schema.json without contract_version and base_dir)")
	check := fs.Bool("check", false, "write nothing; exit 1 if a generated file is missing or differs")
	var platforms multi
	fs.Var(&platforms, "platform", "generate only this platform (repeatable)")
	if err := fs.Parse(args); err != nil {
		return contract.ExitBadRequest
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "natigen-cli: unexpected argument %q; headers are listed in the configuration\n", fs.Arg(0))
		return contract.ExitBadRequest
	}
	b, err := backend.Parse(*backendFlag)
	if err != nil {
		fmt.Fprintln(stderr, "natigen-cli:", err)
		return contract.ExitBadRequest
	}
	data, err := os.ReadFile(*config)
	if err != nil {
		fmt.Fprintln(stderr, "natigen-cli:", err)
		return contract.ExitIO
	}
	baseDir := filepath.Dir(*config)
	request, err := contract.BuildRequest(data, baseDir, platforms)
	if err != nil {
		fmt.Fprintf(stderr, "natigen-cli: %s: %v\n", *config, err)
		return contract.ExitBadRequest
	}
	bin, tried, err := backend.Locate(b, *backendPath, host)
	if err != nil {
		fmt.Fprintf(stderr, "natigen-cli: %v; looked in:\n  %s\n", err, strings.Join(tried, "\n  "))
		return contract.ExitNoBackend
	}
	res, err := worker.Run(bin, request, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "natigen-cli:", err)
		var we *worker.Error
		if errors.As(err, &we) {
			return we.Code
		}
		return contract.ExitProtocol
	}
	for _, d := range res.Response.Diagnostics {
		fmt.Fprintln(stderr, d.String())
	}
	if res.ExitCode != contract.ExitOK {
		return res.ExitCode
	}
	if *check {
		stale, err := output.Stale(baseDir, res.Response.Files)
		if err != nil {
			fmt.Fprintln(stderr, "natigen-cli:", err)
			return contract.ExitProtocol
		}
		for _, p := range stale {
			fmt.Fprintf(stderr, "stale: %s\n", p)
		}
		if len(stale) > 0 {
			return contract.ExitStale
		}
		return contract.ExitOK
	}
	if err := output.Write(baseDir, res.Response.Files); err != nil {
		fmt.Fprintln(stderr, "natigen-cli:", err)
		return contract.ExitIO
	}
	fmt.Fprintf(stdout, "%s: wrote %d file(s)\n", b, len(res.Response.Files))
	return contract.ExitOK
}
