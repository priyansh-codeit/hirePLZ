package ats

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"golang.org/x/net/html"
)

var boardPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)
var client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, previous []*http.Request) error {
	if len(previous) >= 3 || !strings.EqualFold(req.URL.Hostname(), previous[0].URL.Hostname()) || req.URL.Scheme != "https" {
		return http.ErrUseLastResponse
	}
	return nil
}}

type Board struct {
	Provider string `json:"provider"`
	Slug     string `json:"board"`
	Company  string `json:"company"`
	Country  string `json:"country"`
}
type entry struct {
	id, title, location, description, url, mode string
	posted                                      time.Time
}

func Fetch(ctx context.Context, b Board) ([]catalog.Job, error) {
	if !boardPattern.MatchString(b.Slug) || strings.TrimSpace(b.Company) == "" {
		return nil, fmt.Errorf("a board slug and company name are required")
	}
	var records []entry
	var err error
	switch strings.ToLower(b.Provider) {
	case "greenhouse":
		records, err = greenhouse(ctx, b.Slug)
	case "lever":
		records, err = lever(ctx, b.Slug)
	case "ashby":
		records, err = ashby(ctx, b.Slug)
	default:
		return nil, fmt.Errorf("unsupported ATS provider %q", b.Provider)
	}
	if err != nil {
		return nil, err
	}
	jobs := make([]catalog.Job, 0, len(records))
	seen := make(map[string]bool, len(records))
	for _, r := range records {
		parsed, err := url.Parse(r.url)
		if r.id == "" || strings.TrimSpace(r.title) == "" || err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return nil, fmt.Errorf("provider returned an invalid posting")
		}
		key := sha256.Sum256([]byte(strings.ToLower(b.Provider) + "/" + strings.ToLower(b.Slug) + "/" + r.id))
		id := hex.EncodeToString(key[:16])
		if seen[id] {
			return nil, fmt.Errorf("provider returned duplicate ID %q", r.id)
		}
		seen[id] = true
		j := catalog.Job{ID: id, Title: strings.TrimSpace(r.title), Company: b.Company, Description: plain(r.description), URL: parsed.String(), Mode: r.mode}
		j.City, j.Country = location(r.location, b.Country)
		if r.posted.IsZero() {
			r.posted = time.Now()
		}
		j.Posted = r.posted.Unix()
		classify(&j)
		jobs = append(jobs, j)
	}
	return jobs, nil
}
func get(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "HirePLZ-ATS/1.0")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("provider responded with HTTP %d", res.StatusCode)
	}
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if len(data) > limit {
		return fmt.Errorf("board response exceeds %d bytes", limit)
	}
	return json.Unmarshal(data, out)
}
func greenhouse(ctx context.Context, board string) ([]entry, error) {
	var data struct {
		Jobs *[]struct {
			ID       int64
			Title    string
			Location struct{ Name string }
			Content  string
			URL      string    `json:"absolute_url"`
			Updated  time.Time `json:"updated_at"`
		}
	}
	if err := get(ctx, "https://boards-api.greenhouse.io/v1/boards/"+board+"/jobs?content=true", &data); err != nil {
		return nil, err
	}
	if data.Jobs == nil {
		return nil, fmt.Errorf("missing Greenhouse postings")
	}
	jobs := make([]entry, 0, len(*data.Jobs))
	for _, j := range *data.Jobs {
		if j.ID <= 0 {
			return nil, fmt.Errorf("missing Greenhouse ID")
		}
		jobs = append(jobs, entry{strconv.FormatInt(j.ID, 10), j.Title, j.Location.Name, j.Content, j.URL, "", j.Updated})
	}
	return jobs, nil
}
func lever(ctx context.Context, board string) ([]entry, error) {
	var data []struct {
		ID               string
		Text             string
		Categories       struct{ Location string }
		DescriptionPlain string
		HostedURL        string
		WorkplaceType    string
		CreatedAt        int64
	}
	if err := get(ctx, "https://api.lever.co/v0/postings/"+board+"?mode=json", &data); err != nil {
		return nil, err
	}
	if data == nil {
		return nil, fmt.Errorf("missing Lever postings")
	}
	jobs := make([]entry, 0, len(data))
	for _, j := range data {
		var posted time.Time
		if j.CreatedAt > 0 {
			posted = time.UnixMilli(j.CreatedAt)
		}
		jobs = append(jobs, entry{j.ID, j.Text, j.Categories.Location, j.DescriptionPlain, j.HostedURL, j.WorkplaceType, posted})
	}
	return jobs, nil
}
func ashby(ctx context.Context, board string) ([]entry, error) {
	var data struct {
		Jobs *[]struct {
			ID, Title, Location, DescriptionPlain, JobURL, WorkplaceType string
			PublishedAt                                                  time.Time
			IsListed                                                     *bool
		}
	}
	if err := get(ctx, "https://api.ashbyhq.com/posting-api/job-board/"+board, &data); err != nil {
		return nil, err
	}
	if data.Jobs == nil {
		return nil, fmt.Errorf("missing Ashby postings")
	}
	jobs := make([]entry, 0, len(*data.Jobs))
	for _, j := range *data.Jobs {
		if j.IsListed != nil && !*j.IsListed {
			continue
		}
		if j.ID == "" {
			j.ID = j.JobURL
		}
		jobs = append(jobs, entry{j.ID, j.Title, j.Location, j.DescriptionPlain, j.JobURL, j.WorkplaceType, j.PublishedAt})
	}
	return jobs, nil
}
func plain(value string) string {
	decoded := value
	if strings.Contains(value, "&lt;") {
		decoded = html.UnescapeString(value)
	}
	if strings.Contains(decoded, "<") {
		node, err := html.Parse(strings.NewReader(decoded))
		if err == nil {
			var parts []string
			var walk func(*html.Node)
			walk = func(n *html.Node) {
				if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style") {
					return
				}
				if n.Type == html.TextNode {
					if text := strings.TrimSpace(n.Data); text != "" {
						parts = append(parts, text)
					}
				}
				for child := n.FirstChild; child != nil; child = child.NextSibling {
					walk(child)
				}
			}
			walk(node)
			decoded = strings.Join(parts, "\n")
		}
	}
	runes := []rune(strings.TrimSpace(decoded))
	return string(runes[:min(len(runes), 20000)])
}

