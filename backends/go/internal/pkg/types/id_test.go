package types

import "testing"

func TestIDUnmarshalJSONValidation(t *testing.T) {
	valid := []struct {
		raw  string
		want ID
	}{
		{`"1234567890123456789"`, ID(1234567890123456789)},
		{`123`, ID(123)},
		{`"0"`, ID(0)},
		{`0`, ID(0)},
		{`""`, ID(0)},
		{`null`, ID(0)},
	}
	for _, tc := range valid {
		var got ID
		if err := got.UnmarshalJSON([]byte(tc.raw)); err != nil {
			t.Errorf("UnmarshalJSON(%s) unexpected error: %v", tc.raw, err)
		} else if got != tc.want {
			t.Errorf("UnmarshalJSON(%s) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	invalid := []string{
		`-1`,
		`"-1"`,
		`"-999"`,
		`"""123"""`,
		`"123`,
		`123"`,
		`"abc"`,
	}
	for _, raw := range invalid {
		var got ID
		if err := got.UnmarshalJSON([]byte(raw)); err == nil {
			t.Errorf("UnmarshalJSON(%s) expected error, got %d", raw, got)
		}
	}
}
