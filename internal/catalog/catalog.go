package catalog

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Job struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Company     string    `json:"company"`
	Location    string    `json:"location"`
	Country     string    `json:"country"`
	Mode        string    `json:"mode"`
	Level       string    `json:"level"`
	Type        string    `json:"type"`
	Skills      []string  `json:"skills"`
	Description string    `json:"description"`
	URL         string    `json:"url"`
	Provider    string    `json:"provider"`
	PostedAt    time.Time `json:"postedAt"`
	Demo        bool      `json:"demo"`
	Ghost       bool      `json:"ghost"`
	Board       string    `json:"-"`
	SourceID    string    `json:"-"`
	Closed      bool      `json:"-"`
}

type Filters struct {
	Query    string `json:"q"`
	Country  string `json:"country"`
	Location string `json:"location"`
	Mode     string `json:"mode"`
	Level    string `json:"level"`
	Type     string `json:"type"`
	Fresh    bool   `json:"fresh"`
	Sort     string `json:"sort"`
}

var words = regexp.MustCompile(`[a-z0-9+#.]+`)
var tidy = regexp.MustCompile(`[^a-z0-9]+`)
var skills = []string{"Go", "Python", "TypeScript", "JavaScript", "Java", "Kotlin", "Rust", "React", "Svelte", "SQL", "PostgreSQL", "Redis", "AWS", "Docker", "Kubernetes", "Figma", "Spark", "Airflow", "GraphQL", "Terraform", "Linux", "Node.js", "C++", "C#", "Pandas", "dbt"}

func Slug(value string) string {
	return strings.Trim(tidy.ReplaceAllString(strings.ToLower(value), "-"), "-")
}

func Tokens(value string) []string {
	return words.FindAllString(strings.ToLower(value), -1)
}

func containsPhrase(text, phrase string) bool {
	return strings.Contains(" "+strings.Join(Tokens(text), " ")+" ", " "+strings.Join(Tokens(phrase), " ")+" ")
}

func Normalize(job *Job) {
	job.Title = strings.TrimSpace(job.Title)
	job.Location = strings.TrimSpace(job.Location)
	job.Country = "Global"
	for _, city := range []string{"India", "Bengaluru", "Bangalore", "Hyderabad", "Mumbai", "Pune", "Delhi", "Gurgaon", "Gurugram", "Noida", "Chennai", "Kolkata", "Ahmedabad", "Kochi", "Jaipur", "Chandigarh", "NCR", "Indore", "Coimbatore"} {
		if containsPhrase(job.Location, city) {
			job.Country = "India"
			break
		}
	}
	if job.Mode == "" {
		for _, mode := range []string{"hybrid", "remote", "on-site", "onsite"} {
			if containsPhrase(job.Location, mode) || containsPhrase(job.Mode, mode) {
				job.Mode = map[string]string{"hybrid": "Hybrid", "remote": "Remote", "on-site": "On-site", "onsite": "On-site"}[mode]
				break
			}
		}
	}
	if job.Level == "" {
		labels := []struct {
			level string
			terms []string
		}{
			{"Internship", []string{"intern", "internship"}},
			{"Entry level", []string{"junior", "graduate", "fresher", "entry level", "associate"}},
			{"Senior", []string{"senior", "staff", "principal", "lead", "sr", "manager", "director"}},
			{"Mid level", []string{"mid level", "engineer ii", "designer ii"}},
		}
		for _, label := range labels {
			for _, term := range label.terms {
				if containsPhrase(job.Title, term) {
					job.Level = label.level
					break
				}
			}
			if job.Level != "" {
				break
			}
		}
	}
	if job.Skills == nil {
		job.Skills = []string{}
		for _, skill := range skills {
			if skill == "Go" {
				if strings.Contains(job.Description, "Go") || containsPhrase(job.Description, "golang") {
					job.Skills = append(job.Skills, skill)
				}
				continue
			}
			if containsPhrase(job.Title+" "+job.Description, skill) {
				job.Skills = append(job.Skills, skill)
			}
		}
	}
	if job.PostedAt.IsZero() {
		job.PostedAt = time.Now().UTC()
	}
	job.Ghost = time.Since(job.PostedAt) > 90*24*time.Hour
}

