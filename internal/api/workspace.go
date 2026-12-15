package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/mail"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/store"
)

type application struct {
	JobID    string      `json:"jobId"`
	Stage    string      `json:"stage"`
	Note     string      `json:"note"`
	Updated  int64       `json:"updated"`
	Reminder int64       `json:"reminder"`
	Job      catalog.Job `json:"job"`
}

var stages = map[string]bool{"saved": true, "applied": true, "interview": true, "offer": true, "closed": true}

func (s server) applications(c *fiber.Ctx) error {
	rows, err := s.db.QueryContext(c.UserContext(), `SELECT j.id,j.source,j.board,j.title,j.company,j.city,j.country,j.mode,j.level,j.description,
 j.skills,j.url,j.posted,j.active,j.demo,j.relists,a.stage,a.note,a.updated,a.reminder FROM applications a JOIN jobs j ON j.id=a.job_id
 WHERE a.user_id=$1 ORDER BY a.updated DESC, j.id`, uid(c))
	if err != nil {
		return internal(c, err)
	}
	defer rows.Close()
	items := []application{}
	for rows.Next() {
		var item application
		job, err := catalog.Scan(rows, &item.Stage, &item.Note, &item.Updated, &item.Reminder)
		if err != nil {
			return internal(c, err)
		}
		item.JobID, item.Job = job.ID, job
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return internal(c, err)
	}
	return result(c, items)
}

func (s server) putApplication(c *fiber.Ctx) error {
	var input application
	if err := body(c, &input); err != nil || !stages[input.Stage] || len(input.Note) > 4000 || input.Reminder < 0 {
		return fail(c, 400, "Enter a valid stage, note and reminder")
	}
	input.JobID = c.Params("id")
	job, err := catalog.Get(c.UserContext(), s.db, input.JobID)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(c, 404, "Job not found")
	}
	if err != nil {
		return internal(c, err)
	}
	input.Job, input.Updated = job, store.Now()
	_, err = s.db.ExecContext(c.UserContext(), `INSERT INTO applications(user_id,job_id,stage,note,updated,reminder) VALUES($1,$2,$3,$4,$5,$6)
 ON CONFLICT(user_id,job_id) DO UPDATE SET stage=excluded.stage,note=excluded.note,updated=excluded.updated,reminder=excluded.reminder`,
		uid(c), input.JobID, input.Stage, input.Note, input.Updated, input.Reminder)
	if err != nil {
		return internal(c, err)
	}
	return result(c, input)
}
func (s server) deleteApplication(c *fiber.Ctx) error {
	if _, err := s.db.ExecContext(c.UserContext(), "DELETE FROM applications WHERE user_id=$1 AND job_id=$2", uid(c), c.Params("id")); err != nil {
		return internal(c, err)
	}
	return c.SendStatus(204)
}

type savedSearch struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Filters catalog.Filters `json:"filters"`
	Channel string          `json:"channel"`
	Target  string          `json:"target"`
}

