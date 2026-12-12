// Package jsonschema validates JSON values against the subset of JSON Schema
// 2020-12 that the natigen contract schemas use: type, const, enum, properties,
// required, additionalProperties: false, items, minimum, minLength, pattern,
// oneOf and local $ref ("#/$defs/name"). Anything else in a schema is an error,
// so the schemas cannot silently grow keywords this validator ignores.
package jsonschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Schema is a parsed schema document.
type Schema struct {
	root map[string]any
}

var known = map[string]bool{
	"$schema": true, "$id": true, "$comment": true, "$defs": true, "$ref": true,
	"title": true, "description": true, "type": true, "const": true, "enum": true,
	"properties": true, "required": true, "additionalProperties": true, "items": true,
	"minimum": true, "minLength": true, "pattern": true, "oneOf": true,
}

// Parse reads a schema and rejects keywords outside the supported subset.
func Parse(data []byte) (*Schema, error) {
	v, err := Decode(data)
	if err != nil {
		return nil, err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("schema is not an object")
	}
	if err := checkKeywords(root, "#"); err != nil {
		return nil, err
	}
	return &Schema{root: root}, nil
}

func checkKeywords(s map[string]any, at string) error {
	for k, v := range s {
		if !known[k] {
			return fmt.Errorf("%s: unsupported keyword %q", at, k)
		}
		switch k {
		case "properties", "$defs":
			for name, sub := range v.(map[string]any) {
				if err := checkKeywords(sub.(map[string]any), at+"/"+k+"/"+name); err != nil {
					return err
				}
			}
		case "items":
			if err := checkKeywords(v.(map[string]any), at+"/items"); err != nil {
				return err
			}
		case "oneOf":
			for i, sub := range v.([]any) {
				if err := checkKeywords(sub.(map[string]any), fmt.Sprintf("%s/oneOf/%d", at, i)); err != nil {
					return err
				}
			}
		case "additionalProperties":
			if b, ok := v.(bool); !ok || b {
				return fmt.Errorf("%s: only additionalProperties: false is supported", at)
			}
		}
	}
	return nil
}

// Decode parses one JSON document strictly: UTF-8, no BOM, no trailing data, numbers kept exact.
func Decode(data []byte) (any, error) {
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return nil, fmt.Errorf("JSON must not start with a byte order mark")
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("JSON is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, fmt.Errorf("unexpected data after the JSON document")
	}
	return v, nil
}

// Validate returns one message per violation, sorted; nil means valid.
func (s *Schema) Validate(v any) []string {
	var errs []string
	s.check(s.root, v, "$", &errs)
	sort.Strings(errs)
	return errs
}

func (s *Schema) resolve(sch map[string]any) map[string]any {
	ref, ok := sch["$ref"].(string)
	if !ok {
		return sch
	}
	name := strings.TrimPrefix(ref, "#/$defs/")
	defs, _ := s.root["$defs"].(map[string]any)
	if d, ok := defs[name].(map[string]any); ok {
		return s.resolve(d)
	}
	return map[string]any{"enum": []any{}} // an unresolvable $ref matches nothing
}

func (s *Schema) check(sch map[string]any, v any, at string, errs *[]string) {
	sch = s.resolve(sch)
	fail := func(format string, args ...any) { *errs = append(*errs, at+": "+fmt.Sprintf(format, args...)) }
	if t, ok := sch["type"].(string); ok && !hasType(v, t) {
		fail("want %s, got %s", t, typeName(v))
		return
	}
	if c, ok := sch["const"]; ok && !equal(c, v) {
		fail("want %v", c)
	}
	if e, ok := sch["enum"].([]any); ok {
		found := false
		for _, x := range e {
			found = found || equal(x, v)
		}
		if !found {
			fail("%v is not one of %v", v, e)
		}
	}
	if one, ok := sch["oneOf"].([]any); ok {
		matches := 0
		for _, sub := range one {
			var sub2 []string
			s.check(sub.(map[string]any), v, at, &sub2)
			if len(sub2) == 0 {
				matches++
			}
		}
		if matches != 1 {
			fail("matches %d of the oneOf alternatives, want exactly 1", matches)
		}
	}
	switch x := v.(type) {
	case map[string]any:
		props, _ := sch["properties"].(map[string]any)
		for _, r := range asList(sch["required"]) {
			if _, ok := x[r.(string)]; !ok {
				fail("missing required property %q", r)
			}
		}
		for k, val := range x {
			if p, ok := props[k].(map[string]any); ok {
				s.check(p, val, at+"."+k, errs)
			} else if _, closed := sch["additionalProperties"]; closed {
				fail("unknown property %q", k)
			}
		}
	case []any:
		if it, ok := sch["items"].(map[string]any); ok {
			for i, item := range x {
				s.check(it, item, fmt.Sprintf("%s[%d]", at, i), errs)
			}
		}
	case string:
		if m, ok := sch["minLength"].(json.Number); ok {
			if n, _ := m.Int64(); int64(utf8.RuneCountInString(x)) < n {
				fail("shorter than %d characters", n)
			}
		}
		if p, ok := sch["pattern"].(string); ok {
			if re, err := regexp.Compile(p); err != nil || !re.MatchString(x) {
				fail("%q does not match %s", x, p)
			}
		}
	case json.Number:
		if m, ok := sch["minimum"].(json.Number); ok {
			a, _ := x.Float64()
			b, _ := m.Float64()
			if a < b {
				fail("%v is less than %v", x, m)
			}
		}
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func hasType(v any, t string) bool {
	switch t {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		_, err := n.Int64()
		return err == nil
	case "number":
		_, ok := v.(json.Number)
		return ok
	}
	return false
}

func typeName(v any) string {
	switch v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	case json.Number:
		return "number"
	case nil:
		return "null"
	}
	return "unknown"
}

func equal(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}
