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

	"github.com/alexander-nielson/date-alex/content"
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
	subject = "Alex's raven received your note - datealex.love"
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
      - Alex Nielson
    </p>
  </div>
</body>
</html>`
	textBody = "Your scroll landed safely.\n\nThank you for reaching out on datealex.love. My digital raven delivered your note straight to me, and I will write back personally soon.\n\n- Alex Nielson"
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

// SafeDateSummary contains strictly server-allowlisted values from content/profile.yaml
// (or static "Saved with your invitation" flags) so visitor date receipts can never
// echo free-form user text, URLs, or spam-relay payloads.
type SafeDateSummary struct {
	Tier              string
	DateTitle         string
	DateSpot          string
	HasCustomIdea     bool
	FoodChoice        string
	DessertChoice     string
	Interests         []string
	HasCustomInterest bool
	Availability      []string
	HasTimingNote     bool
	HasExtraContext   bool
}

// BuildSafeDateSummary filters a Thread through the embedded profile allowlist.
func BuildSafeDateSummary(p *content.Profile, t *store.Thread) SafeDateSummary {
	if p == nil {
		p = content.MustLoad()
	}
	s := SafeDateSummary{
		Tier: "First Date (Out in SLC)",
	}
	if t == nil {
		return s
	}
	if t.DateTier == "cozy_home" {
		s.Tier = "Cozy At-Home Date (Later)"
	}
	s.DateTitle = p.CuratedDateTitle(t.DateChoice)
	if t.DateSpot != "" {
		if p.HasDateSubOption(t.DateChoice, t.DateSpot) {
			s.DateSpot = t.DateSpot
		} else {
			s.DateSpot = "Saved with your invitation"
		}
	}
	s.HasCustomIdea = strings.TrimSpace(t.CustomIdea) != ""
	if t.FoodChoice != "" {
		if t.FoodChoice != "Pitch your own idea" && (p.HasDinnerSpot(t.FoodChoice) || p.HasBrunchSpot(t.FoodChoice)) {
			s.FoodChoice = t.FoodChoice
		} else {
			s.FoodChoice = "Saved with your invitation"
		}
	}
	if t.DessertChoice != "" {
		if p.HasDessertSpot(t.DessertChoice) {
			s.DessertChoice = t.DessertChoice
		} else {
			s.DessertChoice = "Saved with your invitation"
		}
	}
	for _, tag := range t.Interests {
		if p.HasInterestTag(tag) {
			s.Interests = append(s.Interests, tag)
		} else if strings.TrimSpace(tag) != "" {
			s.HasCustomInterest = true
		}
	}
	for _, slot := range t.Availability {
		if p.HasAvailabilityPreset(slot) {
			s.Availability = append(s.Availability, slot)
		}
	}
	s.HasTimingNote = strings.TrimSpace(t.PreferredDay) != ""
	s.HasExtraContext = strings.TrimSpace(t.ExtraContext) != ""
	return s
}

var visitorDateReceiptTmpl = template.Must(template.New("visitorDateReceipt").Parse(`<!DOCTYPE html>
<html lang="en">
<body style="margin:0;padding:32px 16px;background-color:#0D0B11;color:#EAE2D3;font-family:Georgia,serif;">
  <div style="max-width:560px;margin:0 auto;background-color:#16131D;border:1px solid #C9A256;border-radius:16px;padding:32px;">
    <p style="margin:0 0 10px 0;font-size:12px;letter-spacing:2px;text-transform:uppercase;color:#C9A256;">datealex.love</p>
    <h1 style="margin:0 0 16px 0;font-size:26px;font-weight:600;color:#EAE2D3;">Your date invitation landed safely.</h1>
    <p style="margin:0 0 20px 0;font-size:15px;line-height:1.6;color:#D8CFC0;font-family:sans-serif;">
      Thank you for reaching out. My digital raven has delivered your note straight to me, and I will write back personally soon.
    </p>
    <div style="margin:20px 0;padding:18px 20px;background-color:#1A161F;border:1px solid rgba(201,162,86,0.35);border-radius:12px;font-family:sans-serif;font-size:14px;line-height:1.6;color:#EAE2D3;">
      <p style="margin:0 0 12px 0;font-size:11px;letter-spacing:2px;text-transform:uppercase;color:#B86B43;font-weight:700;">Your Date Invitation Blueprint</p>
      <p style="margin:0 0 6px 0;color:#A39B93;">Vibe: <strong style="color:#EAE2D3;">{{.Tier}}</strong></p>
      {{if .DateTitle}}<p style="margin:0 0 6px 0;color:#A39B93;">Date Idea: <strong style="color:#EAE2D3;">{{.DateTitle}}</strong></p>{{end}}
      {{if .DateSpot}}<p style="margin:0 0 6px 0;color:#A39B93;">Preferred Spot: <strong style="color:#EAE2D3;">{{.DateSpot}}</strong></p>{{end}}
      {{if .HasCustomIdea}}<p style="margin:0 0 6px 0;color:#A39B93;">Custom Idea: <strong style="color:#EAE2D3;">Saved with your invitation</strong></p>{{end}}
      {{if .FoodChoice}}<p style="margin:0 0 6px 0;color:#A39B93;">Food / Brunch: <strong style="color:#EAE2D3;">{{.FoodChoice}}</strong></p>{{end}}
      {{if .DessertChoice}}<p style="margin:0 0 6px 0;color:#A39B93;">Sweet Treat: <strong style="color:#EAE2D3;">{{.DessertChoice}}</strong></p>{{end}}
      {{if .Interests}}<p style="margin:0 0 6px 0;color:#A39B93;">Shared Interests: <strong style="color:#EAE2D3;">{{.InterestsJoined}}</strong></p>{{end}}
      {{if .HasCustomInterest}}<p style="margin:0 0 6px 0;color:#A39B93;">Extra Interests: <strong style="color:#EAE2D3;">Saved with your invitation</strong></p>{{end}}
      {{if .Availability}}<p style="margin:0 0 6px 0;color:#A39B93;">Availability: <strong style="color:#EAE2D3;">{{.AvailabilityJoined}}</strong></p>{{end}}
      {{if .HasTimingNote}}<p style="margin:0 0 6px 0;color:#A39B93;">Timing Note: <strong style="color:#EAE2D3;">Saved with your invitation</strong></p>{{end}}
      {{if .HasExtraContext}}<p style="margin:0 0 0 0;color:#A39B93;">Additional Context: <strong style="color:#EAE2D3;">Saved with your invitation</strong></p>{{end}}
    </div>
    <p style="margin:18px 0 0 0;font-size:14px;line-height:1.5;color:#A39B93;font-family:sans-serif;">
      - Alex Nielson
    </p>
  </div>
