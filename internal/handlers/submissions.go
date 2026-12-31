package handlers

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/starfederation/datastar-go/datastar"

	"github.com/alexander-nielson/date-alex/content"
	"github.com/alexander-nielson/date-alex/internal/security"
	"github.com/alexander-nielson/date-alex/internal/store"
	"github.com/alexander-nielson/date-alex/ui/components"
)

// ThreadNotifier dispatches asynchronous alerts without blocking SSE handlers.
type ThreadNotifier interface {
	NotifyNewThread(t *store.Thread)
	NotifyScrollReply(t *store.Thread, note store.Note)
	NotifyPhoneUpgrade(t *store.Thread)
}

// SubmissionHandler handles Datastar SSE form submissions (/submit/*).
type SubmissionHandler struct {
	Profile          *content.Profile
	Store            store.ThreadStore
	Turnstile        security.TurnstileVerifier
	Notifier         ThreadNotifier
	SigningSecret    []byte
	BaseURL          string
	IsCloudEnv       bool
	IPDailyLimit     int
	GlobalDailyLimit int
	NowFn            func() time.Time
}

func (h *SubmissionHandler) consumeDailyQuota(r *http.Request) (string, bool) {
	if h.IPDailyLimit <= 0 && h.GlobalDailyLimit <= 0 {
		return "", true
	}
	day := h.now().UTC().Format("2006-01-02")
	ipKey := security.HashDailyIPKey(day, h.remoteIP(r), h.SigningSecret)
	globalKey := "global_" + day

	err := h.Store.ConsumeDailyQuota(r.Context(), ipKey, h.IPDailyLimit, globalKey, h.GlobalDailyLimit)
	if err == nil {
		return "", true
	}
	if errors.Is(err, store.ErrIPDailyQuotaExceeded) {
		return fmt.Sprintf("You've already sent %d notes or date invitations today - please come back tomorrow, or continue chatting on your Secret Scroll link! Text me at 801-556-2452 if you are experiencing technical issues. ", h.IPDailyLimit), false
	}
	if errors.Is(err, store.ErrGlobalDailyQuotaExceeded) {
		return "Alex's raven is resting after a busy day - please try again tomorrow!", false
	}
	return "Temporary issue checking submission limits. Please try again.", false
}

func (h *SubmissionHandler) now() time.Time {
	if h.NowFn != nil {
		return h.NowFn()
	}
	return time.Now()
}

func (h *SubmissionHandler) remoteIP(r *http.Request) string {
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

func (h *SubmissionHandler) verifyAntiAbuse(r *http.Request) error {
	if err := security.CheckHoneypot(r.FormValue("website_url")); err != nil {
		return err
	}
	if err := security.VerifyFormTimestamp(r.FormValue("form_ts"), h.now(), h.SigningSecret); err != nil {
		return err
	}
	if h.Turnstile != nil {
		if err := h.Turnstile.Verify(r.Context(), r.FormValue("cf-turnstile-response"), h.remoteIP(r)); err != nil {
			return err
		}
	}
	return nil
}

const scrollCookieName = "da_scrolls"

func (h *SubmissionHandler) recentScrollURLs(r *http.Request) []string {
	c, err := r.Cookie(scrollCookieName)
	if err != nil || c == nil {
		return nil
	}
	ids := security.VerifyScrollCookie(c.Value, h.SigningSecret)
	if len(ids) == 0 {
		return nil
	}
	base := strings.TrimRight(h.BaseURL, "/")
	var urls []string
	// Return newest first so the most recent scroll sits at the top.
	for i := len(ids) - 1; i >= 0; i-- {
		if store.IsValidThreadID(ids[i]) {
			urls = append(urls, fmt.Sprintf("%s/scroll/%s", base, ids[i]))
		}
	}
	return urls
}

func (h *SubmissionHandler) rememberScrollCookie(w http.ResponseWriter, r *http.Request, threadID string) {
	if !store.IsValidThreadID(threadID) {
		return
	}
	var ids []string
	if c, err := r.Cookie(scrollCookieName); err == nil && c != nil {
		ids = security.VerifyScrollCookie(c.Value, h.SigningSecret)
	}
	ids = append(ids, threadID)
	signed := security.SignScrollCookie(ids, h.SigningSecret)
	if signed == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     scrollCookieName,
		Value:    signed,
		Path:     "/",
		MaxAge:   30 * 24 * 3600,
		HttpOnly: true,
		Secure:   h.IsCloudEnv,
		SameSite: http.SameSiteLaxMode,
	})
}

func patchErrorSSE(w http.ResponseWriter, r *http.Request, errSlotID, msg string) {
	sse := datastar.NewSSE(w, r)
	_ = sse.PatchElementTempl(components.FormErrorBanner(errSlotID, msg))
}

