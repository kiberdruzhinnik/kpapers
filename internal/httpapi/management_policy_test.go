package httpapi

import (
	"net/http"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
)

func TestPolicyMutationRoutesMatchStatusContracts(t *testing.T) {
	database := testdb.New(t)
	testdb.Scope(t, database, "feed-a", "Feed A", "month-a", 2026, 1)
	testdb.Document(t, database, "doc-a", "month-a", "/doc-a.pdf", "2026-01-01 Article.pdf", "publish", "success", nil)
	runtime := config.FromLookup(func(string) (string, bool) { return "", false })
	router := testRouterWithRuntime(t, database, runtime)
	const validCookie = "kpapers_session=NDEwMjQ0NDgwMDpZbUZ6Wld4cGJtVcsrAoqs63xlk9QFl1A1_NyNYNOgKBxhwVImq6iIi1YR"

	for _, test := range []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "promotion include", method: http.MethodPut, path: "/api/management/documents/doc-a/promotion", body: `{"override_value":"include"}`, want: http.StatusNoContent},
		{name: "promotion clear", method: http.MethodPut, path: "/api/management/documents/doc-a/promotion", body: `{}`, want: http.StatusNoContent},
		{name: "promotion invalid", method: http.MethodPut, path: "/api/management/documents/doc-a/promotion", body: `{"override_value":"automatic"}`, want: http.StatusBadRequest},
		{name: "promotion missing document", method: http.MethodPut, path: "/api/management/documents/missing/promotion", body: `{}`, want: http.StatusNotFound},
		{name: "promotion invalid missing document", method: http.MethodPut, path: "/api/management/documents/missing/promotion", body: `{"override_value":"automatic"}`, want: http.StatusBadRequest},
		{name: "archive feed", method: http.MethodPost, path: "/api/management/feeds/feed-a/archive", want: http.StatusNoContent},
		{name: "restore feed", method: http.MethodPost, path: "/api/management/feeds/feed-a/restore", want: http.StatusNoContent},
		{name: "archive missing feed", method: http.MethodPost, path: "/api/management/feeds/missing/archive", want: http.StatusNotFound},
		{name: "archive year", method: http.MethodPost, path: "/api/management/feeds/feed-a/years/2026/archive", want: http.StatusNoContent},
		{name: "restore year", method: http.MethodPost, path: "/api/management/feeds/feed-a/years/2026/restore", want: http.StatusNoContent},
		{name: "restore missing year", method: http.MethodPost, path: "/api/management/feeds/feed-a/years/1999/restore", want: http.StatusNotFound},
		{name: "archive month", method: http.MethodPost, path: "/api/management/months/month-a/archive", want: http.StatusNoContent},
		{name: "restore month", method: http.MethodPost, path: "/api/management/months/month-a/restore", want: http.StatusNoContent},
		{name: "archive missing month", method: http.MethodPost, path: "/api/management/months/missing/archive", want: http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			var body []byte
			if test.body != "" {
				body = []byte(test.body)
			}
			response := request(router, test.method, test.path, validCookie, body)
			if response.Code != test.want {
				t.Fatalf("response status = %d, want %d; body=%q", response.Code, test.want, response.Body.String())
			}
		})
	}
}
