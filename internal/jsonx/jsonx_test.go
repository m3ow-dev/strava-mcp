package jsonx

import (
	"encoding/json"
	"testing"
)

func TestIntDecodesLeniently(t *testing.T) {
	cases := map[string]int64{
		`42`: 42, `42.0`: 42, `"42"`: 42, `" 7 "`: 7, `null`: 0, `-3`: -3, `9007199254740993`: 9007199254740993,
	}
	for in, want := range cases {
		var n Int
		if err := json.Unmarshal([]byte(in), &n); err != nil {
			t.Errorf("Unmarshal(%s): %v", in, err)
			continue
		}
		if int64(n) != want {
			t.Errorf("Unmarshal(%s) = %d, want %d", in, n, want)
		}
	}
	for _, in := range []string{`4.5`, `"abc"`, `true`} {
		var n Int
		if err := json.Unmarshal([]byte(in), &n); err == nil {
			t.Errorf("Unmarshal(%s) should fail", in)
		}
	}
}

func TestNumberOrString(t *testing.T) {
	var v NumberOrString
	if err := json.Unmarshal([]byte(`12345`), &v); err != nil || v.String() != "12345" {
		t.Errorf("number: %q, %v", v.String(), err)
	}
	if d, ok := v.Digits(); !ok || d != "12345" {
		t.Errorf("Digits() = %q, %v", d, ok)
	}
	if err := json.Unmarshal([]byte(`"12abc"`), &v); err != nil || v.String() != "12abc" {
		t.Errorf("string: %q, %v", v.String(), err)
	}
	if _, ok := v.Digits(); ok {
		t.Errorf("Digits() should reject %q", v.String())
	}
	if err := json.Unmarshal([]byte(`1.5`), &v); err != nil || v.String() != "1.5" {
		t.Errorf("float: %q, %v", v.String(), err)
	}
	if _, ok := v.Digits(); ok {
		t.Errorf("Digits() should reject 1.5")
	}
	if err := json.Unmarshal([]byte(`1.23e16`), &v); err != nil || v.String() != "12300000000000000" {
		t.Errorf("exponent: %q", v.String())
	}
}

func TestObjectPreservesOrder(t *testing.T) {
	var o Object
	in := `{"1800":"a","100":"b","600":"c"}`
	if err := json.Unmarshal([]byte(in), &o); err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Errorf("Marshal = %s, want %s", out, in)
	}
	p := NewObject().Set("z", 1).Set("a", []any{1.5, true}).Set("z", 2)
	if out, _ := Marshal(p); out != `{"z":2,"a":[1.5,true]}` {
		t.Errorf("Marshal = %s", out)
	}
	if keys := p.Keys(); len(keys) != 2 || keys[0] != "z" {
		t.Errorf("Keys() = %v", keys)
	}
}

func TestMarshalHelpers(t *testing.T) {
	v := map[string]any{"s": "a<b>&\"", "n": 3.5, "i": float64(7)}
	if out, _ := Marshal(v); out != `{"i":7,"n":3.5,"s":"a<b>&\""}` {
		t.Errorf("Marshal = %s", out)
	}
	out, err := MarshalIndent(map[string]any{"a": []int{1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	if out != "{\n  \"a\": [\n    1,\n    2\n  ]\n}" {
		t.Errorf("MarshalIndent = %q", out)
	}
	indented, _ := Indent([]byte(`{"x":[1,{"y":null}]}`))
	if indented != "{\n  \"x\": [\n    1,\n    {\n      \"y\": null\n    }\n  ]\n}" {
		t.Errorf("Indent = %q", indented)
	}
	if _, err := Indent([]byte("{not json")); err == nil {
		t.Errorf("Indent should reject invalid JSON")
	}
	if string(Raw("x")) != `"x"` {
		t.Errorf("Raw = %s", Raw("x"))
	}
}