func Parse(f Filters) Filters {
	remainder := " " + strings.Join(Tokens(f.Query), " ") + " "
	aliases := []struct {
		tokens []string
		value  string
		target *string
	}{
		{[]string{"entry level", "fresher", "junior"}, "Entry level", &f.Level},
		{[]string{"internship", "intern"}, "Internship", &f.Level},
		{[]string{"senior"}, "Senior", &f.Level},
		{[]string{"mid level"}, "Mid level", &f.Level},
		{[]string{"remote"}, "Remote", &f.Mode},
		{[]string{"hybrid"}, "Hybrid", &f.Mode},
		{[]string{"onsite", "on site"}, "On-site", &f.Mode},
		{[]string{"bengaluru", "bangalore"}, "Bengaluru", &f.Location},
		{[]string{"hyderabad"}, "Hyderabad", &f.Location},
		{[]string{"mumbai"}, "Mumbai", &f.Location},
		{[]string{"pune"}, "Pune", &f.Location},
		{[]string{"delhi", "ncr"}, "NCR", &f.Location},
		{[]string{"chennai"}, "Chennai", &f.Location},
	}
	for _, alias := range aliases {
		for _, token := range alias.tokens {
			if strings.Contains(remainder, " "+token+" ") && (*alias.target == "" || strings.EqualFold(*alias.target, alias.value)) {
				*alias.target = alias.value
				remainder = strings.ReplaceAll(remainder, " "+token+" ", " ")
			}
		}
	}
	var query []string
	for _, word := range Tokens(remainder) {
		if !slices.Contains([]string{"in", "at", "jobs", "job", "roles", "role", "for", "india", "looking", "find", "me", "i", "want", "show"}, word) {
			query = append(query, word)
		}
	}
	f.Query = strings.Join(query, " ")
	return f
}

func (f Filters) Match(job Job, now time.Time) bool {
	if job.Closed || (f.Country != "" && !strings.EqualFold(f.Country, "Global") && !strings.EqualFold(f.Country, job.Country)) {
		return false
	}
	if f.Location != "" {
		matched := containsPhrase(job.Location, f.Location)
		switch strings.ToLower(f.Location) {
		case "bengaluru", "bangalore":
			matched = matched || containsPhrase(job.Location, "bangalore") || containsPhrase(job.Location, "bengaluru")
		case "ncr", "delhi":
			matched = matched || containsPhrase(job.Location, "delhi") || containsPhrase(job.Location, "noida") || containsPhrase(job.Location, "gurugram") || containsPhrase(job.Location, "gurgaon")
		}
		if !matched {
			return false
		}
	}
	if (f.Mode != "" && !strings.EqualFold(job.Mode, f.Mode)) ||
		(f.Level != "" && !strings.EqualFold(job.Level, f.Level)) ||
		(f.Type != "" && !strings.EqualFold(job.Type, f.Type)) ||
		(f.Fresh && now.Sub(job.PostedAt) > 7*24*time.Hour) {
		return false
	}
	haystack := job.Title + " " + job.Company + " " + job.Location + " " + job.Description + " " + strings.Join(job.Skills, " ")
	for _, word := range Tokens(f.Query) {
		if !containsPhrase(haystack, word) {
			return false
		}
	}
	return true
}

func Filter(jobs []Job, f Filters, now time.Time) []Job {
	result := make([]Job, 0)
	for _, job := range jobs {
		if f.Match(job, now) {
			job.Ghost = now.Sub(job.PostedAt) > 90*24*time.Hour
			result = append(result, job)
		}
	}
	slices.SortStableFunc(result, func(a, b Job) int {
		if f.Sort == "oldest" {
			return a.PostedAt.Compare(b.PostedAt)
		}
		if f.Sort == "title" {
			return strings.Compare(a.Title, b.Title)
		}
		return b.PostedAt.Compare(a.PostedAt)
	})
	return result
}

type Match struct {
	Score   int      `json:"score"`
	Matched []string `json:"matched"`
	Missing []string `json:"missing"`
	Total   int      `json:"total"`
}

