package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/alexander-nielson/date-alex/internal/security"
	"github.com/alexander-nielson/date-alex/internal/store"
)

const defaultResendBaseURL = "https://api.resend.com"

// ResendClient posts transactional alerts and static visitor receipts via Resend HTTP API.
type ResendClient struct {
	APIKey    string
	FromEmail string
	BaseURL   string
	Client    *http.Client
}

type resendEmailPayload struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
	Text    string   `json:"text,omitempty"`
}

func encodeQueryComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// BuildSMSLink builds a native sms: URI pre-populated with a personal greeting.
func BuildSMSLink(phone, senderName string) string {
	name := strings.TrimSpace(senderName)
	greeting := "Hi there, this is Alex!"
	if name != "" {
		greeting = fmt.Sprintf("Hi %s, this is Alex!", name)
	}
	return fmt.Sprintf("sms:%s?&body=%s", phone, encodeQueryComponent(greeting))
}

// BuildMailtoLink builds a mailto: URI for replying personally via email.
func BuildMailtoLink(email string) string {
	return fmt.Sprintf("mailto:%s?subject=%s", email, encodeQueryComponent("Re: datealex.love"))
}

// BuildAdminScrollLink builds an HMAC-signed one-tap admin link for Alex.
func BuildAdminScrollLink(baseURL, threadID string, signingSecret []byte) string {
	mac := security.SignAdminToken(threadID, signingSecret)
	return fmt.Sprintf("%s/scroll/%s?admin=%s", strings.TrimRight(baseURL, "/"), threadID, mac)
}

// BuildVisitorConfirmationEmail returns a 100% static parchment-styled receipt.
// CRITICAL ANTI-ABUSE RULE: It accepts zero arguments so user-submitted bodies,
// names, or URLs can never be echoed to an arbitrary visitor email address.
func BuildVisitorConfirmationEmail() (subject, htmlBody, textBody string) {
	subject = "Alex's raven received your note — datealex.love"
	htmlBody = `<!DOCTYPE html>
<html lang="en">
<body style="margin:0;padding:32px 16px;background-color:#0D0B11;color:#EAE2D3;font-family:Georgia,serif;">
  <div style="max-width:560px;margin:0 auto;background-color:#16131D;border:1px solid #C9A256;border-radius:16px;padding:32px;">
    <p style="margin:0 0 10px 0;font-size:12px;letter-spacing:2px;text-transform:uppercase;color:#C9A256;">datealex.love</p>
    <h1 style="margin:0 0 16px 0;font-size:26px;font-weight:600;color:#EAE2D3;">Your scroll landed safely.</h1>
    <p style="margin:0 0 16px 0;font-size:16px;line-height:1.6;color:#D8CFC0;font-family:sans-serif;">
      Thank you for reaching out. My digital raven has delivered your note straight to me, and I will write back personally soon.
    </p>
    <p style="margin:0;font-size:14px;line-height:1.5;color:#A39B93;font-family:sans-serif;">
      — Alex Nielson
    </p>
  </div>
</body>
</html>`
	textBody = "Your scroll landed safely.\n\nThank you for reaching out on datealex.love. My digital raven delivered your note straight to me, and I will write back personally soon.\n\n— Alex Nielson"
	return subject, htmlBody, textBody
}

