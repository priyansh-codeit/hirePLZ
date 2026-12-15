package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/priyansh-codeit/hirePLZ/internal/api"
	"github.com/priyansh-codeit/hirePLZ/internal/catalog"
	"github.com/priyansh-codeit/hirePLZ/internal/storage"
)

func allowed(value, env string) bool {
	return value != "" && slices.ContainsFunc(strings.Split(os.Getenv(env), ","), func(item string) bool {
		return strings.EqualFold(value, strings.TrimSpace(item))
	})
}

func email(ctx context.Context, destination, text string) error {
	from, err := mail.ParseAddress(os.Getenv("SMTP_FROM"))
	if err != nil {
		return errors.New("SMTP_FROM must be a valid address")
	}
	host, port := os.Getenv("SMTP_HOST"), os.Getenv("SMTP_PORT")
	if host == "" {
		return errors.New("SMTP_HOST is required")
	}
	if port == "" {
		port = "587"
	}
	user := os.Getenv("SMTP_USER")
	if user == "" {
		return errors.New("SMTP_USER is required")
	}
	auth := smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)
	message := "From: " + from.String() + "\r\nTo: " + destination + "\r\nSubject: hireplz job alert\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + strings.ReplaceAll(text, "\n", "\r\n")
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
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
	if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
		return err
	}
	if err := client.Auth(auth); err != nil {
		return err
	}
	if err := client.Mail(from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(destination); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write([]byte(message)); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	_ = client.Quit()
	return nil
}

func telegram(ctx context.Context, destination, text string) error {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		return errors.New("TELEGRAM_BOT_TOKEN is required")
	}
	endpoint := "https://api.telegram.org/bot" + token + "/sendMessage"
	body := url.Values{"chat_id": {destination}, "text": {text}}
	request, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(body.Encode()))
	if err != nil {
		return errors.New("invalid Telegram request")
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return errors.New("Telegram request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return fmt.Errorf("Telegram returned HTTP %d", response.StatusCode)
	}
	return nil
}

func run() error {
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	store, err := storage.Open(ctx, os.Getenv("DATABASE_URL"), false)
	if err != nil {
		return err
	}
	defer store.Close()
	jobs, err := store.Jobs(ctx)
	if err != nil {
		return err
	}
	alerts, err := store.Records(ctx, "", "search")
	if err != nil {
		return err
	}
	var failures []error
	for _, record := range alerts {
		var alert api.SavedSearch
		if json.Unmarshal(record.Payload, &alert) != nil {
			continue
		}
		var send func(string) error
		switch {
		case alert.Channel == "email" && allowed(alert.Email, "NOTIFY_EMAIL_RECIPIENTS"):
			send = func(text string) error { return email(ctx, alert.Email, text) }
		case alert.Channel == "telegram" && allowed(alert.ChatID, "NOTIFY_TELEGRAM_CHAT_IDS"):
			send = func(text string) error { return telegram(ctx, alert.ChatID, text) }
		default:
			continue
		}
		filters := catalog.Parse(alert.Filters)
		if filters.Country == "" {
			filters.Country = "India"
		}
		for _, job := range catalog.Filter(jobs, filters, time.Now()) {
			if job.Demo || job.PostedAt.Before(alert.Since) {
				continue
			}
			content := fmt.Sprintf("%s at %s\n%s\n%s", job.Title, job.Company, job.Location, job.URL)
			if err := store.DeliverOnce(ctx, record, job.ID, func() error { return send(content) }); err != nil {
				failures = append(failures, fmt.Errorf("alert %s: %w", record.ID, err))
			}
		}
	}
	return errors.Join(failures...)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