func Score(text string, required []string) Match {
	result := Match{Matched: []string{}, Missing: []string{}, Total: len(required)}
	for _, skill := range required {
		if containsPhrase(text, skill) || (skill == "Go" && containsPhrase(text, "golang")) {
			result.Matched = append(result.Matched, skill)
		} else {
			result.Missing = append(result.Missing, skill)
		}
	}
	if result.Total > 0 {
		result.Score = (100*len(result.Matched) + result.Total/2) / result.Total
	}
	return result
}

func DemoJobs(now time.Time) []Job {
	fixtures := []struct {
		title, company, location, level, mode, provider, url, skills, description string
		hours                                                                     int
	}{
		{"Software Engineer, Backend", "Razorpay", "Bengaluru", "Entry level", "Hybrid", "Greenhouse", "https://razorpay.com/jobs/", "Go,PostgreSQL,Redis", "Build reliable payment services and improve backend performance. This sample role illustrates an entry-level backend opening.", 2},
		{"Frontend Engineer", "Postman", "Bengaluru", "Mid level", "Hybrid", "Greenhouse", "https://www.postman.com/company/careers/", "React,TypeScript,GraphQL", "Build accessible tools and interfaces for developers working with APIs.", 4},
		{"Product Designer", "CRED", "Bengaluru", "Mid level", "On-site", "Lever", "https://careers.cred.club/", "Figma,Design systems,Prototyping", "Design clear, accessible experiences for financial products.", 5},
		{"Senior Data Engineer", "PhonePe", "Pune", "Senior", "Hybrid", "Greenhouse", "https://www.phonepe.com/careers/", "Python,Spark,SQL", "Build dependable data pipelines and make product datasets easier to use.", 6},
		{"Platform Engineer", "BrowserStack", "Remote, India", "Mid level", "Remote", "Lever", "https://www.browserstack.com/careers", "Kubernetes,Terraform,Go", "Improve cloud infrastructure, deployment tooling and operational reliability.", 9},
		{"Backend Engineering Intern", "Juspay", "Bengaluru", "Internship", "On-site", "Greenhouse", "https://juspay.io/careers", "Java,SQL,Redis", "Help develop and test backend APIs alongside an engineering mentor.", 18},
		{"Machine Learning Engineer", "Observe.AI", "Hyderabad", "Mid level", "Hybrid", "Lever", "https://www.observe.ai/careers", "Python,Pandas,Docker", "Turn experiments into production workflows with reproducible model evaluation.", 24},
		{"Cloud Security Engineer", "Chargebee", "Chennai", "Senior", "Hybrid", "Greenhouse", "https://www.chargebee.com/careers/", "AWS,Terraform,Python", "Improve cloud configuration and make security controls easier to operate.", 30},
		{"Full Stack Engineer", "Hasura", "Remote, India", "Mid level", "Remote", "Greenhouse", "https://hasura.io/careers", "Go,React,GraphQL", "Create developer-facing web tools and services for data APIs.", 50},
		{"Developer Advocate", "Supabase", "Remote, Worldwide", "Mid level", "Remote", "Lever", "https://supabase.com/careers", "PostgreSQL,TypeScript,SQL", "Create technical examples and resources for developers building with Postgres.", 72},
		{"Senior Site Reliability Engineer", "Grafana Labs", "Remote, Europe", "Senior", "Remote", "Greenhouse", "https://grafana.com/about/careers/", "Go,Kubernetes,Linux", "Improve availability and incident response for observability services.", 90},
		{"Data Analyst", "Freshworks", "Chennai", "Entry level", "Hybrid", "SmartRecruiters", "https://www.freshworks.com/company/careers/", "SQL,dbt,Python", "Help teams understand product usage with well-defined metrics.", 93 * 24},
	}
	jobs := make([]Job, 0, len(fixtures))
	for _, row := range fixtures {
		kind := "Full-time"
		if row.level == "Internship" {
			kind = "Internship"
		}
		job := Job{ID: fmt.Sprintf("demo-%s-%s", Slug(row.company), Slug(row.title)), Title: row.title, Company: row.company, Location: row.location, Mode: row.mode, Level: row.level, Type: kind, Skills: strings.Split(row.skills, ","), Description: row.description, URL: row.url, Provider: row.provider, PostedAt: now.Add(-time.Duration(row.hours) * time.Hour), Demo: true}
		Normalize(&job)
		jobs = append(jobs, job)
	}
	return jobs
}
