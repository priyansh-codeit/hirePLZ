// Command alerts delivers newly discovered results for opted-in saved searches.
// Schedule one instance per database to avoid concurrent delivery attempts.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/store"
)

type subscription struct {
	ID, Name, Channel, Target string
	Filters                   catalog.Filters
	Created                   int64
}

func main() {
	db, err := store.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	list, err := subscriptions(ctx, db)
	if err != nil {
		log.Fatal(err)
	}
	failed := false
	for _, sub := range list {
		if err := deliver(ctx, db, sub); err != nil {
			failed = true
			log.Printf("subscription %.8s: %v", sub.ID, err)
		}
	}
	if failed {
		os.Exit(1)
	}
}
func subscriptions(ctx context.Context, db *sql.DB) ([]subscription, error) {
	rows, err := db.QueryContext(ctx, "SELECT id,name,filters,channel,target,created FROM searches WHERE channel<>'none'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []subscription
	for rows.Next() {
		var sub subscription
		var data string
		if err := rows.Scan(&sub.ID, &sub.Name, &data, &sub.Channel, &sub.Target, &sub.Created); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &sub.Filters); err != nil {
			return nil, err
		}
		list = append(list, sub)
	}
	return list, rows.Err()
}
func deliver(ctx context.Context, db *sql.DB, sub subscription) error {
	if sub.Channel == "email" && os.Getenv("SMTP_ADDR") == "" {
		return nil
	}
	if sub.Channel == "telegram" && os.Getenv("TELEGRAM_BOT_TOKEN") == "" {
		return nil
	}
	filters := sub.Filters
	filters.Sort = "newest"
	const limit = 50
	var matches []catalog.Job
	for page := 1; ; page++ {
		jobs, total, err := catalog.Search(ctx, db, filters, page, limit)
		if err != nil {
			return err
		}
		for _, job := range jobs {
			if job.Demo == 1 || job.Posted < sub.Created || job.URL == "" {
				continue
			}
			var sent int
			err = db.QueryRowContext(ctx, "SELECT 1 FROM deliveries WHERE search_id=$1 AND job_id=$2", sub.ID, job.ID).Scan(&sent)
			if errors.Is(err, sql.ErrNoRows) {
				matches = append(matches, job)
			} else if err != nil {
				return err
			}
			if len(matches) == 8 {
				break
			}
		}
		if len(matches) == 8 || len(jobs) == 0 || page*limit >= total || jobs[len(jobs)-1].Posted < sub.Created {
			break
		}
	}
	if len(matches) == 0 {
		return nil
	}
	message := "New jobs for " + strings.Join(strings.Fields(sub.Name), " ") + "\n\n"
	for _, job := range matches {
		message += job.Title + " · " + job.Company + "\n" + job.URL + "\n\n"
	}
	var err error
	switch sub.Channel {
	case "telegram":
		err = telegram(ctx, sub.Target, message)
	case "email":
		err = email(ctx, sub.Target, message)
	default:
		return fmt.Errorf("unknown delivery channel")
	}
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, job := range matches {
		if _, err := tx.ExecContext(ctx, "INSERT INTO deliveries(search_id,job_id) VALUES($1,$2) ON CONFLICT DO NOTHING", sub.ID, job.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func telegram(ctx context.Context, target, message string) error {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	text := []rune(message)
	payload, err := json.Marshal(map[string]string{"chat_id": target, "text": string(text[:min(3900, len(text))])})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+token+"/sendMessage", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("could not create Telegram request")
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Telegram request failed")
	}
	defer res.Body.Close()
	var reply struct{ OK bool }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&reply) != nil || !reply.OK {
		return fmt.Errorf("Telegram rejected the message (HTTP %d)", res.StatusCode)
	}
	return nil
}
func email(ctx context.Context, target, message string) error {
	addr, from := os.Getenv("SMTP_ADDR"), os.Getenv("SMTP_FROM")
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	parsed, err := mail.ParseAddress(from)
	if err != nil || parsed.Address != from {
		return fmt.Errorf("SMTP_FROM must be a plain sender email address")
	}
	recipient, err := mail.ParseAddress(target)
	if err != nil || recipient.Address != target {
		return fmt.Errorf("invalid email recipient")
	}
	conn, err := (&net.Dialer{Timeout: 12 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return fmt.Errorf("SMTP server must advertise STARTTLS")
	}
	if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if user := os.Getenv("SMTP_USER"); user != "" {
		if err := client.Auth(smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(target); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	content := "From: " + from + "\r\nTo: " + target + "\r\nSubject: New HirePLZ matches\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + message
	if _, err := io.WriteString(data, content); err != nil {
		return err
	}
	if err := data.Close(); err != nil {
		return err
	}
	return client.Quit()
}