var alexAlertTmpl = template.Must(template.New("alexAlert").Parse(`<!DOCTYPE html>
<html lang="en">
<body style="margin:0;padding:24px;background-color:#0D0B11;color:#EAE2D3;font-family:sans-serif;">
  <div style="max-width:600px;margin:0 auto;background-color:#16131D;border:1px solid #C9A256;border-radius:16px;padding:28px;">
    <p style="margin:0 0 8px 0;font-size:12px;letter-spacing:2px;text-transform:uppercase;color:#C9A256;">{{.Heading}}</p>
    <h1 style="margin:0 0 16px 0;font-size:22px;color:#EAE2D3;">{{.SenderLabel}} ({{.ThreadType}})</h1>
    <p style="margin:0 0 8px 0;font-size:14px;color:#A39B93;">Reply Preference: <strong style="color:#EAE2D3;">{{.ReplyMethod}}</strong></p>
    {{if .Phone}}<p style="margin:0 0 8px 0;font-size:14px;color:#A39B93;">Phone: <strong style="color:#EAE2D3;">{{.Phone}}</strong></p>{{end}}
    {{if .Email}}<p style="margin:0 0 8px 0;font-size:14px;color:#A39B93;">Email: <strong style="color:#EAE2D3;">{{.Email}}</strong></p>{{end}}
    {{if .SocialURL}}<p style="margin:0 0 12px 0;font-size:14px;color:#A39B93;">Profile: <a href="{{.SocialURL}}" style="color:#C9A256;">{{.SocialURL}}</a></p>{{end}}
    <div style="margin:16px 0;padding:16px;background-color:#1A161F;border:1px solid rgba(201,162,86,0.3);border-radius:12px;white-space:pre-wrap;color:#EAE2D3;font-size:15px;line-height:1.6;">{{.Body}}</div>
    <div style="margin-top:20px;">
      {{if .SMSHrefAttr}}<a {{.SMSHrefAttr}} style="display:inline-block;margin-right:10px;margin-bottom:8px;padding:10px 18px;background-color:#8C2332;color:#EAE2D3;text-decoration:none;border-radius:999px;font-weight:600;font-size:14px;">Text Her Now</a>{{end}}
      {{if .MailtoURL}}<a href="{{.MailtoURL}}" style="display:inline-block;margin-right:10px;margin-bottom:8px;padding:10px 18px;background-color:#B86B43;color:#EAE2D3;text-decoration:none;border-radius:999px;font-weight:600;font-size:14px;">Email Reply</a>{{end}}
      <a href="{{.AdminURL}}" style="display:inline-block;margin-bottom:8px;padding:10px 18px;background-color:#211C2B;border:1px solid #C9A256;color:#EAE2D3;text-decoration:none;border-radius:999px;font-weight:600;font-size:14px;">Open Admin Scroll</a>
    </div>
  </div>
</body>
</html>`))

type alexAlertData struct {
	Heading     string
	SenderLabel string
	ThreadType  string
	ReplyMethod string
	Phone       string
	Email       string
	SocialURL   string
	Body        string
	SMSHrefAttr template.HTMLAttr
	MailtoURL   template.URL
	AdminURL    template.URL
}

func (c *ResendClient) SendVisitorReceipt(ctx context.Context, toEmail string) error {
	subject, htmlBody, textBody := BuildVisitorConfirmationEmail()
	return c.send(ctx, resendEmailPayload{
		From:    c.FromEmail,
		To:      []string{toEmail},
		Subject: subject,
		HTML:    htmlBody,
		Text:    textBody,
	})
}

func (c *ResendClient) SendAlexAlert(ctx context.Context, alexEmail string, t *store.Thread, adminURL, subject string) error {
	sender := strings.TrimSpace(t.SenderName)
	if sender == "" {
		sender = "Secret Admirer"
	}
	body := ""
	if len(t.Messages) > 0 {
		body = t.Messages[len(t.Messages)-1].Body
	}
	data := alexAlertData{
		Heading:     "datealex.love Raven Dispatch",
		SenderLabel: sender,
		ThreadType:  string(t.Type),
		ReplyMethod: string(t.ReplyMethod),
		Phone:       t.Phone,
		Email:       t.Email,
		SocialURL:   t.SocialURL,
		Body:        body,
		AdminURL:    template.URL(adminURL),
	}
	if t.Phone != "" {
		data.SMSHrefAttr = template.HTMLAttr(`href="` + html.EscapeString(BuildSMSLink(t.Phone, t.SenderName)) + `"`)
	}
	if t.Email != "" {
		data.MailtoURL = template.URL(BuildMailtoLink(t.Email))
	}

	var buf bytes.Buffer
	if err := alexAlertTmpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("render alex alert template: %w", err)
	}
	return c.send(ctx, resendEmailPayload{
		From:    c.FromEmail,
		To:      []string{alexEmail},
		Subject: subject,
		HTML:    buf.String(),
	})
}

func (c *ResendClient) SendAlexReplyAlert(ctx context.Context, alexEmail string, t *store.Thread, note store.Note, adminURL string) error {
	clone := *t
	clone.Messages = []store.Note{note}
	return c.SendAlexAlert(ctx, alexEmail, &clone, adminURL, "New Secret Scroll reply on datealex.love")
}

func (c *ResendClient) send(ctx context.Context, payload resendEmailPayload) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal resend payload: %w", err)
	}
	base := c.BaseURL
	if base == "" {
		base = defaultResendBaseURL
	}
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/emails", bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("build resend request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("resend request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("resend unexpected status %d", resp.StatusCode)
	}
	return nil
}