func (s server) searches(c *fiber.Ctx) error {
	rows, err := s.db.QueryContext(c.UserContext(), "SELECT id,name,filters,channel,target FROM searches WHERE user_id=$1 ORDER BY created DESC, id", uid(c))
	if err != nil {
		return internal(c, err)
	}
	defer rows.Close()
	items := []savedSearch{}
	for rows.Next() {
		var item savedSearch
		var filters string
		if err := rows.Scan(&item.ID, &item.Name, &filters, &item.Channel, &item.Target); err != nil {
			return internal(c, err)
		}
		if err := json.Unmarshal([]byte(filters), &item.Filters); err != nil {
			return internal(c, err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return internal(c, err)
	}
	return result(c, items)
}

var telegramID = regexp.MustCompile(`^[0-9]{1,20}$`)

func (s server) createSearch(c *fiber.Ctx) error {
	var input savedSearch
	if err := body(c, &input); err != nil {
		return fail(c, 400, "Invalid saved search")
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 100 || len(input.Filters.Query) > 250 {
		return fail(c, 400, "Enter a search name up to 100 characters")
	}
	switch input.Channel {
	case "", "none":
		input.Channel, input.Target = "none", ""
	case "email":
		address, err := mail.ParseAddress(input.Target)
		if err != nil || address.Address != c.Locals("email") {
			return fail(c, 400, "Alerts can only be sent to your account address")
		}
		input.Target = address.Address
	case "telegram":
		if !telegramID.MatchString(input.Target) {
			return fail(c, 400, "Enter your numeric Telegram chat ID")
		}
	default:
		return fail(c, 400, "Unknown alert channel")
	}
	filters, err := json.Marshal(input.Filters)
	if err != nil {
		return internal(c, err)
	}
	if len(filters) > 1600 {
		return fail(c, 400, "Search filters are too long")
	}
	input.ID = store.ID()
	_, err = s.db.ExecContext(c.UserContext(), "INSERT INTO searches(id,user_id,name,filters,channel,target,created) VALUES($1,$2,$3,$4,$5,$6,$7)", input.ID, uid(c), input.Name, string(filters), input.Channel, input.Target, store.Now())
	if err != nil {
		return internal(c, err)
	}
	return result(c, input)
}
func (s server) deleteSearch(c *fiber.Ctx) error {
	if _, err := s.db.ExecContext(c.UserContext(), "DELETE FROM searches WHERE user_id=$1 AND id=$2", uid(c), c.Params("id")); err != nil {
		return internal(c, err)
	}
	return c.SendStatus(204)
}

type profile struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	Headline   string `json:"headline"`
	Skills     string `json:"skills"`
	Experience string `json:"experience"`
	Education  string `json:"education"`
}

func (s server) profile(c *fiber.Ctx) (profile, error) {
	var p profile
	var data string
	err := s.db.QueryRowContext(c.UserContext(), "SELECT body FROM profiles WHERE user_id=$1", uid(c)).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		p.Email = c.Locals("email").(string)
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal([]byte(data), &p)
	return p, err
}
func (s server) getProfile(c *fiber.Ctx) error {
	p, err := s.profile(c)
	if err != nil {
		return internal(c, err)
	}
	return result(c, p)
}
func (s server) putProfile(c *fiber.Ctx) error {
	var p profile
	if err := body(c, &p); err != nil || len(p.Name) > 160 || len(p.Email) > 254 || len(p.Headline) > 240 || len(p.Skills) > 2000 || len(p.Experience) > 12000 || len(p.Education) > 4000 {
		return fail(c, 400, "Profile exceeds the allowed length")
	}
	data, err := json.Marshal(p)
	if err != nil {
		return internal(c, err)
	}
	_, err = s.db.ExecContext(c.UserContext(), "INSERT INTO profiles(user_id,body) VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET body=excluded.body", uid(c), string(data))
	if err != nil {
		return internal(c, err)
	}
	return result(c, p)
}
func (s server) fit(c *fiber.Ctx) error {
	var input struct {
		JobID string `json:"jobId"`
	}
	if err := body(c, &input); err != nil {
		return fail(c, 400, "Invalid fit request")
	}
	j, err := catalog.Get(c.UserContext(), s.db, input.JobID)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(c, 404, "Job not found")
	}
	if err != nil {
		return internal(c, err)
	}
	p, err := s.profile(c)
	if err != nil {
		return internal(c, err)
	}
	skills := map[string]bool{}
	for _, skill := range strings.FieldsFunc(p.Skills, func(r rune) bool { return r == ',' || r == '\n' }) {
		skills[strings.ToLower(strings.TrimSpace(skill))] = true
	}
	matched, missing := []string{}, []string{}
	for _, required := range j.Skills {
		if skills[strings.ToLower(required)] {
			matched = append(matched, required)
		} else {
			missing = append(missing, required)
		}
	}
	var score any
	if len(j.Skills) > 0 {
		score = (100*len(matched) + len(j.Skills)/2) / len(j.Skills)
	}
	return result(c, fiber.Map{"score": score, "matched": matched, "missing": missing})
}

type message struct {
	ID       string `json:"id"`
	JobID    string `json:"jobId"`
	Sender   string `json:"sender"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	Received int64  `json:"received"`
}

func (s server) messages(c *fiber.Ctx) error {
	rows, err := s.db.QueryContext(c.UserContext(), "SELECT id,job_id,sender,subject,body,received FROM messages WHERE user_id=$1 ORDER BY received DESC,id", uid(c))
	if err != nil {
		return internal(c, err)
	}
	defer rows.Close()
	items := []message{}
	for rows.Next() {
		var m message
		if err := rows.Scan(&m.ID, &m.JobID, &m.Sender, &m.Subject, &m.Body, &m.Received); err != nil {
			return internal(c, err)
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		return internal(c, err)
	}
	return result(c, items)
}
func (s server) createMessage(c *fiber.Ctx) error {
	var m message
	if err := body(c, &m); err != nil || len(m.Sender) > 254 || len(m.Subject) > 300 || len(m.Body) > 16000 ||
		strings.TrimSpace(m.Subject) == "" || strings.TrimSpace(m.Body) == "" {
		return fail(c, 400, "Enter a subject and message within the allowed lengths")
	}
	m.ID, m.Received = store.ID(), store.Now()
	row, err := s.db.ExecContext(c.UserContext(), `INSERT INTO messages(id,user_id,job_id,sender,subject,body,received)
 SELECT $1,user_id,job_id,$4,$5,$6,$7 FROM applications WHERE user_id=$2 AND job_id=$3`, m.ID, uid(c), m.JobID, m.Sender, m.Subject, m.Body, m.Received)
	if err != nil {
		return internal(c, err)
	}
	count, err := row.RowsAffected()
	if err != nil {
		return internal(c, err)
	}
	if count == 0 {
		return fail(c, 404, "Select an application on your board")
	}
	return result(c, m)
}
