package api

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type server struct {
	db     *sql.DB
	secure bool
}

func New(db *sql.DB) *fiber.App {
	s := server{db: db, secure: os.Getenv("COOKIE_SECURE") == "true"}
	app := fiber.New(fiber.Config{BodyLimit: 128 * 1024, DisableStartupMessage: true, ReadTimeout: 10 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 45 * time.Second})
	app.Use(recover.New())
	app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Cache-Control", "no-store")
		if c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead {
			if origin := c.Get("Origin"); origin != "" {
				from, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(from.Host, c.Get("Host")) {
					return fail(c, 403, "Request origin is not allowed")
				}
			}
			if c.Get("Sec-Fetch-Site") == "cross-site" {
				return fail(c, 403, "Request origin is not allowed")
			}
		}
		return c.Next()
	})
	app.Get("/health", func(c *fiber.Ctx) error {
		if err := db.PingContext(c.UserContext()); err != nil {
			return fail(c, 503, "Database unavailable")
		}
		return c.JSON(fiber.Map{"status": "ok"})
	})
	v := app.Group("/api/v1")
	v.Get("/jobs", s.jobs)
	v.Get("/jobs/:id", s.job)
	v.Get("/market", s.market)
	v.Post("/mcp", limiter.New(limiter.Config{Max: 90, Expiration: time.Minute}), s.mcp)
	auth := v.Group("/auth")
	auth.Get("/me", s.require, s.me)
	auth.Post("/logout", s.logout)
	throttle := limiter.New(limiter.Config{Max: 40, Expiration: time.Minute})
	auth.Post("/register", throttle, s.register)
	auth.Post("/login", throttle, s.login)
	v.Get("/applications", s.require, s.applications)
	v.Put("/applications/:id", s.require, s.putApplication)
	v.Delete("/applications/:id", s.require, s.deleteApplication)
	v.Get("/searches", s.require, s.searches)
	v.Post("/searches", s.require, s.createSearch)
	v.Delete("/searches/:id", s.require, s.deleteSearch)
	v.Get("/profile", s.require, s.getProfile)
	v.Put("/profile", s.require, s.putProfile)
	v.Post("/fit", s.require, s.fit)
	v.Post("/assistant", s.require, s.assistant)
	v.Get("/inbox", s.require, s.messages)
	v.Post("/inbox", s.require, s.createMessage)
	return app
}

func result(c *fiber.Ctx, data any) error { return c.JSON(fiber.Map{"data": data}) }
func fail(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": message})
}
func internal(c *fiber.Ctx, err error) error {
	slog.Error("request failed", "method", c.Method(), "path", c.Route().Path, "error", err)
	return fail(c, 500, "Something went wrong. Try again.")
}
func body(c *fiber.Ctx, out any) error {
	if !strings.HasPrefix(c.Get("Content-Type"), "application/json") {
		return fmt.Errorf("expected JSON")
	}
	return c.BodyParser(out)
}

func filters(c *fiber.Ctx) catalog.Filters {
	country := "India"
	if c.Context().QueryArgs().Has("country") {
		country = c.Query("country")
	}
	return catalog.Filters{Query: strings.TrimSpace(c.Query("q")), Country: country,
		City: c.Query("city"), Mode: c.Query("mode"), Level: c.Query("level"), Posted: c.Query("posted"), Sort: c.Query("sort"), Signal: c.Query("signal")}
}
func (s server) jobs(c *fiber.Ctx) error {
	f := filters(c)
	if len(f.Query) > 250 {
		return fail(c, 400, "Search is too long")
	}
	page, limit := max(1, min(c.QueryInt("page", 1), 5000)), max(1, min(c.QueryInt("limit", 12), 50))
	jobs, total, err := catalog.Search(c.UserContext(), s.db, f, page, limit)
	if err != nil {
		return internal(c, err)
	}
	return c.JSON(fiber.Map{"data": jobs, "meta": fiber.Map{"total": total, "page": page, "limit": limit}})
}
func (s server) job(c *fiber.Ctx) error {
	j, err := catalog.Get(c.UserContext(), s.db, c.Params("id"))
	if errors.Is(err, sql.ErrNoRows) {
		return fail(c, 404, "Job not found")
	}
	if err != nil {
		return internal(c, err)
	}
	return result(c, j)
}
func (s server) market(c *fiber.Ctx) error {
	rows, err := s.db.QueryContext(c.UserContext(), `SELECT city, COUNT(*) FROM (
  SELECT DISTINCT LOWER(company), LOWER(title), city, country, mode
  FROM jobs WHERE active=1 AND demo=$1 AND city<>''
 ) AS listings GROUP BY city ORDER BY COUNT(*) DESC, city LIMIT 10`, max(0, min(c.QueryInt("demo"), 1)))
	if err != nil {
		return internal(c, err)
	}
	defer rows.Close()
	list := []fiber.Map{}
	for rows.Next() {
		var city string
		var count int
		if err := rows.Scan(&city, &count); err != nil {
			return internal(c, err)
		}
		list = append(list, fiber.Map{"city": city, "count": count})
	}
	if err := rows.Err(); err != nil {
		return internal(c, err)
	}
	return result(c, list)
}

