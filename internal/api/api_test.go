package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/store"
)

func TestJobSearchAndWorkspace(t *testing.T) {
	t.Setenv("DATABASE_URL", os.Getenv("HIREPLZ_TEST_DATABASE_URL"))
	t.Setenv("SQLITE_PATH", filepath.Join(t.TempDir(), "hireplz.db"))
	t.Setenv("COOKIE_SECURE", "false")
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = catalog.Seed(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("DELETE FROM jobs WHERE source='fixture'"); err != nil {
		t.Fatal(err)
	}
	fixture := []catalog.Job{{
		ID: "test-live-one", Title: "QA Platform Engineer", Company: "Test Fixture", City: "Bengaluru", Country: "India",
		Mode: "Remote", Skills: []string{"Go"}, URL: "https://example.com/posting-one", Posted: store.Now(),
	}}
	if err = catalog.ReplaceBoard(context.Background(), db, "fixture", "one", fixture); err != nil {
		t.Fatal(err)
	}
	fixture[0].ID, fixture[0].URL = "test-live-two", "https://example.com/posting-two"
	if err = catalog.ReplaceBoard(context.Background(), db, "fixture", "two", fixture); err != nil {
		t.Fatal(err)
	}
	app := New(db)
	call := func(method, path string, body any, cookie *http.Cookie, expect int) (string, []*http.Cookie) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := app.Test(req, 10000)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		value, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != expect {
			t.Fatalf("%s %s: want %d, got %d %s", method, path, expect, res.StatusCode, value)
		}
		return string(value), res.Cookies()
	}
	includes := func(got, want string) {
		t.Helper()
		if !strings.Contains(got, want) {
			t.Fatalf("want %q in %s", want, got)
		}
	}
	got, _ := call("GET", "/api/v1/jobs?q=show+me+backend+fresher+in+Bengaluru", nil, nil, 200)
	includes(got, "orbit-backend")
	got, _ = call("GET", "/api/v1/jobs?q=QA+platform", nil, nil, 200)
	includes(got, `"total":1`)
	if err = catalog.ReplaceBoard(context.Background(), db, "fixture", "two", nil); err != nil {
		t.Fatal(err)
	}
	got, _ = call("GET", "/api/v1/jobs/test-live-two", nil, nil, 200)
	includes(got, `"active":0`)
	for range 2 {
		if err = catalog.ReplaceBoard(context.Background(), db, "fixture", "two", fixture); err != nil {
			t.Fatal(err)
		}
		if err = catalog.ReplaceBoard(context.Background(), db, "fixture", "two", nil); err != nil {
			t.Fatal(err)
		}
	}
	if err = catalog.ReplaceBoard(context.Background(), db, "fixture", "two", fixture); err != nil {
		t.Fatal(err)
	}
	got, _ = call("GET", "/api/v1/jobs/test-live-two", nil, nil, 200)
	includes(got, `"signal":"relisted"`)
	got, _ = call("GET", "/api/v1/jobs?q=QA+platform&signal=hide", nil, nil, 200)
	includes(got, `"id":"test-live-one"`)

	got, _ = call("GET", "/api/v1/jobs?country=&q=backend", nil, nil, 200)
	includes(got, "spruce-backend")
	call("GET", "/api/v1/applications", nil, nil, 401)
	register := func() (*http.Cookie, fiber.Map) {
		t.Helper()
		credentials := fiber.Map{"email": store.ID()[:12] + "@example.com", "password": "example-passphrase"}
		_, cookies := call("POST", "/api/v1/auth/register", credentials, nil, 200)
		if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].Value == "" {
			t.Fatalf("missing session cookie")
		}
		return cookies[0], credentials
	}
	alice, credentials := register()
	bob, _ := register()
	call("PUT", "/api/v1/applications/orbit-backend", fiber.Map{"stage": "interview", "note": "Next Tuesday"}, alice, 200)
	got, _ = call("GET", "/api/v1/applications", nil, bob, 200)
	includes(got, `"data":[]`)
	got, _ = call("GET", "/api/v1/applications", nil, alice, 200)
	includes(got, "Next Tuesday")
	call("POST", "/api/v1/inbox", fiber.Map{"jobId": "orbit-backend", "subject": "Interview", "body": "Tuesday works"}, bob, 404)
	call("POST", "/api/v1/inbox", fiber.Map{"jobId": "orbit-backend", "subject": "Interview", "body": "Tuesday works"}, alice, 200)
	call("PUT", "/api/v1/profile", fiber.Map{"skills": "Go,Redis"}, alice, 200)
	got, _ = call("POST", "/api/v1/fit", fiber.Map{"jobId": "orbit-backend"}, alice, 200)
	includes(got, `"score":67`)
	call("POST", "/api/v1/searches", fiber.Map{"name": "Backend roles", "filters": fiber.Map{"q": "backend"}, "channel": "none"}, alice, 200)
	got, _ = call("GET", "/api/v1/searches", nil, alice, 200)
	includes(got, "Backend roles")
	got, _ = call("POST", "/api/v1/mcp", fiber.Map{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": fiber.Map{"name": "search_jobs", "arguments": fiber.Map{"q": "backend", "country": "India"}}}, nil, 200)
	includes(got, "orbit-backend")
	call("DELETE", "/api/v1/applications/orbit-backend", nil, alice, 204)
	got, _ = call("GET", "/api/v1/inbox", nil, alice, 200)
	includes(got, `"data":[]`)
	call("POST", "/api/v1/auth/logout", nil, alice, 200)
	call("GET", "/api/v1/auth/me", nil, alice, 401)
	call("POST", "/api/v1/auth/login", credentials, nil, 200)
}
