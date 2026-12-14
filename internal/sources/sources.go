package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

var boardPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
var tags = regexp.MustCompile(`<[^>]*>`)

var Providers = map[string]func(context.Context, *http.Client, storage.Board) ([]catalog.Job, error){
	"greenhouse": greenhouse, "lever": lever,
}

func Valid(b storage.Board) bool {
	return Providers[b.Provider] != nil && boardPattern.MatchString(b.Key) && strings.TrimSpace(b.Company) != "" && len(b.Company) <= 120
}

func fetch(ctx context.Context, client *http.Client, endpoint string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "hirePLZ/1.0")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return fmt.Errorf("board returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 24<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode board: %w", err)
	}
	return nil
}

func makeJob(b storage.Board, id, title, location, description, apply string, date time.Time) (catalog.Job, error) {
	u, err := url.Parse(apply)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.TrimSpace(id) == "" || strings.TrimSpace(title) == "" {
		return catalog.Job{}, errors.New("invalid job in board response")
	}
	levelDate := date
	job := catalog.Job{SourceID: id, Board: b.Key, Company: b.Company, Title: title, Location: location,
		Description: strings.TrimSpace(tags.ReplaceAllString(html.UnescapeString(description), " ")),
		URL:         apply, Provider: b.Provider, PostedAt: date}
	catalog.Normalize(&job)
	job.PostedAt = levelDate
	return job, nil
}

func greenhouse(ctx context.Context, client *http.Client, b storage.Board) ([]catalog.Job, error) {
	var payload struct {
		Jobs *[]struct {
			ID       json.Number `json:"id"`
			Title    string      `json:"title"`
			Location struct {
				Name string `json:"name"`
			} `json:"location"`
			Content   string     `json:"content"`
			URL       string     `json:"absolute_url"`
			Published *time.Time `json:"first_published"`
		} `json:"jobs"`
	}
	if err := fetch(ctx, client, "https://boards-api.greenhouse.io/v1/boards/"+b.Key+"/jobs?content=true", &payload); err != nil {
		return nil, err
	}
	if payload.Jobs == nil {
		return nil, errors.New("missing Greenhouse jobs array")
	}
	jobs := make([]catalog.Job, 0, len(*payload.Jobs))
	for _, item := range *payload.Jobs {
		var published time.Time
		if item.Published != nil {
			published = *item.Published
		}
		job, err := makeJob(b, item.ID.String(), item.Title, item.Location.Name, item.Content, item.URL, published)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

func lever(ctx context.Context, client *http.Client, b storage.Board) ([]catalog.Job, error) {
	type entry struct {
		ID          string                                `json:"id"`
		Title       string                                `json:"text"`
		Description string                                `json:"descriptionPlain"`
		URL         string                                `json:"hostedUrl"`
		Created     int64                                 `json:"createdAt"`
		Workplace   string                                `json:"workplaceType"`
		Categories  struct{ Location, Commitment string } `json:"categories"`
	}
	const batchSize = 100
	jobs := []catalog.Job{}
	seen := map[string]bool{}
	for offset := 0; offset < 20000; offset += batchSize {
		var payload []entry
		endpoint := fmt.Sprintf("https://api.lever.co/v0/postings/%s?mode=json&limit=%d&skip=%d", b.Key, batchSize, offset)
		if err := fetch(ctx, client, endpoint, &payload); err != nil {
			return nil, err
		}
		if payload == nil {
			return nil, errors.New("missing Lever jobs array")
		}
		for _, item := range payload {
			if seen[item.ID] {
				return nil, errors.New("duplicate Lever posting across pages")
			}
			seen[item.ID] = true
			var created time.Time
			if item.Created > 0 {
				created = time.UnixMilli(item.Created).UTC()
			}
			job, err := makeJob(b, item.ID, item.Title, item.Categories.Location, item.Description, item.URL, created)
			if err != nil {
				return nil, err
			}
			if mode := map[string]string{"remote": "Remote", "hybrid": "Hybrid", "onsite": "On-site", "on-site": "On-site"}[strings.ToLower(item.Workplace)]; mode != "" {
				job.Mode = mode
			}
			if kind := map[string]string{"full-time": "Full-time", "full time": "Full-time", "part-time": "Part-time", "contract": "Contract", "internship": "Internship", "intern": "Internship"}[strings.ToLower(item.Categories.Commitment)]; kind != "" {
				job.Type = kind
			}
			jobs = append(jobs, job)
		}
		if len(payload) < batchSize {
			return jobs, nil
		}
	}
	return nil, errors.New("Lever pagination exceeded 20000 records")
}