func patchErrorWithScrollsSSE(w http.ResponseWriter, r *http.Request, errSlotID, msg string, scrollURLs []string) {
	sse := datastar.NewSSE(w, r)
	_ = sse.PatchElementTempl(components.FormErrorBannerWithScrolls(errSlotID, msg, scrollURLs))
}

// HandlePoem handles POST /submit/poem.
func (h *SubmissionHandler) HandlePoem(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		patchErrorSSE(w, r, "poem-form-error", "Could not read your form submission. Please try again.")
		return
	}
	if err := h.verifyAntiAbuse(r); err != nil {
		patchErrorSSE(w, r, "poem-form-error", err.Error())
		return
	}

	body, err := validateBody(r.FormValue("body"), "poem or note")
	if err != nil {
		patchErrorSSE(w, r, "poem-form-error", err.Error())
		return
	}

	method, phone, email, err := ParseReplyMethod(r.FormValue("reply_method"), r.FormValue("phone"), r.FormValue("email"))
	if err != nil {
		patchErrorSSE(w, r, "poem-form-error", err.Error())
		return
	}

	senderName := ""
	socialURL := ""
	if strings.ToLower(strings.TrimSpace(r.FormValue("anonymous"))) != "true" {
		senderName = truncateClean(r.FormValue("sender_name"), MaxNameLen)
		socialURL, err = ValidateSocialURL(r.FormValue("social_url"))
		if err != nil {
			patchErrorSSE(w, r, "poem-form-error", err.Error())
			return
		}
	}

	id, err := store.NewThreadID()
	if err != nil {
		patchErrorSSE(w, r, "poem-form-error", "Temporary issue sealing your scroll. Please try again.")
		return
	}

	now := h.now().UTC()
	thread := &store.Thread{
		ID:          id,
		Type:        store.ThreadPoem,
		CreatedAt:   now,
		UpdatedAt:   now,
		SenderName:  senderName,
		ReplyMethod: method,
		Phone:       phone,
		Email:       email,
		SocialURL:   socialURL,
		Messages: []store.Note{
			{Author: "visitor", Body: body, SentAt: now},
		},
	}

	if msg, ok := h.consumeDailyQuota(r); !ok {
		patchErrorWithScrollsSSE(w, r, "poem-form-error", msg, h.recentScrollURLs(r))
		return
	}

	if err := h.Store.Create(r.Context(), thread); err != nil {
		patchErrorSSE(w, r, "poem-form-error", "Could not save your parchment right now. Please try again.")
		return
	}

	if h.Notifier != nil {
		h.Notifier.NotifyNewThread(thread)
	}

	scrollURL := ""
	if method == store.ReplyScroll {
		scrollURL = fmt.Sprintf("%s/scroll/%s", strings.TrimRight(h.BaseURL, "/"), thread.ID)
		h.rememberScrollCookie(w, r, thread.ID)
	}

	sse := datastar.NewSSE(w, r)
	_ = sse.PatchElementTempl(components.FormErrorBanner("poem-form-error", ""))
	_ = sse.PatchElementTempl(components.SubmissionConfirmation("poem-confirmation-slot", string(thread.Type), string(method), scrollURL, true))
	_ = sse.MarshalAndPatchSignals(map[string]any{"poemState": "sealed"})
}

