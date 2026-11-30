package handlers

import (
	"net/http"
	"time"

	"github.com/alexander-nielson/date-alex/content"
	"github.com/alexander-nielson/date-alex/internal/security"
	"github.com/alexander-nielson/date-alex/ui/components"
	"github.com/alexander-nielson/date-alex/ui/layouts"
)

// HomeHandler serves the landing profile page and health probe.
type HomeHandler struct {
	Profile          *content.Profile
	BaseURL          string
	TurnstileSiteKey string
	SigningSecret    []byte
	NowFn            func() time.Time
}

// ServeHome handles GET / and renders the profile landing page.
func (h *HomeHandler) ServeHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	now := time.Now()
	if h.NowFn != nil {
		now = h.NowFn()
	}
	formTS := security.SignFormTimestamp(now, h.SigningSecret)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	meta := layouts.PageMeta{
		Title:            "Alex Nielson — datealex.love",
		Description:      h.Profile.Hero.Subheadline,
		BaseURL:          h.BaseURL,
		TurnstileSiteKey: h.TurnstileSiteKey,
	}
	if err := components.HomePage(h.Profile, meta, formTS).Render(r.Context(), w); err != nil {
		http.Error(w, "failed to render page", http.StatusInternalServerError)
	}
}

// Healthz handles GET /healthz for Cloud Run probes and container smoke checks.
func Healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
