package notify

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/alexander-nielson/date-alex/content"
	"github.com/alexander-nielson/date-alex/internal/config"
	"github.com/alexander-nielson/date-alex/internal/store"
)

const dispatchTimeout = 10 * time.Second

// AsyncDispatcher fans out non-blocking notifications to Resend and Pushover.
type AsyncDispatcher struct {
	logger        *slog.Logger
	profile       *content.Profile
	resend        *ResendClient
	pushover      *PushoverClient
	alexEmail     string
	baseURL       string
	signingSecret []byte

	wg sync.WaitGroup
}

// NewAsyncDispatcher constructs a non-blocking notification dispatcher from config.
func NewAsyncDispatcher(cfg *config.Config, logger *slog.Logger) *AsyncDispatcher {
	if logger == nil {
		logger = slog.Default()
	}
	httpClient := &http.Client{Timeout: dispatchTimeout}

	var resend *ResendClient
	if cfg.ResendAPIKey != "" {
		resend = &ResendClient{
			APIKey:    cfg.ResendAPIKey,
			FromEmail: cfg.ResendFromEmail,
			BaseURL:   defaultResendBaseURL,
			Client:    httpClient,
		}
	}

	var pushover *PushoverClient
	if cfg.PushoverAppToken != "" && cfg.PushoverUserKey != "" {
		pushover = &PushoverClient{
			AppToken: cfg.PushoverAppToken,
			UserKey:  cfg.PushoverUserKey,
			BaseURL:  defaultPushoverBaseURL,
			Client:   httpClient,
		}
	}

	return &AsyncDispatcher{
		logger:        logger,
		profile:       content.MustLoad(),
		resend:        resend,
		pushover:      pushover,
		alexEmail:     cfg.AlexAlertEmail,
		baseURL:       strings.TrimRight(cfg.BaseURL, "/"),
		signingSecret: cfg.AdminSigningSecret,
	}
}

func (d *AsyncDispatcher) launch(fn func(ctx context.Context)) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), dispatchTimeout)
		defer cancel()
		fn(ctx)
	}()
}

// NotifyNewThread alerts Alex via Pushover + Resend and sends a static receipt if reply_method == "email".
func (d *AsyncDispatcher) NotifyNewThread(t *store.Thread) {
	if t == nil {
		return
	}
	adminURL := BuildAdminScrollLink(d.baseURL, t.ID, d.signingSecret)

	d.launch(func(ctx context.Context) {
		if d.pushover != nil {
			if err := d.pushover.SendNewThreadAlert(ctx, t, adminURL); err != nil {
				d.logger.Error("pushover new thread alert failed", "thread_id", t.ID, "err", err)
			}
		}
		if d.resend != nil {
			if d.alexEmail != "" {
				if err := d.resend.SendAlexAlert(ctx, d.alexEmail, t, adminURL, "New submission on datealex.love"); err != nil {
					d.logger.Error("resend alex alert failed", "thread_id", t.ID, "err", err)
				}
			}
			if t.ReplyMethod == store.ReplyEmail && t.Email != "" {
				var err error
				if t.Type == store.ThreadDateRequest {
					summary := BuildSafeDateSummary(d.profile, t)
					err = d.resend.SendVisitorDateReceipt(ctx, t.Email, summary)
				} else {
					err = d.resend.SendVisitorReceipt(ctx, t.Email)
				}
				if err != nil {
					d.logger.Error("resend visitor receipt failed", "thread_id", t.ID, "err", err)
				}
			}
		}
	})
}

// NotifyScrollReply alerts Alex when a visitor posts a follow-up note on a Secret Scroll.
func (d *AsyncDispatcher) NotifyScrollReply(t *store.Thread, note store.Note) {
	if t == nil {
		return
	}
	adminURL := BuildAdminScrollLink(d.baseURL, t.ID, d.signingSecret)

	d.launch(func(ctx context.Context) {
		if d.pushover != nil {
			if err := d.pushover.SendScrollReplyAlert(ctx, t, note, adminURL); err != nil {
				d.logger.Error("pushover scroll reply alert failed", "thread_id", t.ID, "err", err)
			}
		}
		if d.resend != nil && d.alexEmail != "" {
			if err := d.resend.SendAlexReplyAlert(ctx, d.alexEmail, t, note, adminURL); err != nil {
				d.logger.Error("resend scroll reply alert failed", "thread_id", t.ID, "err", err)
			}
		}
	})
}

// NotifyPhoneUpgrade sends a high-priority alert when a visitor shares their phone number on a scroll.
func (d *AsyncDispatcher) NotifyPhoneUpgrade(t *store.Thread) {
	if t == nil {
		return
	}
	adminURL := BuildAdminScrollLink(d.baseURL, t.ID, d.signingSecret)

	d.launch(func(ctx context.Context) {
		if d.pushover != nil {
			if err := d.pushover.SendPhoneUpgradeAlert(ctx, t, adminURL); err != nil {
				d.logger.Error("pushover phone upgrade alert failed", "thread_id", t.ID, "err", err)
			}
		}
		if d.resend != nil && d.alexEmail != "" {
			if err := d.resend.SendAlexAlert(ctx, d.alexEmail, t, adminURL, "She shared her phone number on datealex.love!"); err != nil {
				d.logger.Error("resend phone upgrade alert failed", "thread_id", t.ID, "err", err)
			}
		}
	})
}

// Shutdown waits for in-flight notifications to complete or ctx to expire.
func (d *AsyncDispatcher) Shutdown(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		d.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
