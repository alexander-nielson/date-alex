package notify

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/alexander-nielson/date-alex/internal/store"
)

const defaultPushoverBaseURL = "https://api.pushover.net"

// PushoverClient sends instant mobile push alerts with one-tap action deep links to Alex.
type PushoverClient struct {
	AppToken string
	UserKey  string
	BaseURL  string
	Client   *http.Client
}

func (c *PushoverClient) SendNewThreadAlert(ctx context.Context, t *store.Thread, adminURL string) error {
	sender := strings.TrimSpace(t.SenderName)
	if sender == "" {
		sender = "Secret Admirer"
	}
	preview := ""
	if len(t.Messages) > 0 {
		preview = clipPreview(t.Messages[0].Body, 220)
	}
	title := fmt.Sprintf("datealex.love: %s (%s)", sender, t.Type)
	msg, primaryURL, urlTitle := formatPushoverBody(t, preview, adminURL)
	return c.post(ctx, title, msg, primaryURL, urlTitle, "0")
}

func (c *PushoverClient) SendScrollReplyAlert(ctx context.Context, t *store.Thread, note store.Note, adminURL string) error {
	sender := strings.TrimSpace(t.SenderName)
	if sender == "" {
		sender = "Secret Admirer"
	}
	title := fmt.Sprintf("Scroll Reply from %s", sender)
	msg, primaryURL, urlTitle := formatPushoverBody(t, clipPreview(note.Body, 220), adminURL)
	return c.post(ctx, title, msg, primaryURL, urlTitle, "0")
}

func (c *PushoverClient) SendPhoneUpgradeAlert(ctx context.Context, t *store.Thread, adminURL string) error {
	sender := strings.TrimSpace(t.SenderName)
	if sender == "" {
		sender = "Secret Admirer"
	}
	title := fmt.Sprintf("Phone Shared: %s", sender)
	msg, primaryURL, urlTitle := formatPushoverBody(t, "She just shared her phone number on your Secret Scroll!", adminURL)
	return c.post(ctx, title, msg, primaryURL, urlTitle, "1")
}

func formatPushoverBody(t *store.Thread, preview, adminURL string) (message, primaryURL, urlTitle string) {
	var b strings.Builder
	b.WriteString(html.EscapeString(preview))
	b.WriteString("\n\n")

	primaryURL = adminURL
	urlTitle = "Open Admin Scroll"

	if t.Phone != "" {
		smsLink := BuildSMSLink(t.Phone, t.SenderName)
		primaryURL = smsLink
		urlTitle = "Text Her Now"
		fmt.Fprintf(&b, "<a href=\"%s\">Text %s</a> · ", html.EscapeString(smsLink), html.EscapeString(t.Phone))
	} else if t.Email != "" {
		mailto := BuildMailtoLink(t.Email)
		primaryURL = mailto
		urlTitle = "Reply via Email"
		fmt.Fprintf(&b, "<a href=\"%s\">Email %s</a> · ", html.EscapeString(mailto), html.EscapeString(t.Email))
	}

	fmt.Fprintf(&b, "<a href=\"%s\">Admin Scroll</a>", html.EscapeString(adminURL))
	return b.String(), primaryURL, urlTitle
}

func (c *PushoverClient) post(ctx context.Context, title, message, primaryURL, urlTitle, priority string) error {
	form := url.Values{}
	form.Set("token", c.AppToken)
	form.Set("user", c.UserKey)
	form.Set("title", title)
	form.Set("message", message)
	form.Set("html", "1")
	form.Set("url", primaryURL)
	form.Set("url_title", urlTitle)
	form.Set("priority", priority)

	base := c.BaseURL
	if base == "" {
		base = defaultPushoverBaseURL
	}
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/1/messages.json", strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build pushover request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("pushover request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("pushover unexpected status %d", resp.StatusCode)
	}
	return nil
}

func clipPreview(s string, max int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}
