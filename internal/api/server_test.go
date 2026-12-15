package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

func testRequest(t *testing.T, app *fiber.App, method, path string, body any, cookie *http.Cookie, origin string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	request := httptest.NewRequest(method, "http://localhost:3000"+path, reader)
	request.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		request.AddCookie(cookie)
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	response, err := app.Test(request, -1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { response.Body.Close() })
	return response
}

func expectStatus(t *testing.T, response *http.Response, status int) {
	t.Helper()
	if response.StatusCode != status {
		raw, _ := io.ReadAll(response.Body)
		t.Fatalf("status %d, want %d: %s", response.StatusCode, status, raw)
	}
}

func TestCatalogueAndWorkspaceIsolation(t *testing.T) {
	store, err := storage.Open(context.Background(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := New(store, Config{Secret: strings.Repeat("x", 32), Demo: true, Origin: "http://localhost:3000"})
	response := testRequest(t, app, "GET", "/api/v1/jobs?q=backend+fresher+in+Bengaluru", nil, nil, "")
	expectStatus(t, response, 200)
	var result struct{ Data []catalog.Job }
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 1 || result.Data[0].Country != "India" || !result.Data[0].Demo {
		t.Fatalf("unexpected plain-language results: %+v", result.Data)
	}
	job := result.Data[0]
	expectStatus(t, testRequest(t, app, "GET", "/api/v1/workspace", nil, nil, ""), 401)
	expectStatus(t, testRequest(t, app, "POST", "/api/v1/session/demo", nil, nil, "https://other.example"), 403)

	guest := func() *http.Cookie {
		response := testRequest(t, app, "POST", "/api/v1/session/demo", nil, nil, "http://localhost:3000")
		expectStatus(t, response, 200)
		if cookies := response.Cookies(); len(cookies) == 1 && cookies[0].HttpOnly {
			return cookies[0]
		}
		t.Fatal("expected an HTTP-only session cookie")
		return nil
	}
	first, second := guest(), guest()
	expectStatus(t, testRequest(t, app, "PUT", "/api/v1/workspace/bookmark/"+job.ID, map[string]string{}, first, ""), 200)
	response = testRequest(t, app, "GET", "/api/v1/workspace", nil, second, "")
	expectStatus(t, response, 200)
	var entries struct{ Data []storage.Record }
	if err := json.NewDecoder(response.Body).Decode(&entries); err != nil || len(entries.Data) != 0 {
		t.Fatalf("second workspace exposed another user's records: %+v, %v", entries, err)
	}
	score := testRequest(t, app, "POST", "/api/v1/match", map[string]string{"jobId": job.ID, "text": "Go, PostgreSQL"}, nil, "")
	expectStatus(t, score, 200)
	var match struct{ Data catalog.Match }
	if err := json.NewDecoder(score.Body).Decode(&match); err != nil || match.Data.Score != 67 {
		t.Fatalf("skill score: %+v, %v", match, err)
	}
}

func TestAccountsAndInbox(t *testing.T) {
	store, err := storage.Open(context.Background(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := New(store, Config{Secret: strings.Repeat("x", 32)})
	account := map[string]string{"email": "candidate@example.com", "password": "strong-test-pass"}
	response := testRequest(t, app, "POST", "/api/v1/auth/register", account, nil, "")
	expectStatus(t, response, 200)
	cookie := response.Cookies()[0]
	expectStatus(t, testRequest(t, app, "POST", "/api/v1/auth/register", account, nil, ""), 409)
	expectStatus(t, testRequest(t, app, "POST", "/api/v1/auth/login", account, nil, ""), 200)
	badPassword := map[string]string{"email": "candidate@example.com", "password": "wrong-test-pass"}
	expectStatus(t, testRequest(t, app, "POST", "/api/v1/auth/login", badPassword, nil, ""), 401)
	entry := Application{Title: "Platform Engineer", Company: "Example Corp", Stage: "Applied", Reminder: "2027-01-14"}
	expectStatus(t, testRequest(t, app, "PUT", "/api/v1/workspace/application/example-role", entry, cookie, ""), 200)
	message := map[string]string{"subject": "Example Corp Platform Engineer", "text": "Please pick an interview slot."}
	response = testRequest(t, app, "POST", "/api/v1/inbox/import", message, cookie, "")
	expectStatus(t, response, 200)
	raw, err := io.ReadAll(response.Body)
	if err != nil || !bytes.Contains(raw, []byte(`"applicationId":"example-role"`)) {
		t.Fatalf("reply should link to the application: %s, %v", raw, err)
	}
}

func TestMCPSearch(t *testing.T) {
	store, err := storage.Open(context.Background(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	app := New(store, Config{Secret: strings.Repeat("x", 32), Demo: true})
	request := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "search_jobs", "arguments": map[string]any{"q": "backend", "limit": 3}}}
	response := testRequest(t, app, "POST", "/mcp", request, nil, "")
	expectStatus(t, response, 200)
	raw, err := io.ReadAll(response.Body)
	if err != nil || !bytes.Contains(raw, []byte("Razorpay")) {
		t.Fatalf("unexpected MCP result: %s, %v", raw, err)
	}
}
