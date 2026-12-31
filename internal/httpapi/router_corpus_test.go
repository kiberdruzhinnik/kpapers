package httpapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type baselineHTTPCase struct {
	ID         string            `json:"id"`
	Method     string            `json:"method"`
	Path       string            `json:"path"`
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	BodyBase64 string            `json:"body_base64"`
}

func TestRouterMatchesRustHTTPResponseCorpus(t *testing.T) {
	corpusPath := filepath.Join("..", "..", "testdata", "baseline", "http-response-corpus.json")
	contents, err := os.ReadFile(corpusPath)
	if err != nil {
		t.Fatal(err)
	}
	var cases []baselineHTTPCase
	if err := json.Unmarshal(contents, &cases); err != nil {
		t.Fatalf("decode Rust HTTP response corpus: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("Rust HTTP response corpus is empty")
	}

	router := testRouter(t)
	for _, baseline := range cases {
		baseline := baseline
		t.Run(baseline.ID, func(t *testing.T) {
			body := baselineRequestBody(baseline.ID)
			req := httptest.NewRequest(baseline.Method, baseline.Path, bytes.NewReader(body))
			if body != nil {
				req.Header.Set("Content-Type", "application/json")
			}
			if baselineRequiresSession(baseline.ID) {
				req.Header.Set("Cookie", "kpapers_session=NDEwMjQ0NDgwMDpZbUZ6Wld4cGJtVcsrAoqs63xlk9QFl1A1_NyNYNOgKBxhwVImq6iIi1YR")
			}

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			if recorder.Code != baseline.Status {
				t.Errorf("status = %d, want %d", recorder.Code, baseline.Status)
			}
			wantBody, err := base64.StdEncoding.DecodeString(baseline.BodyBase64)
			if err != nil {
				t.Fatalf("decode expected response body: %v", err)
			}
			if !bytes.Equal(recorder.Body.Bytes(), wantBody) {
				t.Errorf("body = %q, want %q", recorder.Body.Bytes(), wantBody)
			}

			headerNames := make([]string, 0, len(baseline.Headers))
			for name := range baseline.Headers {
				headerNames = append(headerNames, name)
			}
			sort.Strings(headerNames)
			for _, name := range headerNames {
				want := baseline.Headers[name]
				got := recorder.Header().Get(name)
				if name == "set-cookie" {
					if !sameCookieAttributes(got, want) {
						t.Errorf("header %q attributes differ: got %q, want %q", name, got, want)
					}
					continue
				}
				if got != want {
					t.Errorf("header %q = %q, want %q", name, got, want)
				}
			}
		})
	}
}

func baselineRequestBody(id string) []byte {
	switch id {
	case "login_valid_credentials", "management_login_valid_credentials":
		return []byte(`{"username":"operator","password":"correct horse"}`)
	case "login_wrong_password":
		return []byte(`{"username":"operator","password":"incorrect password"}`)
	case "login_invalid_json", "management_login_invalid_json":
		return []byte("{broken")
	case "oversized_json_body":
		return bytes.Repeat([]byte(" "), maxJSONBodyBytes+1)
	default:
		return nil
	}
}

func baselineRequiresSession(id string) bool {
	switch id {
	case "management_session_valid_cookie", "path_i64_invalid", "query_bool_invalid":
		return true
	default:
		return false
	}
}

func sameCookieAttributes(got, want string) bool {
	// Login tokens contain an expiry and are intentionally different between
	// baseline capture and replay; their cookie name and attributes stay fixed.
	gotToken, gotAttributes, gotOK := strings.Cut(got, "; ")
	wantToken, wantAttributes, wantOK := strings.Cut(want, "; ")
	if !gotOK || !wantOK || !strings.HasPrefix(gotToken, "kpapers_session=") || !strings.HasPrefix(wantToken, "kpapers_session=") {
		return false
	}
	gotValue := strings.TrimPrefix(gotToken, "kpapers_session=")
	wantValue := strings.TrimPrefix(wantToken, "kpapers_session=")
	return gotValue != "" && wantValue != "" && gotAttributes == wantAttributes
}
