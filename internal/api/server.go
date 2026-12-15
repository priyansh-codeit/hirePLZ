package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"golang.org/x/crypto/bcrypt"

	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/embedding"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

type Config struct {
	RateStore             fiber.Storage
	TrustProxy            bool
	EmbeddingModel        string
	EmailNotifications    bool
	TelegramNotifications bool
	Secret                string
	SecureCookies         bool
	Demo                  bool
	Origin                string
	LLMURL                string
	LLMKey                string
	LLMModel              string
	MeiliURL              string
	MeiliKey              string
}

type server struct {
	store  *storage.Store
	config Config
	index  *catalog.Index
}

func New(store *storage.Store, config Config) *fiber.App {
	s := &server{store: store, config: config, index: catalog.NewIndex(config.MeiliURL, config.MeiliKey)}
	app := fiber.New(fiber.Config{BodyLimit: 256 * 1024, DisableStartupMessage: true, Immutable: true,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			var expected *fiber.Error
			if errors.As(err, &expected) {
				return fail(c, expected.Code, expected.Message)
			}
			log.Printf("%s %s: %v", c.Method(), c.Path(), err)
			return fail(c, 500, "Something went wrong. Try again.")
		}})
	app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Cache-Control", "no-store")
		origin := c.Get("Origin")
		unsafe := c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead && c.Method() != fiber.MethodOptions
		if unsafe {
			if c.Get("Sec-Fetch-Site") == "cross-site" || (origin != "" && !s.originAllowed(c, origin)) {
				return fail(c, 403, "Cross-origin request refused.")
			}
		}
		ctx, cancel := context.WithTimeout(c.UserContext(), 45*time.Second)
		defer cancel()
		c.SetUserContext(ctx)
		return c.Next()
	})
	app.Get("/health", func(c *fiber.Ctx) error { return data(c, fiber.Map{"status": "ok", "demo": config.Demo}) })
	v1 := app.Group("/api/v1")
	semanticLimit := s.limit("semantic", 10, time.Minute)
	v1.Get("/jobs", func(c *fiber.Ctx) error {
		if c.Query("sort") == "semantic" && s.config.EmbeddingModel != "" {
			person, ok := s.person(c)
			if !ok || person.Email == "" {
				return fail(c, 401, "Sign in with an account to use semantic search.")
			}
			return semanticLimit(c)
		}
		return c.Next()
	}, s.jobs)
	v1.Get("/jobs/:id", s.job)
	v1.Get("/companies", s.companies)
	v1.Get("/analytics", s.analytics)
	v1.Get("/session", s.session)
	v1.Post("/session/demo", s.demoSession)
	authLimit := s.limit("auth", 12, time.Minute)
	v1.Post("/auth/register", authLimit, s.auth(true))
	v1.Post("/auth/login", authLimit, s.auth(false))
	v1.Post("/auth/logout", s.logout)
	v1.Get("/workspace", s.private(s.workspace))
	v1.Put("/workspace/:kind/:id", s.private(s.putRecord))
	v1.Delete("/workspace/:kind/:id", s.private(s.deleteRecord))
	v1.Post("/inbox/import", s.private(s.importReply))
	v1.Post("/match", s.match)
	v1.Post("/assistant", s.limit("assistant", 20, time.Minute), s.private(s.assistant))
	app.Post("/mcp", s.mcp)
	return app
}

func (s *server) limit(scope string, maxRequests int, period time.Duration) fiber.Handler {
	return limiter.New(limiter.Config{Max: maxRequests, Expiration: period, Storage: s.config.RateStore,
		KeyGenerator: func(c *fiber.Ctx) string {
			ip := c.IP()
			if s.config.TrustProxy {
				if forwarded := c.Get("X-Hireplz-Client"); net.ParseIP(forwarded) != nil {
					ip = forwarded
				}
			}
			return "hireplz:" + scope + ":" + ip
		},
		LimitReached: func(c *fiber.Ctx) error { return fail(c, 429, "Too many requests. Try again in a minute.") },
	})
}

