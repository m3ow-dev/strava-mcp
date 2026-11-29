// Package jsonx contains small JSON helpers shared by the Strava client and
// the MCP tools.
package jsonx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/r-huijts/strava-mcp/internal/format"
)

// Int is an int64 that decodes leniently: 42, 42.0 and "42" are all accepted,
// so a numeric field written by an LLM client or by the Strava API never fails
// to decode over a formatting technicality.
type Int int64

// Int64 returns the value as an int64.
func (n Int) Int64() int64 { return int64(n) }

// UnmarshalJSON implements [json.Unmarshaler].
func (n *Int) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	if s[0] == '"' {
		var quoted string
		if err := json.Unmarshal(data, &quoted); err != nil {
			return err
		}
		s = strings.TrimSpace(quoted)
		if s == "" {
			*n = 0
			return nil
		}
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		*n = Int(i)
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f != math.Trunc(f) {
		return fmt.Errorf("jsonx: %q is not an integer", s)
	}
	*n = Int(int64(f))
	return nil
}

// NumberOrString holds a JSON value that is either a number or a string, the
// equivalent of z.union([z.number(), z.string()]).
type NumberOrString struct {
	raw string
}

// UnmarshalJSON implements [json.Unmarshaler].
func (v *NumberOrString) UnmarshalJSON(data []byte) error {
	v.raw = string(data)
	return nil
}

// String renders the value the way a JavaScript template literal would.
func (v NumberOrString) String() string {
	var s string
	if json.Unmarshal([]byte(v.raw), &s) == nil {
		return s
	}
	var f float64
	if json.Unmarshal([]byte(v.raw), &f) == nil {
		return format.Number(f)
	}
	return v.raw
}

// Digits returns the value as a run of decimal digits. ok is false when the
// value is not a non-negative integer, since Strava identifiers always are.
func (v NumberOrString) Digits() (string, bool) {
	s := v.String()
	if s == "" {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return "", false
		}
	}
	return s, true
}

// Object is a JSON object with keys chosen at runtime that marshals its keys
// in insertion order, like a JavaScript object literal.
type Object struct {
	keys []string
	vals map[string]any
}

// NewObject returns an empty Object.
func NewObject() *Object {
	return &Object{vals: make(map[string]any)}
}

// Set adds or replaces key. Replacing a key keeps its original position.
func (o *Object) Set(key string, value any) *Object {
	if _, exists := o.vals[key]; !exists {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = value
	return o
}

// Raw returns the raw JSON stored under key.
func (o *Object) Raw(key string) (json.RawMessage, bool) {
	v, ok := o.vals[key]
	if !ok {
		return nil, false
	}
	raw, ok := v.(json.RawMessage)
	return raw, ok
}

// Keys returns the keys in insertion order.
func (o *Object) Keys() []string { return append([]string(nil), o.keys...) }

// Len returns the number of keys.
func (o *Object) Len() int { return len(o.keys) }

// UnmarshalJSON implements [json.Unmarshaler], preserving key order.
func (o *Object) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return nil
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return fmt.Errorf("jsonx: expected object, got %v", tok)
	}
	o.keys, o.vals = nil, make(map[string]any)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key := keyTok.(string)
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return err
		}
		o.Set(key, val)
	}
	_, err = dec.Token() // closing brace
	return err
}

// MarshalJSON implements [json.Marshaler]. It has a value receiver so that
// both Object and *Object encode as JSON objects.
func (o Object) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, key := range o.keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		kb, err := Marshal(key)
		if err != nil {
			return nil, err
		}
		buf.WriteString(kb)
		buf.WriteByte(':')
		vb, err := Marshal(o.vals[key])
		if err != nil {
			return nil, err
		}
		buf.WriteString(vb)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// Marshal encodes v as compact JSON without HTML escaping, the equivalent of
// JSON.stringify(v).
func Marshal(v any) (string, error) {
	return encode(v, "")
}

// MarshalIndent encodes v as JSON indented by two spaces, the equivalent of
// JSON.stringify(v, null, 2). It never escapes HTML characters.
func MarshalIndent(v any) (string, error) {
	return encode(v, "  ")
}

func encode(v any, indent string) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent != "" {
		enc.SetIndent("", indent)
	}
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// Indent pretty-prints raw JSON with two-space indentation, like
// JSON.stringify(JSON.parse(raw), null, 2).
func Indent(raw []byte) (string, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Raw marshals v into a json.RawMessage, panicking on values that cannot be
// encoded (a programming error at tool-definition time).
func Raw(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("jsonx.Raw: %v", err))
	}
	return b
}
