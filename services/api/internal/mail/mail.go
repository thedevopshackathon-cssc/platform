// Package mail sends the few emails the platform needs (verification codes). The rest of the api only knows the Sender
// interface, so tests record messages and a server without mail settings just writes them to its log.
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Message is one plain text email.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers a message or reports why it could not.
type Sender interface {
	Send(ctx context.Context, message Message) error
}

// SMTP sends through a mail server. Port 465 uses TLS from the start; any other port (usually 587) upgrades with STARTTLS.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	// From is the sender, for example "The DevOps Hackathon <hello@example.org>".
	From string
}

// ErrNotConfigured means the SMTP settings are incomplete.
var ErrNotConfigured = errors.New("mail: SMTP settings are incomplete")

// Send delivers the message. The whole conversation with the server is limited to 20 seconds.
func (smtpSender *SMTP) Send(ctx context.Context, message Message) error {
	if smtpSender.Host == "" || smtpSender.From == "" {
		return ErrNotConfigured
	}
	from, err := netmail.ParseAddress(smtpSender.From)
	if err != nil {
		return fmt.Errorf("mail: bad From address: %w", err)
	}
	to, err := netmail.ParseAddress(message.To)
	if err != nil {
		return fmt.Errorf("mail: bad recipient: %w", err)
	}
	// A line break in a header would let a caller add headers of their own.
	if strings.ContainsAny(message.Subject, "\r\n") {
		return errors.New("mail: subject must be one line")
	}
	port := smtpSender.Port
	if port == 0 {
		port = 587
	}

	deadline := time.Now().Add(20 * time.Second)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	address := net.JoinHostPort(smtpSender.Host, strconv.Itoa(port))
	dialer := &net.Dialer{Deadline: deadline}
	tlsConfig := &tls.Config{ServerName: smtpSender.Host, MinVersion: tls.VersionTLS12}

	var connection net.Conn
	if port == 465 {
		connection, err = tls.DialWithDialer(dialer, "tcp", address, tlsConfig)
	} else {
		connection, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return fmt.Errorf("mail: connect: %w", err)
	}
	_ = connection.SetDeadline(deadline)

	client, err := smtp.NewClient(connection, smtpSender.Host)
	if err != nil {
		_ = connection.Close()
		return fmt.Errorf("mail: greeting: %w", err)
	}
	defer func() { _ = client.Close() }()

	if port != 465 {
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	}
	if smtpSender.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", smtpSender.Username, smtpSender.Password, smtpSender.Host)); err != nil {
			return fmt.Errorf("mail: login: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("mail: sender: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("mail: recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("mail: data: %w", err)
	}
	if _, err := writer.Write([]byte(render(from, to, message))); err != nil {
		return fmt.Errorf("mail: write: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("mail: finish: %w", err)
	}

	return client.Quit()
}

// render builds the raw message with the headers a mail server expects.
func render(from *netmail.Address, to *netmail.Address, message Message) string {
	identifier := make([]byte, 12)
	_, _ = rand.Read(identifier)
	domain := "localhost"
	if at := strings.LastIndex(from.Address, "@"); at >= 0 {
		domain = from.Address[at+1:]
	}
	headers := []string{
		"From: " + from.String(),
		"To: " + to.String(),
		"Subject: " + mimeHeader(message.Subject),
		"Date: " + time.Now().UTC().Format(time.RFC1123Z),
		"Message-ID: <" + hex.EncodeToString(identifier) + "@" + domain + ">",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
	}
	body := strings.ReplaceAll(strings.ReplaceAll(message.Body, "\r\n", "\n"), "\n", "\r\n")

	return strings.Join(headers, "\r\n") + "\r\n\r\n" + body + "\r\n"
}

func mimeHeader(value string) string {
	for _, character := range value {
		if character > 126 {
			return mime.QEncoding.Encode("utf-8", value)
		}
	}

	return value
}

// Log writes messages to the api's log instead of sending them. It is for local work, where nobody has mail settings.
type Log struct {
	Logger *slog.Logger
}

// Send logs the message, code included.
func (logSender Log) Send(_ context.Context, message Message) error {
	logSender.Logger.Warn("mail not configured, message not sent", "to", message.To, "subject", message.Subject, "body", message.Body)

	return nil
}

// Recorder keeps messages in memory. Tests use it to read the code an email carries.
type Recorder struct {
	mu       sync.Mutex
	Messages []Message
}

// Send records the message.
func (recorder *Recorder) Send(_ context.Context, message Message) error {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.Messages = append(recorder.Messages, message)

	return nil
}

// Last returns the newest message sent to an address, or false when there is none.
func (recorder *Recorder) Last(to string) (Message, bool) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	for index := len(recorder.Messages) - 1; index >= 0; index-- {
		if strings.EqualFold(recorder.Messages[index].To, to) {
			return recorder.Messages[index], true
		}
	}

	return Message{}, false
}

// Count is how many messages were sent to an address.
func (recorder *Recorder) Count(to string) int {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	total := 0
	for _, message := range recorder.Messages {
		if strings.EqualFold(message.To, to) {
			total++
		}
	}

	return total
}