// HandleDate handles POST /submit/date.
func (h *SubmissionHandler) HandleDate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		patchErrorSSE(w, r, "date-form-error", "Could not read your form submission. Please try again.")
		return
	}
	if err := h.verifyAntiAbuse(r); err != nil {
		patchErrorSSE(w, r, "date-form-error", err.Error())
		return
	}

	senderName := truncateClean(r.FormValue("sender_name"), MaxNameLen)
	dateChoice := strings.TrimSpace(r.FormValue("date_choice"))
	if dateChoice == "" || !h.Profile.HasCuratedDate(dateChoice) {
		patchErrorSSE(w, r, "date-form-error", "Please select a date vibe.")
		return
	}
	dateTier := "first_date"
	if h.Profile.IsCozyDate(dateChoice) {
		dateTier = "cozy_home"
	}
	dateSpot := ""
	if subOpts := h.Profile.DateSubOptions(dateChoice); len(subOpts) > 0 {
		dateSpot = truncateClean(r.FormValue("date_spot"), 120)
		if dateSpot == "" {
			patchErrorSSE(w, r, "date-form-error", "Please pick which trail or park you prefer (or pitch your own spot).")
			return
		}
		if strings.EqualFold(dateSpot, "Pitch your own spot") {
			customSpot := truncateClean(r.FormValue("custom_date_spot"), 120)
			if customSpot == "" {
				patchErrorSSE(w, r, "date-form-error", "Tell me which trail or park you have in mind!")
				return
			}
			dateSpot = "Custom: " + customSpot
		}
	}
	customIdea := truncateClean(r.FormValue("custom_idea"), MaxCustomIdeaLen)
	if (dateChoice == "custom" || dateChoice == "cozy-custom") && customIdea == "" {
		patchErrorSSE(w, r, "date-form-error", "Tell me a bit about your custom date idea!")
		return
	}

	socialURL, err := ValidateSocialURL(r.FormValue("social_url"))
	if err != nil {
		patchErrorSSE(w, r, "date-form-error", err.Error())
		return
	}

	method, phone, email, err := ParseReplyMethod(r.FormValue("reply_method"), r.FormValue("phone"), r.FormValue("email"))
	if err != nil {
		patchErrorSSE(w, r, "date-form-error", err.Error())
		return
	}

	rawFood := truncateClean(r.FormValue("food_choice"), 120)
	customFood := truncateClean(r.FormValue("custom_food"), 120)
	switch dateChoice {
	case "dinner-date":
		if rawFood == "" {
			patchErrorSSE(w, r, "date-form-error", "Please choose a specific Dinner / Lunch spot below (or pitch your own idea).")
			return
		}
		if strings.EqualFold(rawFood, "Pitch your own idea") {
			if customFood == "" {
				patchErrorSSE(w, r, "date-form-error", "Please tell me which dinner spot you have in mind!")
				return
			}
		} else if !h.Profile.HasDinnerSpot(rawFood) {
			patchErrorSSE(w, r, "date-form-error", "Please select one of the Dinner / Lunch restaurants below (or pitch your own idea).")
			return
		}
	case "brunch-date":
		if rawFood == "" {
			patchErrorSSE(w, r, "date-form-error", "Please choose a specific Breakfast / Brunch spot below (or pitch your own idea).")
			return
		}
		if strings.EqualFold(rawFood, "Pitch your own idea") {
			if customFood == "" {
				patchErrorSSE(w, r, "date-form-error", "Please tell me which brunch spot you have in mind!")
				return
			}
		} else if !h.Profile.HasBrunchSpot(rawFood) {
			patchErrorSSE(w, r, "date-form-error", "Please select one of the Breakfast / Brunch spots below (or pitch your own idea).")
			return
		}
	}

	foodChoice := rawFood
	if strings.EqualFold(foodChoice, "Pitch your own idea") {
		if customFood != "" {
			foodChoice = "Custom: " + customFood
		}
	}
	dessertChoice := truncateClean(r.FormValue("dessert_choice"), 120)
	if strings.EqualFold(dessertChoice, "Pitch your own idea") {
		if cd := truncateClean(r.FormValue("custom_dessert"), 120); cd != "" {
			dessertChoice = "Custom: " + cd
		}
	}

	interests := cleanSlice(r.Form["interests"], 20, 60)
	for _, field := range []string{"other_interest_1", "other_interest_2", "other_interest_3"} {
		if extra := truncateClean(r.FormValue(field), 60); extra != "" {
			interests = append(interests, extra)
		}
	}
	if legacyExtra := truncateClean(r.FormValue("custom_interest"), 60); legacyExtra != "" {
		interests = append(interests, legacyExtra)
	}
	availability := cleanSlice(r.Form["availability"], 10, 60)
	preferredDay := truncateClean(r.FormValue("preferred_day"), MaxPrefDayLen)
	extraContext := truncateClean(r.FormValue("extra_context"), MaxCustomIdeaLen)

	tierLabel := "First Date (Out in SLC)"
	if dateTier == "cozy_home" {
		tierLabel = "Cozy At-Home Date (After We've Met)"
	}
	summaryLines := []string{
		"Tier: " + tierLabel,
		"Date idea: " + h.Profile.CuratedDateTitle(dateChoice),
	}
	if dateSpot != "" {
		summaryLines = append(summaryLines, "Spot: "+dateSpot)
	}
	if customIdea != "" {
		summaryLines = append(summaryLines, "Pitch: "+customIdea)
	}
	if foodChoice != "" {
		summaryLines = append(summaryLines, "Food / Brunch: "+foodChoice)
	}
	if dessertChoice != "" {
		summaryLines = append(summaryLines, "Sweet Treat: "+dessertChoice)
	}
	if len(interests) > 0 {
		summaryLines = append(summaryLines, "Interests: "+strings.Join(interests, ", "))
	}
	if len(availability) > 0 {
		summaryLines = append(summaryLines, "Availability: "+strings.Join(availability, ", "))
	}
	if preferredDay != "" {
		summaryLines = append(summaryLines, "Timing note: "+preferredDay)
	}
	if extraContext != "" {
		summaryLines = append(summaryLines, "Additional context: "+extraContext)
	}

	id, err := store.NewThreadID()
	if err != nil {
		patchErrorSSE(w, r, "date-form-error", "Temporary issue sending your invitation. Please try again.")
		return
	}

	now := h.now().UTC()
	thread := &store.Thread{
		ID:            id,
		Type:          store.ThreadDateRequest,
		CreatedAt:     now,
		UpdatedAt:     now,
		SenderName:    senderName,
		ReplyMethod:   method,
		Phone:         phone,
		Email:         email,
		SocialURL:     socialURL,
		Interests:     interests,
		DateTier:      dateTier,
		DateChoice:    dateChoice,
		DateSpot:      dateSpot,
		CustomIdea:    customIdea,
		FoodChoice:    foodChoice,
		DessertChoice: dessertChoice,
		Availability:  availability,
		PreferredDay:  preferredDay,
		ExtraContext:  extraContext,
		Messages: []store.Note{
			{Author: "visitor", Body: strings.Join(summaryLines, "\n"), SentAt: now},
		},
	}

	if msg, ok := h.consumeDailyQuota(r); !ok {
		patchErrorWithScrollsSSE(w, r, "date-form-error", msg, h.recentScrollURLs(r))
		return
	}

	if err := h.Store.Create(r.Context(), thread); err != nil {
		patchErrorSSE(w, r, "date-form-error", "Could not save your date invitation right now. Please try again.")
		return
	}

	if h.Notifier != nil {
		h.Notifier.NotifyNewThread(thread)
	}

	scrollURL := ""
	if method == store.ReplyScroll {
		scrollURL = fmt.Sprintf("%s/scroll/%s", strings.TrimRight(h.BaseURL, "/"), thread.ID)
		h.rememberScrollCookie(w, r, thread.ID)
	}

	sse := datastar.NewSSE(w, r)
	_ = sse.PatchElementTempl(components.FormErrorBanner("date-form-error", ""))
	_ = sse.PatchElementTempl(components.SubmissionConfirmation("date-confirmation-slot", string(thread.Type), string(method), scrollURL, true))
	_ = sse.MarshalAndPatchSignals(map[string]any{"dateState": "sealed"})
}

