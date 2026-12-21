package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// jhDecode parst einen JSON-String in eine generische Map, damit Ergebnisse
// unabhängig von der Schlüsselreihenfolge verglichen werden können.
func jhDecode(t *testing.T, in string) map[string]interface{} {
	t.Helper()

	var out map[string]interface{}
	if err := json.Unmarshal([]byte(in), &out); err != nil {
		t.Fatalf("result is not a valid JSON object: %v\nresult: %s", err, in)
	}

	return out
}

func TestParseStringToIntSlice(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []int
	}{
		{name: "simple list", input: "1,2,3", want: []int{1, 2, 3}},
		{name: "single value", input: "7", want: []int{7}},
		{name: "whitespace separators", input: "10\n20\t30", want: []int{10, 20, 30}},
		{name: "spaces around separators", input: " 10 , 20 , 30 ", want: []int{10, 20, 30}},
		{name: "negative values", input: "-1, -22, -333", want: []int{-1, -22, -333}},
		{name: "digits inside text", input: "host1 has 3 disks", want: []int{1, 3}},
		{name: "hyphen is treated as minus", input: "12-15", want: []int{12, -15}},
		{name: "no digits", input: "no numbers here", want: nil},
		{name: "empty input", input: "", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseStringToIntSlice(tt.input)
			if err != nil {
				t.Fatalf("parseStringToIntSlice(%q) returned unexpected error: %v", tt.input, err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseStringToIntSlice(%q) = %#v, want %#v", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseStringToIntSliceOutOfRange(t *testing.T) {
	got, err := parseStringToIntSlice("99999999999999999999")
	if err == nil {
		t.Fatalf("expected an error for an out-of-range number, got value %#v", got)
	}

	if got != nil {
		t.Errorf("expected a nil slice on error, got %#v", got)
	}

	if !strings.Contains(err.Error(), "cannot convert") {
		t.Errorf("error message should mention the conversion problem, got: %v", err)
	}
}

func TestMergeExtraVars(t *testing.T) {
	tests := []struct {
		name       string
		existing   string
		additional map[string]interface{}
		wantJSON   string
	}{
		{
			name:       "empty existing variables",
			existing:   "",
			additional: map[string]interface{}{"a": 1},
			wantJSON:   `{"a":1}`,
		},
		{
			name:       "additional variables overwrite existing keys",
			existing:   `{"a":1,"b":"two"}`,
			additional: map[string]interface{}{"b": "changed", "c": true},
			wantJSON:   `{"a":1,"b":"changed","c":true}`,
		},
		{
			name:       "additional nested variables are added",
			existing:   `{"a":1}`,
			additional: map[string]interface{}{"nested": map[string]interface{}{"deep": "value"}},
			wantJSON:   `{"a":1,"nested":{"deep":"value"}}`,
		},
		{
			name:       "existing variables are kept",
			existing:   `{"a":1,"b":"two"}`,
			additional: nil,
			wantJSON:   `{"a":1,"b":"two"}`,
		},
		{
			name:       "both empty",
			existing:   "",
			additional: nil,
			wantJSON:   `{}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mergeExtraVars(tt.existing, tt.additional)
			if err != nil {
				t.Fatalf("mergeExtraVars(%q, %v) returned unexpected error: %v", tt.existing, tt.additional, err)
			}

			if !reflect.DeepEqual(jhDecode(t, got), jhDecode(t, tt.wantJSON)) {
				t.Errorf("mergeExtraVars(%q, %v) = %s, want %s", tt.existing, tt.additional, got, tt.wantJSON)
			}
		})
	}
}

func TestMergeExtraVarsInvalidJSON(t *testing.T) {
	got, err := mergeExtraVars("{not valid", map[string]interface{}{"a": 1})
	if err == nil {
		t.Fatalf("expected an error for invalid existing extra_vars, got %q", got)
	}

	if got != "" {
		t.Errorf("expected an empty result on error, got %q", got)
	}

	if !strings.Contains(err.Error(), "error parsing existing extra_vars") {
		t.Errorf("error message should mention the parsing problem, got: %v", err)
	}
}

func TestSortExtraVars(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "empty object",
			input: `{}`,
			want:  "{}",
		},
		{
			name:  "keys are sorted alphabetically",
			input: `{"b":2,"a":1}`,
			want:  "{\n  \"a\": 1,\n  \"b\": 2\n}",
		},
		{
			name:  "already sorted input",
			input: `{"a":1,"b":2}`,
			want:  "{\n  \"a\": 1,\n  \"b\": 2\n}",
		},
		{
			name:  "input is normalised",
			input: "{ \"b\" : 1, \"a\" : 2 }",
			want:  "{\n  \"a\": 2,\n  \"b\": 1\n}",
		},
		{
			name:  "nested structures are sorted too",
			input: `{"z":[1,2],"a":{"y":true,"b":null}}`,
			want:  "{\n  \"a\": {\n    \"b\": null,\n    \"y\": true\n  },\n  \"z\": [\n    1,\n    2\n  ]\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sortExtraVars(tt.input)
			if got == nil {
				t.Fatal("sortExtraVars returned a nil pointer")
			}

			if *got != tt.want {
				t.Errorf("sortExtraVars(%q) = %q, want %q", tt.input, *got, tt.want)
			}
		})
	}
}

func TestSortExtraVarsFromMap(t *testing.T) {
	tests := []struct {
		name string
		data map[string]interface{}
		want string
	}{
		{
			name: "empty map",
			data: map[string]interface{}{},
			want: "{}",
		},
		{
			name: "sorted keys with array value",
			data: map[string]interface{}{
				"b": 1,
				"a": []interface{}{"x", "y"},
			},
			want: "{\n  \"a\": [\n    \"x\",\n    \"y\"\n  ],\n  \"b\": 1\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sortExtraVarsFromMap(tt.data)
			if got == nil {
				t.Fatal("sortExtraVarsFromMap returned a nil pointer")
			}

			if *got != tt.want {
				t.Errorf("sortExtraVarsFromMap(%v) = %q, want %q", tt.data, *got, tt.want)
			}
		})
	}
}

func TestPrepareAndSortMap(t *testing.T) {
	t.Run("resolves extra_vars JSON string", func(t *testing.T) {
		data := map[string]interface{}{
			"extra_vars": `{"b":2,"a":1}`,
			"name":       "job",
		}

		got := prepareAndSortMap(data)
		if got == nil {
			t.Fatal("prepareAndSortMap returned a nil pointer")
		}

		want := "{\n  \"extra_vars\": {\n    \"a\": 1,\n    \"b\": 2\n  },\n  \"name\": \"job\"\n}"
		if *got != want {
			t.Errorf("prepareAndSortMap() = %q, want %q", *got, want)
		}

		if _, ok := data["extra_vars"].(map[string]interface{}); !ok {
			t.Errorf("extra_vars should be resolved to an object, got %T", data["extra_vars"])
		}
	})

	t.Run("resolves extra_vars JSON array", func(t *testing.T) {
		data := map[string]interface{}{"extra_vars": `[1,2]`}

		got := prepareAndSortMap(data)
		if got == nil {
			t.Fatal("prepareAndSortMap returned a nil pointer")
		}

		want := "{\n  \"extra_vars\": [\n    1,\n    2\n  ]\n}"
		if *got != want {
			t.Errorf("prepareAndSortMap() = %q, want %q", *got, want)
		}
	})

	t.Run("keeps extra_vars object as is", func(t *testing.T) {
		data := map[string]interface{}{
			"extra_vars": map[string]interface{}{"b": 1, "a": 2},
		}

		got := prepareAndSortMap(data)
		if got == nil {
			t.Fatal("prepareAndSortMap returned a nil pointer")
		}

		want := "{\n  \"extra_vars\": {\n    \"a\": 2,\n    \"b\": 1\n  }\n}"
		if *got != want {
			t.Errorf("prepareAndSortMap() = %q, want %q", *got, want)
		}
	})

	t.Run("keeps non-JSON extra_vars string", func(t *testing.T) {
		data := map[string]interface{}{"extra_vars": "not json"}

		got := prepareAndSortMap(data)
		if got == nil {
			t.Fatal("prepareAndSortMap returned a nil pointer")
		}

		want := "{\n  \"extra_vars\": \"not json\"\n}"
		if *got != want {
			t.Errorf("prepareAndSortMap() = %q, want %q", *got, want)
		}
	})

	t.Run("map without extra_vars", func(t *testing.T) {
		data := map[string]interface{}{"b": 1, "a": "x"}

		got := prepareAndSortMap(data)
		if got == nil {
			t.Fatal("prepareAndSortMap returned a nil pointer")
		}

		want := "{\n  \"a\": \"x\",\n  \"b\": 1\n}"
		if *got != want {
			t.Errorf("prepareAndSortMap() = %q, want %q", *got, want)
		}
	})
}

func TestMarshalSortedJSON(t *testing.T) {
	tests := []struct {
		name string
		data map[string]interface{}
		want string
	}{
		{
			name: "empty map",
			data: map[string]interface{}{},
			want: "{}",
		},
		{
			name: "sorted keys",
			data: map[string]interface{}{"b": 1, "a": "x"},
			want: "{\n  \"a\": \"x\",\n  \"b\": 1\n}",
		},
		{
			name: "nested map and array",
			data: map[string]interface{}{
				"z": []interface{}{1.0, 2.0},
				"a": map[string]interface{}{"y": true, "b": nil},
			},
			want: "{\n  \"a\": {\n    \"b\": null,\n    \"y\": true\n  },\n  \"z\": [\n    1,\n    2\n  ]\n}",
		},
		{
			name: "strings are escaped",
			data: map[string]interface{}{"a": `he said "hi"`},
			want: "{\n  \"a\": \"he said \\\"hi\\\"\"\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := marshalSortedJSON(tt.data)
			if err != nil {
				t.Fatalf("marshalSortedJSON(%v) returned unexpected error: %v", tt.data, err)
			}

			if string(got) != tt.want {
				t.Errorf("marshalSortedJSON(%v) = %q, want %q", tt.data, string(got), tt.want)
			}
		})
	}
}

func TestMarshalSortedJSONUnsupportedValue(t *testing.T) {
	got, err := marshalSortedJSON(map[string]interface{}{"a": func() {}})
	if err == nil {
		t.Fatalf("expected an error for an unsupported value, got %q", string(got))
	}

	if got != nil {
		t.Errorf("expected nil bytes on error, got %q", string(got))
	}
}

func TestMarshalSortedJSONRecursive(t *testing.T) {
	tests := []struct {
		name   string
		value  interface{}
		indent int
		want   string
	}{
		{
			name:   "empty map",
			value:  map[string]interface{}{},
			indent: 0,
			want:   "{}",
		},
		{
			name:   "empty array",
			value:  []interface{}{},
			indent: 0,
			want:   "[]",
		},
		{
			name:   "primitive array",
			value:  []interface{}{1.0, "a", true, nil},
			indent: 0,
			want:   "[\n  1,\n  \"a\",\n  true,\n  null\n]",
		},
		{
			name:   "array with indent",
			value:  []interface{}{1.0},
			indent: 1,
			want:   "[\n    1\n  ]",
		},
		{
			name:   "nested empty containers",
			value:  map[string]interface{}{"a": map[string]interface{}{}, "b": []interface{}{}},
			indent: 0,
			want:   "{\n  \"a\": {},\n  \"b\": []\n}",
		},
		{
			name: "deep nesting",
			value: map[string]interface{}{
				"a": map[string]interface{}{
					"b": map[string]interface{}{"c": 1.0},
				},
			},
			indent: 0,
			want:   "{\n  \"a\": {\n    \"b\": {\n      \"c\": 1\n    }\n  }\n}",
		},
		{
			name:   "primitive value",
			value:  "text",
			indent: 0,
			want:   `"text"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := marshalSortedJSONRecursive(tt.value, tt.indent)
			if err != nil {
				t.Fatalf("marshalSortedJSONRecursive(%v, %d) returned unexpected error: %v", tt.value, tt.indent, err)
			}

			if string(got) != tt.want {
				t.Errorf("marshalSortedJSONRecursive(%v, %d) = %q, want %q", tt.value, tt.indent, string(got), tt.want)
			}
		})
	}
}

func TestMarshalSortedJSONRecursiveUnsupportedValue(t *testing.T) {
	got, err := marshalSortedJSONRecursive(map[string]interface{}{"a": make(chan int)}, 0)
	if err == nil {
		t.Fatalf("expected an error for an unsupported value, got %q", string(got))
	}

	if got != nil {
		t.Errorf("expected nil bytes on error, got %q", string(got))
	}
}