func (s *server) originAllowed(c *fiber.Ctx, origin string) bool {
	if s.config.Origin != "" {
		return origin == s.config.Origin
	}
	parsed, err := url.Parse(origin)
	return err == nil && parsed.Host != "" && parsed.Host == c.Get("Host") && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func data(c *fiber.Ctx, value any) error { return c.JSON(fiber.Map{"data": value}) }
func fail(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": message})
}
func compact(value string, max int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > max {
		return string(runes[:max])
	}
	return value
}

func filters(c *fiber.Ctx) catalog.Filters {
	return catalog.Parse(catalog.Filters{
		Query: compact(c.Query("q"), 300), Country: c.Query("country", "India"), Location: c.Query("location"),
		Mode: c.Query("mode"), Level: c.Query("level"), Type: c.Query("type"), Fresh: c.Query("fresh") == "true", Sort: c.Query("sort"),
	})
}

func (s *server) jobs(c *fiber.Ctx) error {
	jobs, err := s.store.Jobs(c.UserContext())
	if err != nil {
		return err
	}
	f := filters(c)
	result := catalog.Filter(jobs, f, time.Now())
	if f.Sort == "semantic" && f.Query != "" {
		client := embedding.Client{Base: s.config.LLMURL, Key: s.config.LLMKey, Model: s.config.EmbeddingModel}
		if client.Enabled() {
			ctx, cancel := context.WithTimeout(c.UserContext(), 8*time.Second)
			defer cancel()
			if vector, dimensions, err := client.Vector(ctx, f.Query); err == nil {
				facets := f
				facets.Query = ""
				eligible := catalog.Filter(jobs, facets, time.Now())
				ids := make([]string, 0, len(eligible))
				for _, job := range eligible {
					ids = append(ids, job.ID)
				}
				if ranks, err := s.store.SemanticRank(ctx, client.Model, vector, dimensions, ids); err == nil && len(ranks) > 0 {
					result = slices.DeleteFunc(eligible, func(job catalog.Job) bool { _, ok := ranks[job.ID]; return !ok })
					slices.SortFunc(result, func(a, b catalog.Job) int { return ranks[a.ID] - ranks[b.ID] })
				}
			}
		}
	}
	if f.Query != "" && f.Sort == "relevance" && s.index != nil {
		order, err := s.index.Rank(c.UserContext(), f.Query)
		if err == nil {
			slices.SortStableFunc(result, func(a, b catalog.Job) int {
				aRank, aFound := order[a.ID]
				bRank, bFound := order[b.ID]
				if !aFound {
					aRank = len(order)
				}
				if !bFound {
					bRank = len(order)
				}
				return aRank - bRank
			})
		}
	}
	page := max(1, min(c.QueryInt("page", 1), 100000))
	limit := max(1, min(c.QueryInt("limit", 20), 100))
	start := min(len(result), (page-1)*limit)
	end := min(len(result), start+limit)
	return c.JSON(fiber.Map{"data": result[start:end], "meta": fiber.Map{"total": len(result), "page": page, "limit": limit, "filters": f, "demo": s.config.Demo}})
}

func (s *server) job(c *fiber.Ctx) error {
	job, err := s.store.Job(c.UserContext(), c.Params("id"))
	if errors.Is(err, storage.ErrMissing) {
		return fail(c, 404, "This posting is unavailable.")
	}
	if err != nil {
		return err
	}
	return data(c, job)
}

func (s *server) companies(c *fiber.Ctx) error {
	jobs, err := s.store.Jobs(c.UserContext())
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for _, job := range catalog.Filter(jobs, filters(c), time.Now()) {
		counts[job.Company]++
	}
	type company struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
		Jobs int    `json:"jobs"`
	}
	out := []company{}
	for name, count := range counts {
		out = append(out, company{name, catalog.Slug(name), count})
	}
	slices.SortFunc(out, func(a, b company) int { return strings.Compare(a.Name, b.Name) })
	return data(c, out)
}

