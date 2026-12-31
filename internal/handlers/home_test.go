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
}
