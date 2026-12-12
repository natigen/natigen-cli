package contract

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/natigen/natigen-cli/internal/jsonschema"
	"github.com/natigen/natigen-cli/schema"
)

func TestSchemasParseAndUseTheSupportedSubset(t *testing.T) {
	for name, data := range map[string][]byte{"request": schema.Request, "response": schema.Response} {
		if _, err := jsonschema.Parse(data); err != nil {
			t.Errorf("%s schema: %v", name, err)
		}
		if bytes.Contains(data, []byte("\r")) || bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
			t.Errorf("%s schema is not BOM-free LF text", name)
		}
	}
	if _, err := jsonschema.Parse([]byte(`{"type":"object","patternProperties":{}}`)); err == nil {
		t.Error("an unsupported keyword was accepted")
	}
}

func TestRequestSchemaShape(t *testing.T) {
	var s struct {
		Required   []string                   `json:"required"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	json.Unmarshal(schema.Request, &s)
	if strings.Join(s.Required, ",") != "contract_version,base_dir,name,output,platforms" {
		t.Errorf("required = %v", s.Required)
	}
	for _, p := range []string{"facade", "fixups", "verify"} {
		if _, ok := s.Properties[p]; !ok {
			t.Errorf("property %s missing", p)
		}
	}
}

const validRequest = `{"contract_version":1,"base_dir":"C:/work/sdk","name":"my_sdk","output":"lib/src/generated",
"facade":{"library":"lib/my_sdk.dart","unsupported":"throw"},
"platforms":{"linux":{"driver":"c","headers":["include/a.h"],"include":{"functions":["a_*"]},"sysroot":"/sdk","compiler_options":["-DX"],"deps":{"pkg_config":["zlib"]}},
"android":{"driver":"jvm","compile_sdk":34}},
"fixups":[{"match":{"symbol":"a_*","platform":"linux"},"rename":"b"}],
"verify":{"markers":"error","compile":["linux"],"size_budget":{"lines":100}}}`

func TestValidateRequest(t *testing.T) {
	if err := ValidateRequest([]byte(validRequest)); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	bad := map[string]string{
		"wrong version":     strings.Replace(validRequest, `"contract_version":1`, `"contract_version":2`, 1),
		"relative base_dir": strings.Replace(validRequest, `"C:/work/sdk"`, `"work/sdk"`, 1),
		"unknown driver":    strings.Replace(validRequest, `"driver":"c"`, `"driver":"rust"`, 1),
		"unknown field":     strings.Replace(validRequest, `"name":"my_sdk"`, `"name":"my_sdk","extra":1`, 1),
		"missing name":      strings.Replace(validRequest, `"name":"my_sdk",`, "", 1),
		"bad compile_sdk":   strings.Replace(validRequest, `"compile_sdk":34`, `"compile_sdk":0`, 1),
		"fixup no symbol":   strings.Replace(validRequest, `"symbol":"a_*",`, "", 1),
		"bom":               "\ufeff" + validRequest,
		"trailing data":     validRequest + "{}",
	}
	for name, req := range bad {
		if err := ValidateRequest([]byte(req)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParseResponse(t *testing.T) {
	ok := `{"contract_version":1,"files":[{"path":"lib/a.dart","content":"x\n"}],"diagnostics":[{"severity":"note","message":"m","file":"include/a.h","line":1,"column":2}]}`
	if _, err := ParseResponse([]byte(ok)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"contract_version":1,"files":[]}`,
		`{"contract_version":1,"files":[{"path":"a/../b","content":""}],"diagnostics":[]}`,
		`{"contract_version":1,"files":[{"path":"a","content":""},{"path":"a","content":""}],"diagnostics":[]}`,
		`{"contract_version":1,"files":[],"diagnostics":[{"severity":"fatal","message":"m"}]}`,
		`{"contract_version":1,"files":[],"diagnostics":[{"severity":"error","message":"m","line":0}]}`,
		`{"contract_version":1,"files":[],"diagnostics":[{"severity":"error","message":"m","file":"a\\b.h"}]}`,
	} {
		if _, err := ParseResponse([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestBuildRequest(t *testing.T) {
	cfg := `{"name":"a","output":"out","platforms":{"linux":{"driver":"c","headers":["a.h"]},"macos":{"driver":"objc","headers":["b.h"]}}}`
	data, err := BuildRequest([]byte(cfg), ".", []string{"macos"})
	if err != nil {
		t.Fatal(err)
	}
	var req map[string]any
	json.Unmarshal(data, &req)
	if _, ok := req["platforms"].(map[string]any)["linux"]; ok {
		t.Error("--platform did not filter")
	}
	if strings.Contains(req["base_dir"].(string), "\\") || req["contract_version"].(float64) != 1 {
		t.Errorf("envelope: %v %v", req["base_dir"], req["contract_version"])
	}
	if !bytes.HasSuffix(data, []byte("}\n")) || bytes.Count(data, []byte("\n")) != 1 {
		t.Error("request is not one LF-terminated line")
	}
}

func TestCheckRelative(t *testing.T) {
	for _, ok := range []string{"a", "lib/src/a.dart", "a.b/c"} {
		if err := CheckRelative(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "/a", "C:/a", "a\\b", "a//b", "./a", "a/..", "../a"} {
		if err := CheckRelative(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestExitCodesStayInRange(t *testing.T) {
	for _, c := range append(WorkerExitCodes, ExitStale, ExitNoBackend, ExitProtocol) {
		if c < 0 || c > 125 {
			t.Errorf("exit code %d is outside 0..125", c)
		}
	}
}
