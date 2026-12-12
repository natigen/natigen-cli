// Package worker starts a backend worker and speaks the contract with it.
// Every backend is started the same way on every OS: one argument (--worker),
// the request on stdin, the response on stdout, human-readable logs on stderr.
package worker

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"

	"github.com/natigen/natigen-cli/internal/contract"
)

// Error carries the CLI exit code for a failed run.
type Error struct {
	Code int
	Err  error
}

func (e *Error) Error() string { return e.Err.Error() }

// Result is what a worker run produced.
type Result struct {
	ExitCode int
	Response *contract.Response
}

// Run starts bin with --worker, writes request to its stdin and reads the response.
// stderr receives the worker's logs. A contract violation returns an *Error with ExitProtocol.
func Run(bin string, request []byte, stderr io.Writer) (*Result, error) {
	cmd := exec.Command(bin, contract.WorkerFlag)
	cmd.Stdin = bytes.NewReader(request)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = stderr
	code := contract.ExitOK
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return nil, &Error{contract.ExitNoBackend, fmt.Errorf("cannot start %s: %w", bin, err)}
		}
		code = exit.ExitCode()
	}
	protocol := func(format string, args ...any) (*Result, error) {
		return nil, &Error{contract.ExitProtocol, fmt.Errorf("%s broke the worker contract: "+format, append([]any{bin}, args...)...)}
	}
	if !contract.IsWorkerExitCode(code) {
		return protocol("exit code %d is not in the contract table", code)
	}
	resp, err := contract.ParseResponse(stdout.Bytes())
	if err != nil {
		return protocol("invalid response (exit code %d): %v", code, err)
	}
	if code == contract.ExitOK && resp.HasErrors() {
		return protocol("exit code 0 with error diagnostics")
	}
	if code != contract.ExitOK && len(resp.Files) > 0 {
		return protocol("exit code %d with generated files", code)
	}
	if code != contract.ExitOK && !resp.HasErrors() {
		return protocol("exit code %d without an error diagnostic", code)
	}
	return &Result{ExitCode: code, Response: resp}, nil
}