func (s *server) analytics(c *fiber.Ctx) error {
	jobs, err := s.store.Jobs(c.UserContext())
	if err != nil {
		return err
	}
	jobs = catalog.Filter(jobs, filters(c), time.Now())
	skills, modes, locations := map[string]int{}, map[string]int{}, map[string]int{}
	for _, job := range jobs {
		for _, skill := range job.Skills {
			skills[skill]++
		}
		if job.Mode != "" {
			modes[job.Mode]++
		}
		if job.Location != "" {
			locations[job.Location]++
		}
	}
	return data(c, fiber.Map{"total": len(jobs), "skills": skills, "modes": modes, "locations": locations})
}

type identity struct {
	ID      string `json:"id"`
	Email   string `json:"email,omitempty"`
	Expires int64  `json:"exp"`
}

const cookieName = "hireplz_session"

func identifier() string {
	var bytes [16]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}

func (s *server) signature(value string) []byte {
	mac := hmac.New(sha256.New, []byte(s.config.Secret))
	mac.Write([]byte(value))
	return mac.Sum(nil)
}

func (s *server) issue(c *fiber.Ctx, person identity) error {
	expires := time.Now().Add(7 * 24 * time.Hour)
	person.Expires = expires.Unix()
	raw, err := json.Marshal(person)
	if err != nil {
		return err
	}
	header := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9"
	unsigned := header + "." + base64.RawURLEncoding.EncodeToString(raw)
	c.Cookie(&fiber.Cookie{Name: cookieName, Value: unsigned + "." + base64.RawURLEncoding.EncodeToString(s.signature(unsigned)),
		Expires: expires, Path: "/", HTTPOnly: true, Secure: s.config.SecureCookies, SameSite: "Lax"})
	return data(c, fiber.Map{"user": person, "demo": s.config.Demo, "ai": s.config.LLMURL != "" && s.config.LLMModel != "", "semantic": s.config.LLMURL != "" && s.config.EmbeddingModel != "", "emailNotifications": s.config.EmailNotifications, "telegramNotifications": s.config.TelegramNotifications})
}

