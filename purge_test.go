package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestParsePurgeRulesValid(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want map[string]int
	}{
		{"single rule", "queue1:0", map[string]int{"queue1": 0}},
		{"comma separated", "queue1:0,queue2:1000", map[string]int{"queue1": 0, "queue2": 1000}},
		{"semicolon separated", "queue1:0;queue2:1000", map[string]int{"queue1": 0, "queue2": 1000}},
		{"spaces and empty entries", " queue1 : 5 ,, ", map[string]int{"queue1": 5}},
		{"colon in queue name", "app:orders:10", map[string]int{"app:orders": 10}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePurgeRules(tt.raw)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParsePurgeRulesInvalid(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{"empty", ""},
		{"only separators", " , ; "},
		{"missing threshold", "queue1"},
		{"empty queue name", ":10"},
		{"threshold is not a number", "queue1:abc"},
		{"negative threshold", "queue1:-1"},
		{"duplicate queue", "queue1:0,queue1:5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules, err := parsePurgeRules(tt.raw)
			if err == nil {
				t.Fatalf("expected an error, got rules %v", rules)
			}
		})
	}
}

func TestPurgeQueueRequest(t *testing.T) {
	var method, path, username, password string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		path = r.URL.EscapedPath()
		username, password, _ = r.BasicAuth()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	cfg := Config{APIURL: server.URL, Username: "user", Password: "pass"}

	err := purgeQueue(cfg, Queue{Name: "a/b", Vhost: "/"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if method != http.MethodDelete {
		t.Errorf("method = %s, want DELETE", method)
	}

	// "/" must stay escaped, otherwise the request targets another resource
	wantPath := "/api/queues/%2F/a%2Fb/contents"
	if path != wantPath {
		t.Errorf("path = %s, want %s", path, wantPath)
	}

	if username != "user" || password != "pass" {
		t.Errorf("basic auth = %s:%s, want user:pass", username, password)
	}
}

func TestPurgeQueueReturnsErrorOnFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, "access refused")
	}))
	defer server.Close()

	err := purgeQueue(Config{APIURL: server.URL}, Queue{Name: "queue1", Vhost: "/"})
	if err == nil {
		t.Fatal("expected an error for HTTP 403")
	}
}
