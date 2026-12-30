package proxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRustURLGroundTruthVectors(t *testing.T) {
	var corpus struct {
		URLs []struct {
			Input string `json:"input"`
			AsStr string `json:"as_str"`
			Port  *int   `json:"port"`
		} `json:"url"`
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "baseline", "ground-truth.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.URLs) == 0 {
		t.Fatal("Rust URL baseline vectors are empty")
	}
	for _, tc := range corpus.URLs {
		t.Run(tc.Input, func(t *testing.T) {
			got, err := ParseURL(tc.Input)
			if err != nil {
				t.Fatal(err)
			}
			if got.String() != tc.AsStr {
				t.Errorf("String() = %q, want %q", got.String(), tc.AsStr)
			}
			port, present := Port(got)
			if tc.Port == nil {
				if present {
					t.Errorf("Port() = %d, want absent", port)
				}
			} else if !present || int(port) != *tc.Port {
				t.Errorf("Port() = %d, present=%t, want %d", port, present, *tc.Port)
			}
		})
	}
}