</body>
</html>`))

// BuildVisitorDateConfirmationEmail builds the visitor date receipt using strictly allowlisted
// selections from SafeDateSummary plus the standard warm confirmation copy.
func BuildVisitorDateConfirmationEmail(summary SafeDateSummary) (subject, htmlBody, textBody string) {
	subject = "Alex's raven received your date invitation - datealex.love"
	data := struct {
		SafeDateSummary
		InterestsJoined    string
		AvailabilityJoined string
	}{
		SafeDateSummary:    summary,
		InterestsJoined:    strings.Join(summary.Interests, ", "),
		AvailabilityJoined: strings.Join(summary.Availability, ", "),
	}
	var buf bytes.Buffer
	if err := visitorDateReceiptTmpl.Execute(&buf, data); err != nil {
		return BuildVisitorConfirmationEmail()
	}
	htmlBody = buf.String()

	var txt strings.Builder
	txt.WriteString("Your date invitation landed safely.\n\n")
	txt.WriteString("Thank you for reaching out on datealex.love. My digital raven has delivered your note straight to me, and I will write back personally soon.\n\n")
	txt.WriteString("Your Date Invitation Blueprint:\n")
	txt.WriteString("- Vibe: " + summary.Tier + "\n")
	if summary.DateTitle != "" {
		txt.WriteString("- Date Idea: " + summary.DateTitle + "\n")
	}
	if summary.DateSpot != "" {
		txt.WriteString("- Preferred Spot: " + summary.DateSpot + "\n")
	}
	if summary.HasCustomIdea {
		txt.WriteString("- Custom Idea: Saved with your invitation\n")
	}
	if summary.FoodChoice != "" {
		txt.WriteString("- Food / Brunch: " + summary.FoodChoice + "\n")
	}
	if summary.DessertChoice != "" {
		txt.WriteString("- Sweet Treat: " + summary.DessertChoice + "\n")
	}
	if data.InterestsJoined != "" {
		txt.WriteString("- Shared Interests: " + data.InterestsJoined + "\n")
	}
	if summary.HasCustomInterest {
		txt.WriteString("- Extra Interests: Saved with your invitation\n")
	}
	if data.AvailabilityJoined != "" {
		txt.WriteString("- Availability: " + data.AvailabilityJoined + "\n")
	}
	if summary.HasTimingNote {
		txt.WriteString("- Timing Note: Saved with your invitation\n")
	}
	if summary.HasExtraContext {
		txt.WriteString("- Additional Context: Saved with your invitation\n")
	}
	txt.WriteString("\n- Alex Nielson")
	return subject, htmlBody, txt.String()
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

func (c *ResendClient) SendVisitorDateReceipt(ctx context.Context, toEmail string, summary SafeDateSummary) error {
	subject, htmlBody, textBody := BuildVisitorDateConfirmationEmail(summary)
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
