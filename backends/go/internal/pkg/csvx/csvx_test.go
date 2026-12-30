package csvx

import (
	"bytes"
	"strings"
	"testing"
)

func TestSafeCell(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"alice", "alice"},
		{"12345", "12345"},
		{"=CMD|' /C calc'!A0", "'=CMD|' /C calc'!A0"},
		{"+1+1", "'+1+1"},
		{"-2+3", "'-2+3"},
		{"@SUM(1+1)", "'@SUM(1+1)"},
		{"\t=1+1", "'\t=1+1"},
		{"\r=1+1", "'\r=1+1"},
		{"   =1+1", "'   =1+1"},
		{"\n+cmd", "'\n+cmd"},
		{"  normal text", "  normal text"},
	}
	for _, tc := range cases {
		if got := SafeCell(tc.in); got != tc.want {
			t.Errorf("SafeCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEncodeBOMAndFormulaProtection(t *testing.T) {
	data, err := Encode([]string{"Name", "Note"}, [][]string{
		{"alice", "=1+1"},
		{"bob", "hello, world"},
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("expected UTF-8 BOM prefix")
	}
	text := string(data[3:])
	if !strings.Contains(text, "Name,Note\n") || !strings.Contains(text, "alice,'=1+1\n") || !strings.Contains(text, `bob,"hello, world"`) {
		t.Fatalf("unexpected CSV output:\n%s", text)
	}
}
