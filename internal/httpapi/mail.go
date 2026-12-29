package httpapi

import (
	"alece/internal/identity"
	"context"
	"crypto/tls"
	"net/mail"
	"net/smtp"
	"strings"
	"sync"
	"time"
)

// A senha de aplicativo existe somente durante a execução do servidor.
type mailer struct {
	mu           sync.Mutex
	from, secret string
	last         time.Time
	send         func(context.Context, string, string, string) error
}

func (m *mailer) configure(from, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	from = strings.TrimSpace(from)
	secret = strings.ReplaceAll(secret, " ", "")
	if from != "" || secret != "" {
		addr, err := mail.ParseAddress(from)
		if err != nil || addr.Address != from || len(secret) != 16 || strings.ContainsAny(secret, "\r\n") {
			return identity.ErrInvalidInput
		}
	}
	m.from = from
	m.secret = secret
	return nil
}
func (m *mailer) status() string { m.mu.Lock(); defer m.mu.Unlock(); return m.from }
func (m *mailer) test(ctx context.Context, to string) (string, error) {
	m.mu.Lock()
	if m.from == "" {
		m.mu.Unlock()
		return "Envio desativado.", nil
	}
	if time.Since(m.last) < time.Minute {
		m.mu.Unlock()
		return "Aguarde um minuto para repetir o teste.", nil
	}
	m.last = time.Now()
	from, pass := m.from, m.secret
	m.mu.Unlock()
	if err := m.send(ctx, from, pass, to); err != nil {
		return "Falha no envio. Confira a rede e a senha de app.", nil
	}
	return "O Gmail aceitou a mensagem de teste.", nil
}
func gmail(ctx context.Context, from, secret, to string) error {
	if strings.ContainsAny(from, "\r\n") || strings.ContainsAny(to, "\r\n") {
		return identity.ErrInvalidInput
	}
	const host = "smtp.gmail.com"
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	d := tls.Dialer{Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}
	conn, err := d.DialContext(ctx, "tcp", host+":465")
	if err != nil {
		return err
	}
	defer conn.Close()
	until, _ := ctx.Deadline()
	if err = conn.SetDeadline(until); err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err = client.Auth(smtp.PlainAuth("", from, secret, host)); err != nil {
		return err
	}
	if err = client.Mail(from); err != nil {
		return err
	}
	if err = client.Rcpt(to); err != nil {
		return err
	}
	body, err := client.Data()
	if err != nil {
		return err
	}
	if _, err = body.Write([]byte("From: " + from + "\r\nTo: " + to + "\r\nSubject: ALECE - Teste de envio\r\n\r\nEste teste foi solicitado pelo administrador do ALECE.\r\n")); err != nil {
		return err
	}
	return body.Close()
}
