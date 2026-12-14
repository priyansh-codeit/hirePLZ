package sources

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(request *http.Request) (*http.Response, error) { return fn(request) }

func fixture(body string) *http.Client {
	return &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
}

func TestProviderSnapshots(t *testing.T) {
	board := storage.Board{Provider: "greenhouse", Key: "example", Company: "Example"}
	jobs, err := greenhouse(context.Background(), fixture(`{"jobs":[{"id":42,"title":"Junior Backend Engineer","location":{"name":"Bangalore, India"},"absolute_url":"https://example.com/jobs/42","content":"&lt;p&gt;Write PostgreSQL-backed services.&lt;/p&gt;"}]}`), board)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("Greenhouse: %v, %v", jobs, err)
	}
	job := jobs[0]
	if job.SourceID != "42" || job.Country != "India" || job.Level != "Entry level" || strings.Contains(job.Description, "<") || !job.PostedAt.IsZero() {
		t.Fatalf("unexpected normalization: %+v", job)
	}
	if _, err := greenhouse(context.Background(), fixture(`{"message":"unavailable"}`), board); err == nil {
		t.Fatal("incomplete snapshot could close a board")
	}
	board.Provider = "lever"
	jobs, err = lever(context.Background(), fixture(`[{"id":"42","text":"Senior Engineer","hostedUrl":"https://jobs.lever.co/example/42","descriptionPlain":"Python services","createdAt":1770000000000,"workplaceType":"remote","categories":{"location":"Remote, India","commitment":"Full-time"}}]`), board)
	if err != nil || len(jobs) != 1 || jobs[0].Mode != "Remote" || jobs[0].Type != "Full-time" || jobs[0].PostedAt.IsZero() {
		t.Fatalf("unexpected Lever snapshot: %+v, %v", jobs, err)
	}
}