const cookieName = "hireplz_session"
const sessionAge = 14 * 24 * time.Hour

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func (s server) cookie(c *fiber.Ctx, token string, age int) {
	c.Cookie(&fiber.Cookie{Name: cookieName, Value: token, Path: "/", HTTPOnly: true, Secure: s.secure, SameSite: "Lax", MaxAge: age})
}
func (s server) loginSession(c *fiber.Ctx, id, email string) error {
	token := store.ID()
	tx, err := s.db.BeginTx(c.UserContext(), nil)
	if err != nil {
		return internal(c, err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(c.UserContext(), "DELETE FROM sessions WHERE expires<$1 OR token=$2", store.Now(), digest(c.Cookies(cookieName))); err != nil {
		return internal(c, err)
	}
	if _, err = tx.ExecContext(c.UserContext(), "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,$3)", digest(token), id, store.Now()+int64(sessionAge.Seconds())); err != nil {
		return internal(c, err)
	}
	if err = tx.Commit(); err != nil {
		return internal(c, err)
	}
	s.cookie(c, token, int(sessionAge.Seconds()))
	return result(c, fiber.Map{"email": email})
}
func (s server) register(c *fiber.Ctx) error {
	var input credentials
	if err := body(c, &input); err != nil {
		return fail(c, 400, "Invalid registration")
	}
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	addr, err := mail.ParseAddress(input.Email)
	if err != nil || addr.Address != input.Email || len(input.Email) > 254 || len(input.Password) < 10 || len(input.Password) > 72 {
		return fail(c, 400, "Enter a valid email and a password between 10 and 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return internal(c, err)
	}
	id := store.ID()
	inserted, err := s.db.ExecContext(c.UserContext(), "INSERT INTO users(id,email,password) VALUES($1,$2,$3) ON CONFLICT(email) DO NOTHING", id, input.Email, string(hash))
	if err != nil {
		return internal(c, err)
	}
	count, err := inserted.RowsAffected()
	if err != nil {
		return internal(c, err)
	}
	if count == 0 {
		return fail(c, 409, "An account already uses this email")
	}
	return s.loginSession(c, id, input.Email)
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("unused-session-password"), bcrypt.DefaultCost)

func (s server) login(c *fiber.Ctx) error {
	var input credentials
	if err := body(c, &input); err != nil || len(input.Email) > 254 || len(input.Password) > 72 {
		return fail(c, 400, "Invalid sign-in request")
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	var id, hash string
	err := s.db.QueryRowContext(c.UserContext(), "SELECT id,password FROM users WHERE email=$1", email).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		hash = string(dummyHash)
	} else if err != nil {
		return internal(c, err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) != nil || id == "" {
		return fail(c, 401, "Email or password is incorrect")
	}
	return s.loginSession(c, id, email)
}
func uid(c *fiber.Ctx) string { return c.Locals("uid").(string) }
func (s server) require(c *fiber.Ctx) error {
	token := c.Cookies(cookieName)
	if len(token) != 64 {
		return fail(c, 401, "Sign in to continue")
	}
	var id, email string
	err := s.db.QueryRowContext(c.UserContext(), `SELECT u.id,u.email FROM users u JOIN sessions s ON u.id=s.user_id
 WHERE s.token=$1 AND s.expires>$2`, digest(token), store.Now()).Scan(&id, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return fail(c, 401, "Sign in to continue")
	}
	if err != nil {
		return internal(c, err)
	}
	c.Locals("uid", id)
	c.Locals("email", email)
	return c.Next()
}
func (s server) me(c *fiber.Ctx) error { return result(c, fiber.Map{"email": c.Locals("email")}) }
func (s server) logout(c *fiber.Ctx) error {
	if _, err := s.db.ExecContext(c.UserContext(), "DELETE FROM sessions WHERE token=$1", digest(c.Cookies(cookieName))); err != nil {
		return internal(c, err)
	}
	s.cookie(c, "", -1)
	return result(c, fiber.Map{"signedOut": true})
}
