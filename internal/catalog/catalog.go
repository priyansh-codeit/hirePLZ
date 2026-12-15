package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Job struct {
	ID          string   `json:"id"`
	Source      string   `json:"source"`
	Board       string   `json:"board"`
	Title       string   `json:"title"`
	Company     string   `json:"company"`
	City        string   `json:"city"`
	Country     string   `json:"country"`
	Mode        string   `json:"mode"`
	Level       string   `json:"level"`
	Description string   `json:"description"`
	Skills      []string `json:"skills"`
	URL         string   `json:"url"`
	Posted      int64    `json:"posted"`
	Active      int      `json:"active"`
	Demo        int      `json:"demo"`
	Relists     int      `json:"relists"`
	Signal      string   `json:"signal,omitempty"`
}

type Filters struct {
	Query   string `json:"q"`
	Country string `json:"country"`
	City    string `json:"city"`
	Mode    string `json:"mode"`
	Level   string `json:"level"`
	Posted  string `json:"posted"`
	Sort    string `json:"sort"`
	Signal  string `json:"signal"`
}

const columns = "id,source,board,title,company,city,country,mode,level,description,skills,url,posted,active,demo,relists"

func Scan(s interface{ Scan(...any) error }, additional ...any) (Job, error) {
	var job Job
	var skills string
	fields := []any{&job.ID, &job.Source, &job.Board, &job.Title, &job.Company, &job.City, &job.Country, &job.Mode, &job.Level, &job.Description, &skills, &job.URL, &job.Posted, &job.Active, &job.Demo, &job.Relists}
	err := s.Scan(append(fields, additional...)...)
	if err != nil {
		return job, err
	}
	job.Skills = []string{}
	if err := json.Unmarshal([]byte(skills), &job.Skills); err != nil {
		return job, err
	}
	if job.Demo == 0 && job.Active == 1 {
		switch {
		case job.Relists >= 2:
			job.Signal = "relisted"
		case job.Posted < time.Now().AddDate(0, 0, -60).Unix():
			job.Signal = "long-running"
		}
	}
	return job, nil
}

func Get(ctx context.Context, db *sql.DB, id string) (Job, error) {
	return Scan(db.QueryRowContext(ctx, "SELECT "+columns+" FROM jobs WHERE id=$1", id))
}

func (f Filters) where() (string, []any) {
	conditions := []string{"active=1"}
	args := []any{}
	add := func(expression string, value any) {
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf(expression, len(args)))
	}
	fields := []struct{ name, value string }{{"country", f.Country}, {"city", f.City}, {"mode", f.Mode}, {"level", f.Level}}
	remaining := " " + strings.ToLower(f.Query) + " "
	for _, phrase := range []struct{ text, window string }{
		{"posted today", "24h"}, {"posted this week", "7d"}, {"past week", "7d"}, {"this month", "30d"},
	} {
		if strings.Contains(remaining, phrase.text) {
			if f.Posted == "" {
				f.Posted = phrase.window
			}
			remaining = strings.ReplaceAll(remaining, phrase.text, " ")
		}
	}
	for _, phrase := range []struct{ from, to string }{{"new grad", "junior"}, {"entry level", "junior"}, {"fresher", "junior"}, {"bangalore", "bengaluru"}, {"gurgaon", "gurugram"}, {"work from home", "remote"}, {" ml ", " machine learning "}} {
		remaining = strings.ReplaceAll(remaining, phrase.from, phrase.to)
	}
	for _, token := range strings.FieldsFunc(remaining, func(r rune) bool { return strings.ContainsRune(" ,;?!\t\n", r) }) {
		if len(args) >= 18 {
			break
		}
		switch token {
		case "in", "at", "for", "and", "job", "jobs", "roles", "role", "the", "find", "show", "me", "looking", "please":
			continue
		}
		add("LOWER(title || ' ' || company || ' ' || city || ' ' || country || ' ' || mode || ' ' || level || ' ' || skills || ' ' || description) LIKE $%d ESCAPE '!'", wildcard(token))
	}
	for _, field := range fields {
		if v := strings.TrimSpace(field.value); v != "" {
			add("LOWER("+field.name+") LIKE $%d ESCAPE '!'", wildcard(v))
		}
	}
	if hours := map[string]int{"24h": 24, "7d": 168, "30d": 720}[f.Posted]; hours > 0 {
		add("posted >= $%d", time.Now().Add(-time.Duration(hours)*time.Hour).Unix())
	}
	if f.Signal == "hide" {
		add("(demo=1 OR (relists<2 AND posted >= $%d))", time.Now().AddDate(0, 0, -60).Unix())
	}
	return strings.Join(conditions, " AND "), args
}

func wildcard(value string) string {
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(value)) + "%"
}

