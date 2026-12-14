package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Index struct {
	base, key string
	client    *http.Client
}

func NewIndex(base, key string) *Index {
	if base == "" {
		return nil
	}
	return &Index{base: strings.TrimRight(base, "/"), key: key, client: &http.Client{Timeout: 10 * time.Second}}
}

func (i *Index) call(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, i.base+path, reader)
	if err != nil {
		return err
	}
	if i.key != "" {
		request.Header.Set("Authorization", "Bearer "+i.key)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := i.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("Meilisearch %s %s: %d %s", method, path, response.StatusCode, raw)
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(out)
	}
	return nil
}

func (i *Index) Rank(ctx context.Context, query string) (map[string]int, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var response struct {
		Hits []struct {
			ID string `json:"id"`
		} `json:"hits"`
	}
	err := i.call(ctx, "POST", "/indexes/jobs/search", map[string]any{"q": query, "limit": 250, "attributesToRetrieve": []string{"id"}}, &response)
	order := make(map[string]int, len(response.Hits))
	for rank, item := range response.Hits {
		order[item.ID] = rank
	}
	return order, err
}

func (i *Index) submit(ctx context.Context, method, path string, body any, allowExists bool) error {
	var task struct {
		UID int `json:"taskUid"`
	}
	if err := i.call(ctx, method, path, body, &task); err != nil {
		return err
	}
	timer := time.NewTicker(180 * time.Millisecond)
	defer timer.Stop()
	for {
		var state struct {
			Status string `json:"status"`
			Error  struct{ Code, Message string }
		}
		if err := i.call(ctx, "GET", fmt.Sprintf("/tasks/%d", task.UID), nil, &state); err != nil {
			return err
		}
		switch state.Status {
		case "succeeded":
			return nil
		case "failed", "canceled":
			if allowExists && state.Error.Code == "index_already_exists" {
				return nil
			}
			return fmt.Errorf("Meilisearch task %d %s: %s", task.UID, state.Status, state.Error.Message)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (i *Index) Replace(ctx context.Context, jobs []Job) error {
	if err := i.submit(ctx, "POST", "/indexes", map[string]string{"uid": "jobs", "primaryKey": "id"}, true); err != nil {
		return err
	}
	temporary := fmt.Sprintf("jobs_%d", time.Now().UnixNano())
	if err := i.submit(ctx, "POST", "/indexes", map[string]string{"uid": temporary, "primaryKey": "id"}, false); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = i.submit(cleanup, "DELETE", "/indexes/"+temporary, nil, false)
	}()
	if err := i.submit(ctx, "PATCH", "/indexes/"+temporary+"/settings", map[string][]string{
		"searchableAttributes": {"title", "company", "skills", "location", "description"},
		"filterableAttributes": {"country", "location", "mode", "level", "type", "ghost"},
		"sortableAttributes":   {"postedAt", "title"},
	}, false); err != nil {
		return err
	}
	for start := 0; start < len(jobs); start += 300 {
		if err := i.submit(ctx, "POST", "/indexes/"+temporary+"/documents", jobs[start:min(start+300, len(jobs))], false); err != nil {
			return err
		}
	}
	return i.submit(ctx, "POST", "/swap-indexes", []map[string][]string{{"indexes": {"jobs", temporary}}}, false)
}
