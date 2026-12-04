package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"auth.ngelmak.org/config"
	"auth.ngelmak.org/internal/infra/secrets"
	"auth.ngelmak.org/pkg/logger"
	gomail "github.com/go-mail/mail/v2"
	"github.com/jaytaylor/html2text"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

const (
	templatesDir = "template"
	localesDir   = "locales"
)

var supported = []string{"fr", "en"}

var (
	ErrStopped    = errors.New("mail: service stopped")
	ErrNotReady   = errors.New("mail: mailer is initializing, please retry")
	ErrInitFailed = errors.New("mail: initialization failed")
)

type Message struct {
	To         string
	Lang       string
	Template   string
	SubjectKey string
	Data       map[string]any
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

type job struct {
	to, subject, html, text string
}

type Mailer struct {
	cfg config.EmailConfig

	bundle           *i18n.Bundle
	defaultLocalizer *i18n.Localizer

	htmlTemplates *template.Template
	textTemplates *template.Template

	queue  chan job
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// Async init channels
	ready  chan struct{} // closed when Start()
	failed chan struct{}
}

var _ Sender = (*Mailer)(nil)

// New creates the Mailer instance immediately.
// The queue is ready to accept jobs, but Send will return ErrNotReady
// until Start() completes in the background.
func New(ctx context.Context, cfg *config.AppConfig, store *secrets.Store) (*Mailer, error) {
	mctx, cancel := context.WithCancel(context.Background())

	mailer := &Mailer{
		cfg:    cfg.Email,
		bundle: i18n.NewBundle(language.Make(cfg.Email.DefaultLocale)),
		queue:  make(chan job, cfg.Email.BufferSize),
		ctx:    mctx,
		cancel: cancel,
		ready:  make(chan struct{}),
		failed: make(chan struct{}),
	}

	go func() {
		pass, err := store.KV(ctx, cfg.Email.SMTPPath, "noreply-password")
		if err != nil {
			logger.Log.Error("[EMAIL]: vault password fetch failed: %v", err)
			close(mailer.failed)
			return
		}
		mailer.cfg.SMTPPassword = pass

		checkCtx, checkCancel := context.WithTimeout(mctx, 5*time.Second)
		err = CheckSMTP(checkCtx, mailer.cfg)
		checkCancel()
		if err != nil {
			logger.Log.Error("[EMAIL]: smtp check failed: %v", err)
			close(mailer.failed)
			return
		}
		logger.Log.Info("[EMAIL]: smtp reachable and authenticated")

		if err := mailer.Start(mctx); err != nil {
			logger.Log.Error("[EMAIL]: startup failed: %v", err)
			close(mailer.failed)
			return
		}

		close(mailer.ready)
		logger.Log.Debug("[EMAIL]: ready (%d workers)", cfg.Email.Workers)
	}()

	// Start initialization in background
	// go func() {
	// 	// Fetch password from Vault
	// 	pass, err := store.KV(ctx, cfg.Email.SMTPPath, "noreply-password")
	// 	if err != nil {
	// 		logger.Log.Error("[EMAIL]: vault password fetch failed: %v", err)
	// 		close(mailer.failed)
	// 		return
	// 	}
	// 	mailer.cfg.SMTPPassword = pass

	// 	// Start workers (templates, locale, dialer)
	// 	if err := mailer.Start(mctx); err != nil {
	// 		logger.Log.Error("[EMAIL]: startup failed: %v", err)
	// 		close(mailer.failed)
	// 		return
	// 	}

	// 	// Mark as ready
	// 	close(mailer.ready)
	// 	logger.Log.Debug("[EMAIL]: ready (%d workers)", cfg.Email.Workers)

	// 	// Optional test mail (non-blocking)
	// 	go func() {
	// 		if err := mailer.SendTestMail(mctx); err != nil {
	// 			logger.Log.Error("[EMAIL]: test mail failed: %v", err)
	// 		}
	// 	}()
	// }()

	return mailer, nil
}

func (m *Mailer) Start(_ context.Context) error {
	m.bundle.RegisterUnmarshalFunc("json", json.Unmarshal)
	for _, l := range supported {
		if _, err := m.bundle.LoadMessageFile(filepath.Join(localesDir, l+".json")); err != nil {
			return fmt.Errorf("mail: locale %s: %w", l, err)
		}
	}

	// Create a default localizer for template-level translations
	defaultLoc := i18n.NewLocalizer(m.bundle, m.cfg.DefaultLocale)
	m.defaultLocalizer = defaultLoc

	funcMap := template.FuncMap{
		"t": func(id string) string {
			msg, err := m.defaultLocalizer.Localize(&i18n.LocalizeConfig{MessageID: id})
			if err != nil {
				return fmt.Sprintf("[MISSING: %s]", id)
			}
			return msg
		},
	}

	// Parse HTML templates
	htmlTmpl, err := template.New("html").Funcs(funcMap).ParseGlob(filepath.Join(templatesDir, "html/*.html"))
	if err != nil {
		return fmt.Errorf("mail: html templates: %w", err)
	}

	// Parse text templates
	textTmpl, err := template.New("text").Funcs(funcMap).ParseGlob(filepath.Join(templatesDir, "text/*.txt"))
	if err != nil {
		return fmt.Errorf("mail: text templates: %w", err)
	}

	m.htmlTemplates = htmlTmpl
	m.textTemplates = textTmpl

	if m.cfg.BufferSize <= 0 {
		m.cfg.BufferSize = 20
	}

	m.queue = make(chan job, m.cfg.BufferSize)

	if m.cfg.Workers <= 0 {
		m.cfg.Workers = 4
	}

	for i := 0; i < m.cfg.Workers; i++ {
		m.wg.Add(1)
		go m.worker()
	}
	return nil
}

func (m *Mailer) Stop() {
	m.cancel()
	m.wg.Wait()
}

// Send queues an email. If the mailer isn't ready yet, it returns ErrNotReady.
// It does not block startup.
func (m *Mailer) Send(ctx context.Context, msg Message) error {
	select {
	case <-m.ready:
		// Mailer is ready, proceed to queue
	case <-m.failed:
		return ErrInitFailed
	case <-ctx.Done():
		return ctx.Err()
	default:
		// Not ready yet, don't block
		return ErrNotReady
	}
	if m.ctx.Err() != nil {
		return ErrStopped
	}
	j, err := m.render(&msg)
	if err != nil {
		return err
	}
	select {
	case m.queue <- j:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-m.ctx.Done():
		return ErrStopped
	}
}

// Wait blocks until the mailer is ready or fails.
// Useful for integration tests or shutdown logic.
func (m *Mailer) Wait(ctx context.Context) error {
	select {
	case <-m.ready:
		return nil
	case <-m.failed:
		return ErrInitFailed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Mailer) render(msg *Message) (job, error) {
	loc := i18n.NewLocalizer(m.bundle, msg.Lang, m.cfg.DefaultLocale)

	subject, err := loc.Localize(&i18n.LocalizeConfig{MessageID: msg.SubjectKey, TemplateData: msg.Data})
	if err != nil {
		return job{}, fmt.Errorf("mail: subject %s: %w", msg.SubjectKey, err)
	}

	data := make(map[string]any, len(msg.Data))
	for k, v := range msg.Data {
		data[k] = v
	}

	// Choose template set by extension
	var tmpl *template.Template
	if strings.HasSuffix(msg.Template, ".txt") {
		tmpl = m.textTemplates
	} else {
		tmpl = m.htmlTemplates
	}

	if tmpl == nil {
		return job{}, errors.New("mail: no template set loaded")
	}

	// ExecuteTemplate uses the template name as stored — since we used ParseGlob,
	// the name includes the extension (e.g. "welcome.html"). If msg.Template is
	// just "welcome", strip it:
	name := msg.Template
	if !strings.HasSuffix(name, ".html") && !strings.HasSuffix(name, ".txt") {
		if tmpl == m.htmlTemplates {
			name = name + ".html"
		} else {
			name = name + ".txt"
		}
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return job{}, fmt.Errorf("mail: template %s: %w", name, err)
	}

	text, err := html2text.FromString(buf.String())
	if err != nil {
		return job{}, fmt.Errorf("mail: text part: %w", err)
	}

	return job{to: msg.To, subject: subject, html: buf.String(), text: text}, nil
}

func (m *Mailer) worker() {
	defer m.wg.Done()
	for {
		select {
		case <-m.ctx.Done():
			return
		case j := <-m.queue:
			ctx, cancel := context.WithTimeout(m.ctx, m.cfg.SendTimeout)
			err := m.deliverWithin(ctx, j)
			cancel()
			if err != nil {
				logger.Log.Error("Error while sending email to %v: %v", j.to, err)
			}
		}
	}
}

func (m *Mailer) deliverWithin(ctx context.Context, j job) error {
	done := make(chan error, 1)
	go func() { done <- m.deliver(j) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Mailer) deliver(j job) error {
	msg := gomail.NewMessage()
	msg.SetAddressHeader("From", m.cfg.FromEmail, m.cfg.FromName)
	msg.SetHeader("To", j.to)
	msg.SetHeader("Subject", j.subject)
	msg.SetBody("text/plain", j.text)
	msg.AddAlternative("text/html", j.html)

	dialer := &gomail.Dialer{
		Host:     m.cfg.SMTPHost,
		Port:     m.cfg.SMTPPort,
		Username: m.cfg.SMTPUsername,
		Password: m.cfg.SMTPPassword,
		TLSConfig: &tls.Config{
			ServerName:         m.cfg.SMTPHost,
			InsecureSkipVerify: true,
		},
	}

	return dialer.DialAndSend(msg)
}