func Search(ctx context.Context, db *sql.DB, f Filters, page, limit int) ([]Job, int, error) {
	where, args := f.where()
	// Fold listings with the same company, title, and location while keeping country and work mode distinct.
	ranked := "SELECT " + columns + ", ROW_NUMBER() OVER (PARTITION BY LOWER(company),LOWER(title),LOWER(city),LOWER(country),LOWER(mode) ORDER BY demo,posted DESC,id) AS duplicate FROM jobs WHERE " + where
	from := " FROM (" + ranked + ") AS ranked WHERE duplicate=1"
	var total int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*)"+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := "posted DESC, id"
	if f.Sort == "oldest" {
		order = "posted ASC, id"
	}
	if f.Sort == "title" {
		order = "LOWER(title) ASC, id"
	}
	query := fmt.Sprintf("SELECT %s%s ORDER BY %s LIMIT $%d OFFSET $%d", columns, from, order, len(args)+1, len(args)+2)
	rows, err := db.QueryContext(ctx, query, append(args, limit, (page-1)*limit)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	results := []Job{}
	for rows.Next() {
		job, err := Scan(rows)
		if err != nil {
			return nil, 0, err
		}
		results = append(results, job)
	}
	return results, total, rows.Err()
}

func ReplaceBoard(ctx context.Context, db *sql.DB, source, board string, jobs []Job) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE jobs SET active=2 WHERE source=$1 AND board=$2 AND active=1", source, board); err != nil {
		return err
	}
	for _, j := range jobs {
		skills, err := json.Marshal(j.Skills)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO jobs (`+columns+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,1,$14,0)
    ON CONFLICT(id) DO UPDATE SET title=excluded.title,company=excluded.company,city=excluded.city,country=excluded.country,
    mode=excluded.mode,level=excluded.level,description=excluded.description,skills=excluded.skills,url=excluded.url,relists=jobs.relists + CASE WHEN jobs.active=0 THEN 1 ELSE 0 END,active=1`,
			j.ID, source, board, j.Title, j.Company, j.City, j.Country, j.Mode, j.Level, j.Description, string(skills), j.URL, j.Posted, j.Demo)
		if err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE jobs SET active=0 WHERE source=$1 AND board=$2 AND active=2", source, board); err != nil {
		return err
	}
	return tx.Commit()
}

func Seed(ctx context.Context, db *sql.DB) error {
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM jobs WHERE demo=1").Scan(&count); err != nil || count > 0 {
		return err
	}
	samples := []struct{ id, title, company, city, country, mode, level, skills, description string }{
		{"orbit-backend", "Backend Engineer", "Orbit Labs", "Bengaluru", "India", "Hybrid", "Junior", "Go,PostgreSQL,Redis", "Build the APIs behind a payment platform and learn to operate distributed services with a small engineering team."},
		{"fieldnotes-product", "Product Designer", "Fieldnotes", "Mumbai", "India", "On-site", "Mid-level", "Figma,Research,Prototyping", "Own the design of tools that help independent teams plan research, share insights, and act on customer feedback."},
		{"paperplane-frontend", "Frontend Engineer", "Paperplane", "Pune", "India", "Remote", "Mid-level", "React,TypeScript,CSS", "Build accessible collaboration tools for distributed teams. Work with design to shape a new component system."},
		{"tessera-data", "Data Analyst", "Tessera", "Hyderabad", "India", "Hybrid", "Junior", "SQL,Python,Tableau", "Turn messy operational data into clear reporting for product and customer success teams."},
		{"northstar-intern", "Machine Learning Intern", "Northstar AI", "Bengaluru", "India", "On-site", "Intern", "Python,PyTorch,Pandas", "Help design evaluation datasets and run experiments for models used by a document-processing product."},
		{"linework-platform", "Senior Platform Engineer", "Linework", "Gurugram", "India", "Hybrid", "Senior", "Kubernetes,Terraform,Go", "Build deployment infrastructure with a focus on observability, incident response, and developer experience."},
		{"canopy-ux", "UX Researcher", "Canopy Systems", "Delhi", "India", "Remote", "Mid-level", "Research,Interviews,Accessibility", "Lead customer interviews and usability studies for a product used by community organisations."},
		{"tide-fullstack", "Full-stack Engineer", "Tide Foundry", "Chennai", "India", "Hybrid", "Senior", "Svelte,TypeScript,PostgreSQL", "Build customer-facing features from database migrations through to thoughtful, accessible interfaces."},
		{"glen-security", "Security Engineer", "Glen Technologies", "London", "United Kingdom", "Hybrid", "Mid-level", "AWS,Python,Networking", "Help the infrastructure team strengthen identity controls, monitoring, and incident response."},
		{"spruce-backend", "Backend Engineer", "Spruce Works", "Toronto", "Canada", "Remote", "Mid-level", "Go,SQL,Docker", "Maintain services and improve data reliability for a small product engineering team."},
		{"parcel-product", "Product Analyst", "Parcel Studio", "Bengaluru", "India", "Hybrid", "Junior", "SQL,Analytics,Experimentation", "Analyse feature adoption, design product experiments, and communicate results to engineering and design."},
		{"kinetic-react", "React Developer", "Kinetic Tools", "Hyderabad", "India", "Remote", "Junior", "React,JavaScript,Testing", "Improve the editor experience and maintain reusable components across the application."},
	}
	jobs := make([]Job, 0, len(samples))
	for i, s := range samples {
		jobs = append(jobs, Job{ID: s.id, Title: s.title, Company: s.company, City: s.city, Country: s.country, Mode: s.mode, Level: s.level, Skills: strings.Split(s.skills, ","), Description: s.description, Posted: time.Now().Add(-time.Duration(1+i*i) * time.Hour).Unix(), Demo: 1})
	}
	return ReplaceBoard(ctx, db, "Demo", "starter", jobs)
}
