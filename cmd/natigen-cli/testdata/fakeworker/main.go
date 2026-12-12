// Command fakeworker is a reference worker for the contract tests. It speaks
// the natigen worker contract exactly; the request's "name" selects a
// misbehaviour so the CLI's handling of each contract violation can be tested.
package main

import (
	"encoding/json"
	"io"
	"os"
	"sort"

	"github.com/natigen/natigen-cli/internal/contract"
)

func main() {
	os.Exit(serve(os.Args[1:], os.Stdin, os.Stdout))
}

func respond(w io.Writer, code int, files []contract.File, diags ...contract.Diagnostic) int {
	if files == nil {
		files = []contract.File{}
	}
	if diags == nil {
		diags = []contract.Diagnostic{}
	}
	data, _ := contract.Encode(contract.Response{ContractVersion: contract.Version, Files: files, Diagnostics: diags})
	w.Write(data)
	return code
}

func fail(w io.Writer, code int, msg string) int {
	return respond(w, code, nil, contract.Diagnostic{Severity: "error", Message: msg})
}

func serve(args []string, in io.Reader, out io.Writer) int {
	if len(args) != 1 || args[0] != contract.WorkerFlag {
		return fail(out, contract.ExitBadRequest, "start me with exactly --worker")
	}
	data, err := io.ReadAll(in)
	if err != nil {
		return fail(out, contract.ExitIO, err.Error())
	}
	if err := contract.ValidateRequest(data); err != nil {
		return fail(out, contract.ExitBadRequest, "invalid request: "+err.Error())
	}
	var req struct {
		Name      string                     `json:"name"`
		Output    string                     `json:"output"`
		Platforms map[string]json.RawMessage `json:"platforms"`
	}
	json.Unmarshal(data, &req)
	var platforms []string
	for p := range req.Platforms {
		platforms = append(platforms, p)
	}
	sort.Strings(platforms)
	summary := ""
	for _, p := range platforms {
		summary += p + "\n"
	}
	ok := []contract.File{
		{Path: req.Output + "/" + req.Name + ".txt", Content: summary},
		{Path: req.Output + "/nested/request.json", Content: string(data)},
	}
	switch req.Name {
	case "parse_error":
		return respond(out, contract.ExitParseError, nil, contract.Diagnostic{Severity: "error", Message: "expected ';'", File: "include/a.h", Line: 3, Column: 7})
	case "unsupported":
		return fail(out, contract.ExitUnsupported, "driver swift is not supported by this backend")
	case "bad_json":
		io.WriteString(out, "not json")
		return contract.ExitOK
	case "bom":
		out.Write([]byte{0xEF, 0xBB, 0xBF})
		return respond(out, contract.ExitOK, ok)
	case "escape":
		return respond(out, contract.ExitOK, []contract.File{{Path: "../evil.txt", Content: "x\n"}})
	case "backslash":
		return respond(out, contract.ExitOK, []contract.File{{Path: "out\\a.txt", Content: "x\n"}})
	case "absolute":
		return respond(out, contract.ExitOK, []contract.File{{Path: "/tmp/evil.txt", Content: "x\n"}})
	case "drive":
		return respond(out, contract.ExitOK, []contract.File{{Path: "C:/evil.txt", Content: "x\n"}})
	case "crlf":
		return respond(out, contract.ExitOK, []contract.File{{Path: "out/a.txt", Content: "a\r\n"}})
	case "bad_exit":
		respond(out, contract.ExitOK, ok)
		return 42
	case "wrong_version":
		data, _ := contract.Encode(map[string]any{"contract_version": 2, "files": []any{}, "diagnostics": []any{}})
		out.Write(data)
		return contract.ExitOK
	case "ok_with_error":
		return respond(out, contract.ExitOK, ok, contract.Diagnostic{Severity: "error", Message: "but it worked"})
	case "error_with_files":
		return respond(out, contract.ExitParseError, ok, contract.Diagnostic{Severity: "error", Message: "half done"})
	case "error_without_diagnostic":
		return respond(out, contract.ExitParseError, nil)
	case "unknown_field":
		data, _ := contract.Encode(map[string]any{"contract_version": 1, "files": []any{}, "diagnostics": []any{}, "extra": true})
		out.Write(data)
		return contract.ExitOK
	}
	return respond(out, contract.ExitOK, ok, contract.Diagnostic{Severity: "warning", Message: "fake worker", File: "include/a.h", Line: 1, Column: 1})
}