// HandleMessage handles POST /submit/message.
func (h *SubmissionHandler) HandleMessage(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		patchErrorSSE(w, r, "message-form-error", "Could not read your form submission. Please try again.")
		return
	}
	if err := h.verifyAntiAbuse(r); err != nil {
		patchErrorSSE(w, r, "message-form-error", err.Error())
		return
	}

	body, err := validateBody(r.FormValue("body"), "message")
	if err != nil {
		patchErrorSSE(w, r, "message-form-error", err.Error())
		return
	}

	socialURL, err := ValidateSocialURL(r.FormValue("social_url"))
	if err != nil {
		patchErrorSSE(w, r, "message-form-error", err.Error())
		return
	}

	method, phone, email, err := ParseReplyMethod(r.FormValue("reply_method"), r.FormValue("phone"), r.FormValue("email"))
	if err != nil {
		patchErrorSSE(w, r, "message-form-error", err.Error())
		return
	}

	id, err := store.NewThreadID()
	if err != nil {
		patchErrorSSE(w, r, "message-form-error", "Temporary issue sending your note. Please try again.")
		return
	}

	now := h.now().UTC()
	thread := &store.Thread{
		ID:          id,
		Type:        store.ThreadMessage,
		CreatedAt:   now,
		UpdatedAt:   now,
		SenderName:  truncateClean(r.FormValue("sender_name"), MaxNameLen),
		ReplyMethod: method,
		Phone:       phone,
		Email:       email,
		SocialURL:   socialURL,
		Messages: []store.Note{
			{Author: "visitor", Body: body, SentAt: now},
		},
	}

	if msg, ok := h.consumeDailyQuota(r); !ok {
		patchErrorWithScrollsSSE(w, r, "message-form-error", msg, h.recentScrollURLs(r))
		return
	}

	if err := h.Store.Create(r.Context(), thread); err != nil {
		patchErrorSSE(w, r, "message-form-error", "Could not save your note right now. Please try again.")
		return
	}

	if h.Notifier != nil {
		h.Notifier.NotifyNewThread(thread)
	}

	scrollURL := ""
	if method == store.ReplyScroll {
		scrollURL = fmt.Sprintf("%s/scroll/%s", strings.TrimRight(h.BaseURL, "/"), thread.ID)
		h.rememberScrollCookie(w, r, thread.ID)
	}

	sse := datastar.NewSSE(w, r)
	_ = sse.PatchElementTempl(components.SubmissionConfirmation("message-builder-card", string(thread.Type), string(method), scrollURL, false))
}

func cleanSlice(vals []string, maxItems, maxItemLen int) []string {
	var out []string
	seen := make(map[string]struct{})
	for _, v := range vals {
		cleaned := truncateClean(v, maxItemLen)
		if cleaned == "" {
			continue
		}
		if _, exists := seen[cleaned]; exists {
			continue
		}
		seen[cleaned] = struct{}{}
		out = append(out, cleaned)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}
