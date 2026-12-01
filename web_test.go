package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	d := &demoServer{}
	h := d.handler(ctx)
	defer func() { cancel(); d.wg.Wait() }()
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(method, path, strings.NewReader(body)))
		return r
	}
	if r := request("GET", "/", ""); r.Code != 200 || !strings.Contains(r.Body.String(), "Un message.") {
		t.Fatal("interface non servie")
	}
	for _, body := range []string{`{}`, `{"scenario":"absent"}`, `{"scenario":"normal"} {}`} {
		if r := request("POST", "/api/run", body); r.Code != 400 {
			t.Fatalf("requête invalide acceptée : %d", r.Code)
		}
	}
	if r := request("POST", "/api/run", `{"scenario":"normal"}`); r.Code != http.StatusAccepted {
		t.Fatal(r.Code)
	}
	if r := request("POST", "/api/run", `{"scenario":"normal"}`); r.Code != http.StatusConflict {
		t.Fatal("deux exécutions concurrentes acceptées")
	}
	if r := request("GET", "/api/state", ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"running":true`) {
		t.Fatal(r.Body.String())
	}
	if r := request("POST", "/api/stop", ""); r.Code != 200 {
		t.Fatal(r.Code)
	}
}
