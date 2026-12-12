// Package contract holds the natigen worker contract (docs/contract.md):
// the worker flag, the exit-code table, the response types, the canonical JSON
// encoding and the path rules. The request is the configuration document
// described by schema/request.schema.json and is handled as generic JSON.
package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/natigen/natigen-cli/internal/jsonschema"
	"github.com/natigen/natigen-cli/schema"
)

// Version is the contract_version this CLI speaks.
const Version = 1

// WorkerFlag is the only argument a worker is started with.
const WorkerFlag = "--worker"

// Exit codes. Workers use the worker codes; the CLI reuses them and adds its own.
const (
	ExitOK          = 0  // success; the response carries the files
	ExitStale       = 1  // CLI only: --check found missing or out-of-date files
	ExitBadRequest  = 2  // invalid request (JSON, schema, contract_version) or invalid CLI usage
	ExitUnsupported = 3  // a driver, field or construct the backend cannot handle
	ExitParseError  = 4  // the headers could not be parsed
	ExitLibclang    = 5  // libclang could not be found or loaded
	ExitIO          = 6  // an input could not be read (or, for the CLI, an output not written)
	ExitEnvironment = 7  // a sysroot, SDK or other toolchain piece is missing
	ExitNoBackend   = 8  // CLI only: the worker binary was not found or could not be started
	ExitProtocol    = 9  // CLI only: the worker broke the contract
	ExitInternal    = 70 // a bug in the worker
)

// WorkerExitCodes are the codes a worker may exit with.
var WorkerExitCodes = []int{ExitOK, ExitBadRequest, ExitUnsupported, ExitParseError, ExitLibclang, ExitIO, ExitEnvironment, ExitInternal}

// IsWorkerExitCode reports whether code is in the worker table.
func IsWorkerExitCode(code int) bool {
	for _, c := range WorkerExitCodes {
		if c == code {
			return true
		}
	}
	return false
}

// File is one generated file; Path is relative to the request's base_dir.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Diagnostic is one problem found by the worker.
type Diagnostic struct {
	Severity string `json:"severity"`
	Message  string `json:"message"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
}

// String formats the diagnostic as file:line:column: severity: message.
func (d Diagnostic) String() string {
	loc := d.File
	if loc != "" && d.Line > 0 {
		loc += fmt.Sprintf(":%d", d.Line)
		if d.Column > 0 {
			loc += fmt.Sprintf(":%d", d.Column)
		}
	}
	if loc == "" {
		return d.Severity + ": " + d.Message
	}
	return loc + ": " + d.Severity + ": " + d.Message
}

// Response is the one JSON document a worker writes to stdout.
type Response struct {
	ContractVersion int          `json:"contract_version"`
	Files           []File       `json:"files"`
	Diagnostics     []Diagnostic `json:"diagnostics"`
}

var (
	schemasOnce            sync.Once
	requestSchema, respSch *jsonschema.Schema
	schemasErr             error
)

func schemas() (*jsonschema.Schema, *jsonschema.Schema, error) {
	schemasOnce.Do(func() {
		requestSchema, schemasErr = jsonschema.Parse(schema.Request)
		if schemasErr == nil {
			respSch, schemasErr = jsonschema.Parse(schema.Response)
		}
	})
	return requestSchema, respSch, schemasErr
}

// Encode returns canonical contract bytes: UTF-8 JSON, no BOM, LF only, one trailing LF.
func Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ValidateRequest checks request bytes against schema/request.schema.json.
func ValidateRequest(data []byte) error {
	req, _, err := schemas()
	if err != nil {
		return err
	}
	v, err := jsonschema.Decode(data)
	if err != nil {
		return err
	}
	if problems := req.Validate(v); len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

// ParseResponse checks response bytes against schema/response.schema.json and the
// path and line-ending rules, then decodes them.
func ParseResponse(data []byte) (*Response, error) {
	_, resp, err := schemas()
	if err != nil {
		return nil, err
	}
	v, err := jsonschema.Decode(data)
	if err != nil {
		return nil, err
	}
	if problems := resp.Validate(v); len(problems) > 0 {
		return nil, errors.New(strings.Join(problems, "; "))
	}
	var r Response
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, f := range r.Files {
		if err := CheckRelative(f.Path); err != nil {
			return nil, err
		}
		if seen[f.Path] {
			return nil, fmt.Errorf("file %q is listed twice", f.Path)
		}
		seen[f.Path] = true
		if strings.Contains(f.Content, "\r\n") {
			return nil, fmt.Errorf("file %q has CRLF line endings; the contract requires LF", f.Path)
		}
	}
	for _, d := range r.Diagnostics {
		if strings.Contains(d.File, "\\") {
			return nil, fmt.Errorf("diagnostic file %q must use forward slashes", d.File)
		}
	}
	return &r, nil
}

// HasErrors reports whether any diagnostic is an error.
func (r *Response) HasErrors() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == "error" {
			return true
		}
	}
	return false
}

// CheckRelative enforces the response path rule: relative, forward slashes,
// no drive, no empty, "." or ".." segments.
func CheckRelative(p string) error {
	switch {
	case p == "":
		return errors.New("path must not be empty")
	case strings.Contains(p, "\\"):
		return fmt.Errorf("path %q must use forward slashes", p)
	case strings.HasPrefix(p, "/") || strings.Contains(p, ":"):
		return fmt.Errorf("path %q must be relative to base_dir", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("path %q must not contain empty, \".\" or \"..\" segments", p)
		}
	}
	return nil
}
