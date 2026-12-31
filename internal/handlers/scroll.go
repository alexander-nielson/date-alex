package handlers

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/starfederation/datastar-go/datastar"

	"github.com/alexander-nielson/date-alex/internal/security"
	"github.com/alexander-nielson/date-alex/internal/store"
	"github.com/alexander-nielson/date-alex/ui/components"
	"github.com/alexander-nielson/date-alex/ui/layouts"
)

const defaultStreamMaxDuration = 45 * time.Second

// ScrollHandler serves the private two-way Secret Scroll conversation routes.
type ScrollHandler struct {
	Store             store.ThreadStore
	Turnstile         security.TurnstileVerifier
	Notifier          ThreadNotifier
	SigningSecret     []byte
	BaseURL           string
	TurnstileSiteKey  string
	IsCloudEnv        bool
	StreamMaxDuration time.Duration
	NowFn             func() time.Time
}

func (h *ScrollHandler) streamMaxDuration() time.Duration {
	if h.StreamMaxDuration > 0 {
		return h.StreamMaxDuration
	}
	return defaultStreamMaxDuration
}

func (h *ScrollHandler) now() time.Time {
	if h.NowFn != nil {
		return h.NowFn()
	}
	return time.Now()
}

func (h *ScrollHandler) remoteIP(r *http.Request) string {
	if h.IsCloudEnv {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			return cfIP
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

// ViewScroll handles GET /scroll/{token}.
func (h *ScrollHandler) ViewScroll(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !store.IsValidThreadID(token) {
		http.NotFound(w, r)
		return
	}

	thread, err := h.Store.Get(r.Context(), token)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "unable to load scroll", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")

	adminToken := strings.TrimSpace(r.URL.Query().Get("admin"))
	isAdmin := security.VerifyAdminToken(token, adminToken, h.SigningSecret)

	scrollURL := fmt.Sprintf("%s/scroll/%s", strings.TrimRight(h.BaseURL, "/"), thread.ID)
	formTS := security.SignFormTimestamp(h.now(), h.SigningSecret)
	meta := layouts.PageMeta{
		Title:            "Private Secret Scroll — datealex.love",
		Description:      "Private two-way correspondence on datealex.love.",
		BaseURL:          h.BaseURL,
		NoIndex:          true,
		TurnstileSiteKey: h.TurnstileSiteKey,
	}

	if err := components.ScrollPage(thread, scrollURL, isAdmin, adminToken, formTS, meta).Render(r.Context(), w); err != nil {
		http.Error(w, "failed to render scroll", http.StatusInternalServerError)
	}
}

// HandleReply handles POST /scroll/{token}/reply for both visitors and HMAC-verified Alex.
func (h *ScrollHandler) HandleReply(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !store.IsValidThreadID(token) {
		http.NotFound(w, r)
		return
	}

	if err := r.ParseForm(); err != nil {
		patchErrorSSE(w, r, "scroll-reply-error", "Could not read your reply. Please try again.")
		return
	}

	adminToken := strings.TrimSpace(r.FormValue("admin"))
	isAdmin := security.VerifyAdminToken(token, adminToken, h.SigningSecret)

	author := "visitor"
	if isAdmin {
		author = "alex"
	} else {
		if err := security.CheckHoneypot(r.FormValue("website_url")); err != nil {
			patchErrorSSE(w, r, "scroll-reply-error", err.Error())
			return
		}
		if err := security.VerifyFormTimestamp(r.FormValue("form_ts"), h.now(), h.SigningSecret); err != nil {
			patchErrorSSE(w, r, "scroll-reply-error", err.Error())
			return
		}
		if h.Turnstile != nil {
			if err := h.Turnstile.Verify(r.Context(), r.FormValue("cf-turnstile-response"), h.remoteIP(r)); err != nil {
				patchErrorSSE(w, r, "scroll-reply-error", err.Error())
				return
			}
		}
	}

	body, err := validateBody(r.FormValue("body"), "reply")
	if err != nil {
		patchErrorSSE(w, r, "scroll-reply-error", err.Error())
		return
	}

	note := store.Note{
		Author: author,
		Body:   body,
		SentAt: h.now().UTC(),
	}
	updated, err := h.Store.AppendMessage(r.Context(), token, note)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		patchErrorSSE(w, r, "scroll-reply-error", "Could not save your reply right now.")
		return
	}

	if author == "visitor" && h.Notifier != nil {
		h.Notifier.NotifyScrollReply(updated, note)
	}

	sse := datastar.NewSSE(w, r)
	_ = sse.PatchElementTempl(components.FormErrorBanner("scroll-reply-error", ""))
	_ = sse.PatchElementTempl(components.ScrollMessagesList(updated.Messages))
	_ = sse.MarshalAndPatchSignals(map[string]any{"scrollReplyBody": ""})
}

// StreamScroll handles GET /scroll/{token}/stream to push realtime message updates over SSE.
func (h *ScrollHandler) StreamScroll(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !store.IsValidThreadID(token) {
		http.NotFound(w, r)
		return
	}

	if _, err := h.Store.Get(r.Context(), token); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "unable to load scroll", http.StatusInternalServerError)
		return
	}

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("X-Accel-Buffering", "no")

	lastCount := -1
	if rawID := strings.TrimSpace(r.Header.Get("Last-Event-ID")); rawID != "" {
		if n, err := strconv.Atoi(rawID); err == nil && n >= 0 {
			lastCount = n
		}
	} else if rawCount := strings.TrimSpace(r.URL.Query().Get("count")); rawCount != "" {
		if n, err := strconv.Atoi(rawCount); err == nil && n >= 0 {
			lastCount = n
		}
	}

	streamCtx, cancel := context.WithTimeout(r.Context(), h.streamMaxDuration())
	defer cancel()

	updates, err := h.Store.Watch(streamCtx, token)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "unable to stream scroll", http.StatusInternalServerError)
		return
	}

	sse := datastar.NewSSE(w, r)
	for {
		select {
		case <-streamCtx.Done():
			return
		case t, ok := <-updates:
			if !ok {
				return
			}
			if t != nil && len(t.Messages) != lastCount {
				lastCount = len(t.Messages)
				if err := sse.PatchElementTempl(
					components.ScrollMessagesList(t.Messages),
					datastar.WithPatchElementsEventID(strconv.Itoa(lastCount)),
				); err != nil {
					return
				}
			}
		}
	}
}

