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
		profile.PositiveQualities[0].Title,
		profile.HobbiesAndFun[0],
		profile.LifePhilosophy.Pillars[0],
		profile.DesiredPartnerTraits[0],
		profile.CuratedDates[0].Title,
		"Press Wax Seal & Dispatch Raven",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / response missing %q", want)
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
}
