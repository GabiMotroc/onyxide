package shared

import (
	"bytes"
	"strings"
	"testing"
)

func TestConfirm(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{"yes lowercase", "y\n", true},
		{"yes uppercase", "Y\n", true},
		{"yes full word", "yes\n", true},
		{"windows crlf", "y\r\n", true},
		{"surrounding whitespace", "  y  \n", true},
		{"no lowercase", "n\n", false},
		{"no uppercase", "N\n", false},
		{"no full word", "no\n", false},
		{"retry then accept", "maybe\ny\n", true},
		{"retry then abort", "maybe\nn\n", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			got, err := Confirm(strings.NewReader(tt.input), &out, "proceed? ")
			if err != nil {
				t.Fatalf("Confirm() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Confirm() = %v, want %v", got, tt.want)
			}
			if !strings.Contains(out.String(), "proceed? ") {
				t.Errorf("Confirm() output = %q, want it to contain the prompt", out.String())
			}
		})
	}
}

func TestConfirmEOF(t *testing.T) {
	_, err := Confirm(strings.NewReader(""), &bytes.Buffer{}, "proceed? ")
	if err == nil {
		t.Fatal("Confirm() with EOF input: err = nil, want error")
	}
}