var countries = []string{"India", "United States", "United Kingdom", "Canada", "Germany", "Singapore", "Australia", "France", "Japan", "Brazil", "Ireland", "Netherlands", "Spain"}
var indianCities = map[string]string{"bangalore": "Bengaluru", "bengaluru": "Bengaluru", "gurgaon": "Gurugram", "gurugram": "Gurugram", "new delhi": "Delhi", "delhi": "Delhi", "mumbai": "Mumbai", "chennai": "Chennai", "hyderabad": "Hyderabad", "pune": "Pune", "noida": "Noida"}
var remoteLocation = regexp.MustCompile(`(?i)^(remote|worldwide|hybrid|on[- ]?site)$|(?i)^(remote|hybrid)\s*[-–(]\s*`)

func location(raw, fallback string) (string, string) {
	raw = strings.TrimSpace(raw)
	for _, country := range countries {
		if strings.EqualFold(raw, country) {
			return "", country
		}
	}
	city, _, _ := strings.Cut(raw, ",")
	city = strings.TrimSpace(strings.TrimSuffix(remoteLocation.ReplaceAllString(city, ""), ")"))
	if v := indianCities[strings.ToLower(city)]; v != "" {
		return v, "India"
	}
	for _, country := range countries {
		if regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(country) + `\b`).MatchString(raw) {
			return city, country
		}
	}
	return city, fallback
}

var skills = []string{"Go", "Python", "Java", "JavaScript", "TypeScript", "React", "Svelte", "SQL", "PostgreSQL", "Redis", "Kubernetes", "Docker", "Terraform", "AWS", "Azure", "Figma", "Pandas", "PyTorch", "Tableau", "GraphQL", "Kafka", "HTML", "CSS", "Git"}
var skillPatterns = func() []*regexp.Regexp {
	patterns := make([]*regexp.Regexp, 0, len(skills))
	for _, skill := range skills {
		if skill == "Go" {
			patterns = append(patterns, regexp.MustCompile(`\b(Golang|Go (developer|engineer|programming|language)|with Go|Go,)`))
			continue
		}
		patterns = append(patterns, regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(skill)+`\b`))
	}
	return patterns
}()

func classify(j *catalog.Job) {
	text := strings.ToLower(j.Title)
	levels := []struct {
		label  string
		tokens []string
	}{
		{"Intern", []string{"intern", "internship"}}, {"Staff", []string{"staff", "principal"}}, {"Senior", []string{"senior", "sr."}}, {"Junior", []string{"junior", "fresher", "graduate", "entry level"}}, {"Mid-level", []string{"mid-level", "intermediate"}},
	}
	padded := " " + strings.Join(strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" /,-:()[]", r) }), " ") + " "
	for _, level := range levels {
		for _, token := range level.tokens {
			if strings.Contains(padded, " "+token+" ") {
				j.Level = level.label
				break
			}
		}
		if j.Level != "" {
			break
		}
	}
	mode := strings.ToLower(j.Mode)
	switch {
	case mode == "remote" || strings.Contains(padded, " remote "):
		j.Mode = "Remote"
	case mode == "hybrid" || strings.Contains(padded, " hybrid "):
		j.Mode = "Hybrid"
	case mode == "on-site" || mode == "onsite" || strings.Contains(padded, " on site "):
		j.Mode = "On-site"
	default:
		j.Mode = ""
	}
	for i, pattern := range skillPatterns {
		if pattern.MatchString(j.Title + " " + j.Description) {
			j.Skills = append(j.Skills, skills[i])
		}
	}
}
