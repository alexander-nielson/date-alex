package handlers

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexander-nielson/date-alex/content"
)

func TestHomeAndHealthz(t *testing.T) {
	t.Setenv("ALEX_PHONE_NUMBER", "+15550199999")

	profile := content.MustLoad()
	h := &HomeHandler{
		Profile:       profile,
		BaseURL:       "http://localhost:8080",
		SigningSecret: []byte("0123456789abcdef0123456789abcdef"),
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHome(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	raw := rec.Body.String()
	if strings.Contains(raw, "+15550199999") {
		t.Fatal("GET / leaked ALEX_PHONE_NUMBER")
	}

	body := html.UnescapeString(raw)
	for _, want := range []string{
		profile.Hero.Headline,
		profile.Vitals[0].Value,
		profile.PositiveQualities[0].Title,
		profile.Gallery[0].Title,
		profile.Epigraph.Author,
		profile.LifePhilosophy.Pillars[0],
		profile.DesiredPartnerTraits[0],
		profile.FirstDates[0].Title,
		profile.CozyHomeDates[0].Title,
		profile.CurrentlyInto.Icebreakers[0],
		"Send a Note or Leave a Love Poem",
		"Bonus points if you send me a lock of your hair.",
		"Press Wax Seal & Dispatch Raven",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / response missing %q", want)
		}
	}
	if strings.Contains(body, `id="quick-message"`) {
		t.Error("GET / should not render duplicate quick-message section")
	}
	if !strings.Contains(body, "/static/styles.css?v=") || !strings.Contains(body, "/static/main.js?v=") {
		t.Error("GET / should reference cache-busted asset URLs")
	}
	for _, want := range []string{`/static/favicon.svg?v=`, `/favicon.ico`, `/apple-touch-icon.png`} {
		if !strings.Contains(raw, want) {
			t.Errorf("GET / missing favicon link %q", want)
		}
	}
	if strings.Contains(raw, "onerror=") {
		t.Error("GET / should not contain inline onerror event handlers (CSP)")
	}
	if profile.Gallery[0].Title != "A Quick Hello" {
		t.Errorf("gallery[0] = %q, want A Quick Hello", profile.Gallery[0].Title)
	}
	if !strings.Contains(raw, profile.Hero.PortraitURL) || !strings.Contains(raw, "gallery/v2/gallery-pondering-orb.webp") {
		t.Error("GET / should render hero portrait and updated v2 gallery image URLs")
	}
	if !strings.Contains(raw, profile.Hero.IntroVideoURL) || !strings.Contains(raw, "poster=") {
		t.Error("GET / should render intro video URL and poster thumbnail")
	}
	if strings.Index(body, profile.Epigraph.Author) >= strings.Index(body, "A Few Things You Should Know") {
		t.Error("GET / should render epigraph before Positive Qualities section")
	}
	for _, want := range []string{"THE FOOL", "THE MAGICIAN", "XVIII", "THE MOON", "THE STAR"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / missing Major Arcana tarot label %q", want)
		}
	}
	for _, want := range []string{`id="date-builder-card" class="seal-editor-wrap scroll-shell"`, "date-raven-body-obs", "poem-raven-body-obs"} {
		if !strings.Contains(raw, want) {
			t.Errorf("GET / missing scroll/raven animation marker %q", want)
		}
	}
	if !strings.Contains(raw, `<meta name="robots" content="noindex, nofollow"`) || !strings.Contains(raw, `<meta name="robots" content="noai, noimageai"`) {
		t.Error("GET / missing noindex/noai robots meta tags")
	}
	for _, want := range []string{
		`viewport-fit=cover`,
		`<meta name="theme-color" content="#0d0b11"`,
		`<meta name="format-detection" content="telephone=no"`,
		`aria-label="Quick navigation"`,
		`inputmode="tel"`,
		`name="extra_context"`,
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("GET / missing mobile enhancement %q", want)
		}
	}

	// Unknown path should 404
	req404 := httptest.NewRequest(http.MethodGet, "/missing-page", nil)
	rec404 := httptest.NewRecorder()
	h.ServeHome(rec404, req404)
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("GET /missing-page status = %d, want 404", rec404.Code)
	}

	// Health check
	reqHealth := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recHealth := httptest.NewRecorder()
	Healthz(recHealth, reqHealth)
	if recHealth.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", recHealth.Code)
	}
	if !strings.Contains(recHealth.Body.String(), `"ok"`) {
		t.Fatalf("GET /healthz body = %q, want ok json", recHealth.Body.String())
	}

	// robots.txt blocks indexing and AI crawlers
	reqRobots := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
	recRobots := httptest.NewRecorder()
	RobotsTxt(recRobots, reqRobots)
	if recRobots.Code != http.StatusOK {
		t.Fatalf("GET /robots.txt status = %d, want 200", recRobots.Code)
	}
	if ct := recRobots.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Errorf("robots.txt Content-Type = %q, want text/plain", ct)
	}
	robotsBody := recRobots.Body.String()
	for _, want := range []string{"Disallow: /", "GPTBot", "ClaudeBot", "Google-Extended", "Content-Signal: ai-train=no"} {
		if !strings.Contains(robotsBody, want) {
			t.Errorf("robots.txt missing %q", want)
		}
	}

	// llms.txt / ai.txt opt out of AI agent indexing and training
	reqAI := httptest.NewRequest(http.MethodGet, "/llms.txt", nil)
	recAI := httptest.NewRecorder()
	AIAgentsTxt(recAI, reqAI)
	if recAI.Code != http.StatusOK {
		t.Fatalf("GET /llms.txt status = %d, want 200", recAI.Code)
	}
	if ct := recAI.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Errorf("llms.txt Content-Type = %q, want text/plain", ct)
	}
	aiBody := recAI.Body.String()
	for _, want := range []string{"Disallow: /", "ai-train=no"} {
		if !strings.Contains(aiBody, want) {
			t.Errorf("llms.txt missing %q", want)
		}
	}
}
