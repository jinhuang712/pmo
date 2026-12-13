package cli

import "testing"

func TestSelectKeys(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, in string
		fields   []string
		want     string
		wantErr  bool
	}{
		{"object, in the order named", `{"a":1,"b":"x","c":[1,2]}`, []string{"c", "a"}, `{"c":[1,2],"a":1}`, false},
		{"array of objects", `[{"a":1,"b":2},{"a":3,"b":4}]`, []string{"b"}, `[{"b":2},{"b":4}]`, false},
		{"key that one object lacks", `[{"a":1},{"a":2,"b":3}]`, []string{"b", "a"}, `[{"a":1},{"b":3,"a":2}]`, false},
		{"key that none has", `[{"a":1},{"b":2}]`, []string{"z"}, "", true},
		{"empty array", `[]`, []string{"z"}, `[]`, false},
		{"no object", `["x","y"]`, []string{"z"}, `["x","y"]`, false},
		{"number", `3`, []string{"z"}, `3`, false},
		{"key that only the type has", `{"a":1}`, []string{"b"}, `{}`, false},
	}
	for _, tt := range tests {
		got, err := selectKeys([]byte(tt.in), tt.fields, []string{"a", "b"})
		if (err != nil) != tt.wantErr || string(got) != tt.want {
			t.Errorf("%s: got %q, %v; want %q (error %v)", tt.name, got, err, tt.want, tt.wantErr)
		}
	}
}