func (s *server) person(c *fiber.Ctx) (identity, bool) {
	parts := strings.Split(c.Cookies(cookieName), ".")
	if len(parts) != 3 || parts[0] != "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9" {
		return identity{}, false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, s.signature(parts[0]+"."+parts[1])) {
		return identity{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	var person identity
	if err != nil || json.Unmarshal(raw, &person) != nil || person.ID == "" || person.Expires <= time.Now().Unix() {
		return identity{}, false
	}
	return person, true
}

func (s *server) session(c *fiber.Ctx) error {
	person, ok := s.person(c)
	var user any
	if ok {
		user = person
	}
	return data(c, fiber.Map{"user": user, "demo": s.config.Demo, "ai": s.config.LLMURL != "" && s.config.LLMModel != "", "semantic": s.config.LLMURL != "" && s.config.EmbeddingModel != "", "emailNotifications": s.config.EmailNotifications, "telegramNotifications": s.config.TelegramNotifications})
}

func (s *server) demoSession(c *fiber.Ctx) error {
	if !s.config.Demo {
		return fail(c, 404, "Guest workspace is unavailable.")
	}
	if person, ok := s.person(c); ok {
		return s.issue(c, person)
	}
	return s.issue(c, identity{ID: "guest:" + identifier()})
}

func (s *server) auth(register bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var input struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.Unmarshal(c.Body(), &input); err != nil {
			return fail(c, 400, "Enter an email address and password.")
		}
		email := strings.ToLower(strings.TrimSpace(input.Email))
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email || len(email) > 254 || len(input.Password) < 8 || len(input.Password) > 72 {
			return fail(c, 400, "Use a valid email and a password between 8 and 72 bytes.")
		}
		if register {
			hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			if err = s.store.Register(c.UserContext(), email, hash); errors.Is(err, storage.ErrExists) {
				return fail(c, 409, "An account with that email already exists.")
			} else if err != nil {
				return err
			}
		} else {
			hash, err := s.store.Password(c.UserContext(), email)
			if err != nil && !errors.Is(err, storage.ErrMissing) {
				return err
			}
			if errors.Is(err, storage.ErrMissing) {
				hash = []byte("$2a$10$Dk/H/uKWjUUVUwGpNreUoe78gpmYSIRYBn7EkR9p8IgnHw/HQibvK")
			}
			if bcrypt.CompareHashAndPassword(hash, []byte(input.Password)) != nil || err != nil {
				return fail(c, 401, "Email or password is incorrect.")
			}
		}
		return s.issue(c, identity{ID: "email:" + email, Email: email})
	}
}

func (s *server) logout(c *fiber.Ctx) error {
	c.Cookie(&fiber.Cookie{Name: cookieName, Value: "", Expires: time.Unix(1, 0), MaxAge: -1, Path: "/", HTTPOnly: true, Secure: s.config.SecureCookies, SameSite: "Lax"})
	return data(c, fiber.Map{"user": nil})
}

type privateHandler func(*fiber.Ctx, identity) error

func (s *server) private(handler privateHandler) fiber.Handler {
	return func(c *fiber.Ctx) error {
		person, ok := s.person(c)
		if !ok {
			return fail(c, 401, "Sign in to use your workspace.")
		}
		return handler(c, person)
	}
}

func (s *server) workspace(c *fiber.Ctx, user identity) error {
	records, err := s.store.Records(c.UserContext(), user.ID, "")
	if err != nil {
		return err
	}
	slices.SortFunc(records, func(a, b storage.Record) int { return b.Updated.Compare(a.Updated) })
	return data(c, records)
}

var kinds = []string{"bookmark", "application", "search", "cv", "inbox"}
var stages = []string{"Saved", "Applied", "Interview", "Offer", "Closed"}

type Application struct {
	JobID    string `json:"jobId"`
	Title    string `json:"title"`
	Company  string `json:"company"`
	Stage    string `json:"stage"`
	Reminder string `json:"reminder"`
	Notes    string `json:"notes"`
}

type SavedSearch struct {
	Name    string          `json:"name"`
	Filters catalog.Filters `json:"filters"`
	Channel string          `json:"channel"`
	Email   string          `json:"email,omitempty"`
	ChatID  string          `json:"chatId,omitempty"`
	Since   time.Time       `json:"since"`
}

type CV struct {
	Name       string `json:"name"`
	Contact    string `json:"contact"`
	Headline   string `json:"headline"`
	Summary    string `json:"summary"`
	Skills     string `json:"skills"`
	Experience string `json:"experience"`
	Education  string `json:"education"`
}

func (s *server) putRecord(c *fiber.Ctx, user identity) error {
	kind, id := c.Params("kind"), c.Params("id")
	if !slices.Contains(kinds, kind) || id == "" || len(id) > 200 || catalog.Slug(id) != id {
		return fail(c, 400, "Invalid record type or identifier.")
	}
	body := c.Body()
	var record any
	switch kind {
	case "bookmark":
		job, err := s.store.Job(c.UserContext(), id)
		if errors.Is(err, storage.ErrMissing) {
			return fail(c, 404, "This posting is unavailable.")
		}
		if err != nil {
			return err
		}
		record = job
	case "application":
		var app Application
		if json.Unmarshal(body, &app) != nil || !slices.Contains(stages, app.Stage) || strings.TrimSpace(app.Title) == "" || strings.TrimSpace(app.Company) == "" {
			return fail(c, 400, "Enter the job title, company and a valid application stage.")
		}
		if app.Reminder != "" {
			if _, err := time.Parse("2006-01-02", app.Reminder); err != nil {
				return fail(c, 400, "Enter a valid reminder date.")
			}
		}
		app.Title = compact(app.Title, 160)
		app.Company = compact(app.Company, 120)
		app.Notes = compact(app.Notes, 4000)
		record = app
	case "search":
		var search SavedSearch
		if json.Unmarshal(body, &search) != nil || strings.TrimSpace(search.Name) == "" || !slices.Contains([]string{"in-app", "email", "telegram"}, search.Channel) {
			return fail(c, 400, "Enter a name and a valid notification channel.")
		}
		if search.Channel == "email" && user.Email == "" {
			return fail(c, 400, "Email notifications require an account.")
		}
		if search.Channel == "telegram" {
			number, err := strconv.ParseInt(search.ChatID, 10, 64)
			if err != nil || number <= 0 {
				return fail(c, 400, "Enter a positive Telegram chat ID.")
			}
			if search.Filters.Country == "" {
				search.Filters.Country = "India"
			}
		}
		search.Name = compact(search.Name, 120)
		search.Email = user.Email
		search.Since = time.Now().UTC()
		record = search
	case "cv":
		var cv CV
		if json.Unmarshal(body, &cv) != nil {
			return fail(c, 400, "Enter a valid CV.")
		}
		record = cv
	case "inbox":
		return fail(c, 405, "Use the inbox import endpoint.")
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := s.store.Save(c.UserContext(), user.ID, kind, id, encoded); err != nil {
		return err
	}
	return data(c, record)
}

func (s *server) deleteRecord(c *fiber.Ctx, user identity) error {
	if !slices.Contains(kinds, c.Params("kind")) {
		return fail(c, 400, "Invalid record type.")
	}
	if err := s.store.Delete(c.UserContext(), user.ID, c.Params("kind"), c.Params("id")); err != nil {
		return err
	}
	return data(c, true)
}

func (s *server) match(c *fiber.Ctx) error {
	var input struct {
		JobID  string   `json:"jobId"`
		Text   string   `json:"text"`
		Skills []string `json:"skills"`
	}
	if json.Unmarshal(c.Body(), &input) != nil || strings.TrimSpace(input.Text) == "" {
		return fail(c, 400, "Add CV text or skills to calculate a match.")
	}
	if input.JobID != "" {
		job, err := s.store.Job(c.UserContext(), input.JobID)
		if errors.Is(err, storage.ErrMissing) {
			return fail(c, 404, "This posting is unavailable.")
		}
		if err != nil {
			return err
		}
		input.Skills = job.Skills
	}
	return data(c, catalog.Score(input.Text, input.Skills))
}

func (s *server) importReply(c *fiber.Ctx, user identity) error {
	var reply struct {
		From          string `json:"from"`
		Subject       string `json:"subject"`
		Text          string `json:"text"`
		ApplicationID string `json:"applicationId"`
		Company       string `json:"company"`
	}
	if json.Unmarshal(c.Body(), &reply) != nil || strings.TrimSpace(reply.Subject) == "" || strings.TrimSpace(reply.Text) == "" {
		return fail(c, 400, "Enter a subject and message.")
	}
	reply.From = compact(reply.From, 240)
	reply.Subject = compact(reply.Subject, 400)
	reply.Text = compact(reply.Text, 12000)
	applications, err := s.store.Records(c.UserContext(), user.ID, "application")
	if err != nil {
		return err
	}
	var candidates []storage.Record
	search := strings.ToLower(reply.Subject + " " + reply.Text)
	for _, record := range applications {
		var app Application
		if json.Unmarshal(record.Payload, &app) != nil {
			continue
		}
		if reply.ApplicationID == record.ID || (reply.ApplicationID == "" && strings.Contains(search, strings.ToLower(app.Company)) && strings.Contains(search, strings.ToLower(app.Title))) {
			reply.Company = app.Company
			candidates = append(candidates, record)
		}
	}
	if len(candidates) == 1 {
		reply.ApplicationID = candidates[0].ID
	} else {
		reply.ApplicationID = ""
		reply.Company = ""
	}
	digest := sha256.Sum256([]byte(reply.From + "\n" + reply.Subject + "\n" + reply.Text))
	saved, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	if err := s.store.Save(c.UserContext(), user.ID, "inbox", fmt.Sprintf("%x", digest), saved); err != nil {
		return err
	}
	return data(c, reply)
}