// HandleUpgrade handles POST /scroll/{token}/upgrade to share a visitor's phone number.
func (h *ScrollHandler) HandleUpgrade(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !store.IsValidThreadID(token) {
		http.NotFound(w, r)
		return
	}

	if err := r.ParseForm(); err != nil {
		patchErrorSSE(w, r, "scroll-upgrade-error", "Could not read your phone number. Please try again.")
		return
	}

	if err := security.CheckHoneypot(r.FormValue("website_url")); err != nil {
		patchErrorSSE(w, r, "scroll-upgrade-error", err.Error())
		return
	}
	if err := security.VerifyFormTimestamp(r.FormValue("form_ts"), h.now(), h.SigningSecret); err != nil {
		patchErrorSSE(w, r, "scroll-upgrade-error", err.Error())
		return
	}
	if h.Turnstile != nil {
		if err := h.Turnstile.Verify(r.Context(), r.FormValue("cf-turnstile-response"), h.remoteIP(r)); err != nil {
			patchErrorSSE(w, r, "scroll-upgrade-error", err.Error())
			return
		}
	}

	phone, err := NormalizePhone(r.FormValue("phone"))
	if err != nil {
		patchErrorSSE(w, r, "scroll-upgrade-error", err.Error())
		return
	}

	updated, err := h.Store.UpgradeToSMS(r.Context(), token, phone)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		patchErrorSSE(w, r, "scroll-upgrade-error", "Could not share your number right now. Please try again.")
		return
	}

	if h.Notifier != nil {
		h.Notifier.NotifyPhoneUpgrade(updated)
	}

	sse := datastar.NewSSE(w, r)
	_ = sse.PatchElementTempl(components.ScrollUpgradeCard(updated.ID, true, "", h.TurnstileSiteKey))
}
