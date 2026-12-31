package handlers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/alexander-nielson/date-alex/content"
	"github.com/alexander-nielson/date-alex/internal/security"
	"github.com/alexander-nielson/date-alex/internal/store"
)

type spyNotifier struct {
	created  []*store.Thread
	replies  []store.Note
	upgrades []*store.Thread
}

func (s *spyNotifier) NotifyNewThread(t *store.Thread) { s.created = append(s.created, t) }
func (s *spyNotifier) NotifyScrollReply(_ *store.Thread, n store.Note) {
	s.replies = append(s.replies, n)
}
func (s *spyNotifier) NotifyPhoneUpgrade(t *store.Thread) { s.upgrades = append(s.upgrades, t) }

func newTestRig(t *testing.T) (*SubmissionHandler, *ScrollHandler, *store.MemoryStore, *spyNotifier, []byte, time.Time) {
	t.Helper()
	t.Setenv("ALEX_PHONE_NUMBER", "+15550199999")

	secret := []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	baseNow := time.Unix(1750000000, 0).UTC()
	mem := store.NewMemoryStore()
	spy := &spyNotifier{}
	profile := content.MustLoad()

	sub := &SubmissionHandler{
		Profile:       profile,
		Store:         mem,
		Turnstile:     security.NoopTurnstileVerifier{},
		Notifier:      spy,
		SigningSecret: secret,
		BaseURL:       "https://datealex.love",
		NowFn:         func() time.Time { return baseNow.Add(10 * time.Second) },
	}
	scr := &ScrollHandler{
		Store:         mem,
		Turnstile:     security.NoopTurnstileVerifier{},
		Notifier:      spy,
		SigningSecret: secret,
		BaseURL:       "https://datealex.love",
		NowFn:         func() time.Time { return baseNow.Add(15 * time.Second) },
	}
	return sub, scr, mem, spy, secret, baseNow
}

func TestSubmissionsSMS_Email_Scroll_AndAntiAbuse(t *testing.T) {
	sub, scr, mem, spy, secret, baseNow := newTestRig(t)
	validTS := security.SignFormTimestamp(baseNow, secret)

	t.Run("poem scroll submission seals and yields private scroll link without PII", func(t *testing.T) {
		form := url.Values{
			"form_ts":      {validTS},
			"anonymous":    {"true"},
			"sender_name":  {"ShouldBeCleared"},
			"social_url":   {"https://instagram.com/should-be-cleared"},
			"body":         {"Midnight candles on obsidian stone."},
			"reply_method": {"scroll"},
		}
		req := httptest.NewRequest(http.MethodPost, "/submit/poem", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		sub.HandlePoem(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		sseBody := rec.Body.String()
		if !strings.Contains(sseBody, `"poemState":"sealed"`) {
			t.Fatalf("expected poemState sealed signal patch, got:\n%s", sseBody)
		}
		if !strings.Contains(sseBody, "https://datealex.love/scroll/") {
			t.Fatalf("expected scroll URL in confirmation, got:\n%s", sseBody)
		}
		if strings.Contains(sseBody, "+15550199999") {
			t.Fatal("leaked ALEX_PHONE_NUMBER in SSE response")
		}
		if len(spy.created) != 1 || spy.created[0].SenderName != "" || spy.created[0].SocialURL != "" {
			t.Fatalf("expected anonymous poem thread without sender_name or social_url, got %+v", spy.created)
		}

		// Signed poem/note rejects invalid social_url and saves valid https:// social_url
		badPoemForm := url.Values{
			"form_ts":      {validTS},
			"anonymous":    {"false"},
			"sender_name":  {"Sora"},
			"social_url":   {"http://insecure.example.com"},
			"body":         {"A quick note with an insecure link."},
			"reply_method": {"scroll"},
		}
		reqBadPoem := httptest.NewRequest(http.MethodPost, "/submit/poem", strings.NewReader(badPoemForm.Encode()))
		reqBadPoem.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recBadPoem := httptest.NewRecorder()
		sub.HandlePoem(recBadPoem, reqBadPoem)
		if !strings.Contains(recBadPoem.Body.String(), "https://") {
			t.Fatalf("expected https:// validation error for poem social_url, got:\n%s", recBadPoem.Body.String())
		}

		signedPoemForm := url.Values{
			"form_ts":      {validTS},
			"anonymous":    {"false"},
			"sender_name":  {"Sora"},
			"social_url":   {"https://instagram.com/sora"},
			"body":         {"A quick note and a little poem."},
			"reply_method": {"scroll"},
		}
		reqSignedPoem := httptest.NewRequest(http.MethodPost, "/submit/poem", strings.NewReader(signedPoemForm.Encode()))
		reqSignedPoem.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recSignedPoem := httptest.NewRecorder()
		sub.HandlePoem(recSignedPoem, reqSignedPoem)
		if recSignedPoem.Code != http.StatusOK || !strings.Contains(recSignedPoem.Body.String(), `"poemState":"sealed"`) {
			t.Fatalf("expected signed poem scroll submission to seal, got status=%d body=%s", recSignedPoem.Code, recSignedPoem.Body.String())
		}
		if got := spy.created[len(spy.created)-1].SocialURL; got != "https://instagram.com/sora" {
			t.Fatalf("signed poem SocialURL = %q, want https://instagram.com/sora", got)
		}

		// Extract token and verify GET /scroll/{token}
		re := regexp.MustCompile(`https://datealex\.love/scroll/([A-Za-z0-9_-]{22})`)
		m := re.FindStringSubmatch(sseBody)
		if len(m) != 2 {
			t.Fatalf("could not extract scroll token from SSE body:\n%s", sseBody)
		}
		token := m[1]

		getReq := httptest.NewRequest(http.MethodGet, "/scroll/"+token, nil)
		getReq.SetPathValue("token", token)
		getRec := httptest.NewRecorder()
		scr.ViewScroll(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET /scroll status = %d, want 200", getRec.Code)
		}
		if cc := getRec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Errorf("Cache-Control = %q, want no-store", cc)
		}
		if robots := getRec.Header().Get("X-Robots-Tag"); robots != "noindex, nofollow" {
			t.Errorf("X-Robots-Tag = %q, want noindex, nofollow", robots)
		}
		if !strings.Contains(getRec.Body.String(), `name="robots" content="noindex, nofollow"`) {
			t.Errorf("missing robots meta tag")
		}
		if strings.Contains(getRec.Body.String(), "+15550199999") {
			t.Fatal("leaked ALEX_PHONE_NUMBER in /scroll view")
		}
	})

	t.Run("date request sms normalizes phone and rejects invalid social_url", func(t *testing.T) {
		badForm := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Elena"},
			"date_choice":  {"tea-grotto-tarot"},
			"social_url":   {"http://insecure.example.com"},
			"reply_method": {"sms"},
			"phone":        {"(415) 555-0133"},
		}
		reqBad := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(badForm.Encode()))
		reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recBad := httptest.NewRecorder()
		sub.HandleDate(recBad, reqBad)
		if !strings.Contains(recBad.Body.String(), "https://") {
			t.Fatalf("expected https:// validation error, got:\n%s", recBad.Body.String())
		}

		longInterest := strings.Repeat("x", 90)
		goodForm := url.Values{
			"form_ts":          {validTS},
			"sender_name":      {"Elena"},
			"date_choice":      {"cozy-custom"},
			"custom_idea":      {"Midnight tea & tarot walk"},
			"food_choice":      {"Ethiopian (Mahider)"},
			"dessert_choice":   {"Monkeywrench"},
			"interests":        {"Witchcraft & Rituals", "Mysticism"},
			"other_interest_1": {"Tarot deck collecting"},
			"other_interest_2": {longInterest},
			"other_interest_3": {"Pressed flowers"},
			"availability":     {"Saturday Afternoon"},
			"social_url":       {"https://instagram.com/elena"},
			"reply_method":     {"sms"},
			"phone":            {"(415) 555-0133"},
		}
		reqGood := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(goodForm.Encode()))
		reqGood.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recGood := httptest.NewRecorder()
		sub.HandleDate(recGood, reqGood)

		sse := recGood.Body.String()
		if !strings.Contains(sse, "Your date invitation is on its way to Alex") {
			t.Fatalf("expected date confirmation, got:\n%s", sse)
		}
		if !strings.Contains(sse, `id="date-confirmation-slot"`) || !strings.Contains(sse, `"dateState":"sealed"`) {
			t.Fatalf("expected date confirmation slot and dateState sealed signal, got:\n%s", sse)
		}
		if strings.Contains(sse, "+14155550133") || strings.Contains(sse, "+15550199999") {
			t.Fatal("phone number leaked in visitor SSE response")
		}

		last := spy.created[len(spy.created)-1]
		if last.Phone != "+14155550133" {
			t.Fatalf("normalized Phone = %q, want +14155550133", last.Phone)
		}
		if last.DateTier != "cozy_home" {
			t.Fatalf("DateTier = %q, want cozy_home", last.DateTier)
		}
		if last.FoodChoice != "Ethiopian (Mahider)" || last.DessertChoice != "Monkeywrench" {
			t.Fatalf("unexpected food/dessert: %q / %q", last.FoodChoice, last.DessertChoice)
		}
		stored, err := mem.Get(reqGood.Context(), last.ID)
		if err != nil || stored.CustomIdea != "Midnight tea & tarot walk" {
			t.Fatalf("unexpected stored thread: %+v err=%v", stored, err)
		}
		if len(stored.Interests) != 5 {
			t.Fatalf("Interests len = %d, want 5 (%v)", len(stored.Interests), stored.Interests)
		}
		if len([]rune(stored.Interests[3])) != 60 {
			t.Fatalf("other_interest_2 len = %d, want 60 char cap", len([]rune(stored.Interests[3])))
		}
	})

	t.Run("multi-option trail walk and required brunch/dinner restaurants", func(t *testing.T) {
		// Trail walk requires date_spot
		missingSpot := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Nova"},
			"date_choice":  {"trail-park-walk"},
			"reply_method": {"scroll"},
		}
		reqMissing := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(missingSpot.Encode()))
		reqMissing.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recMissing := httptest.NewRecorder()
		sub.HandleDate(recMissing, reqMissing)
		if !strings.Contains(recMissing.Body.String(), "trail or park") {
			t.Fatalf("expected missing date_spot error, got:\n%s", recMissing.Body.String())
		}

		// Trail walk with named spot succeeds and stores DateSpot
		namedSpot := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Nova"},
			"date_choice":  {"trail-park-walk"},
			"date_spot":    {"Liberty Park"},
			"reply_method": {"scroll"},
		}
		reqNamed := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(namedSpot.Encode()))
		reqNamed.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recNamed := httptest.NewRecorder()
		sub.HandleDate(recNamed, reqNamed)
		if !strings.Contains(recNamed.Body.String(), "Your date invitation is on its way to Alex") {
			t.Fatalf("expected trail walk confirmation, got:\n%s", recNamed.Body.String())
		}
		if got := spy.created[len(spy.created)-1].DateSpot; got != "Liberty Park" {
			t.Fatalf("DateSpot = %q, want Liberty Park", got)
		}

		// Trail walk with Pitch your own spot saves custom spot
		customSpot := url.Values{
			"form_ts":          {validTS},
			"sender_name":      {"Nova"},
			"date_choice":      {"trail-park-walk"},
			"date_spot":        {"Pitch your own spot"},
			"custom_date_spot": {"Sugar House Park loop"},
			"reply_method":     {"scroll"},
		}
		reqCustom := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(customSpot.Encode()))
		reqCustom.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recCustom := httptest.NewRecorder()
		sub.HandleDate(recCustom, reqCustom)
		if got := spy.created[len(spy.created)-1].DateSpot; got != "Custom: Sugar House Park loop" {
			t.Fatalf("DateSpot = %q, want Custom: Sugar House Park loop", got)
		}

		// Dinner date requires specific dinner restaurant (rejects missing & brunch spot)
		missingDinner := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Nova"},
			"date_choice":  {"dinner-date"},
			"reply_method": {"scroll"},
		}
		reqNoDinner := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(missingDinner.Encode()))
		reqNoDinner.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recNoDinner := httptest.NewRecorder()
		sub.HandleDate(recNoDinner, reqNoDinner)
		if !strings.Contains(recNoDinner.Body.String(), "Dinner / Lunch spot") {
			t.Fatalf("expected missing dinner spot error, got:\n%s", recNoDinner.Body.String())
		}

		wrongDinner := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Nova"},
			"date_choice":  {"dinner-date"},
			"food_choice":  {"Old Cuss Cafe"},
			"reply_method": {"scroll"},
		}
		reqWrongDinner := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(wrongDinner.Encode()))
		reqWrongDinner.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recWrongDinner := httptest.NewRecorder()
		sub.HandleDate(recWrongDinner, reqWrongDinner)
		if !strings.Contains(recWrongDinner.Body.String(), "Dinner / Lunch restaurants") {
			t.Fatalf("expected invalid dinner spot error for brunch venue, got:\n%s", recWrongDinner.Body.String())
		}

		// Dinner date accepts specific restaurant under genre
		goodDinner := url.Values{
			"form_ts":       {validTS},
			"sender_name":   {"Nova"},
			"date_choice":   {"dinner-date"},
			"food_choice":   {"Thai - Chanon Thai"},
			"extra_context": {"Vegetarian, and mildly allergic to walnuts."},
			"reply_method":  {"scroll"},
		}
		reqGoodDinner := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(goodDinner.Encode()))
		reqGoodDinner.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recGoodDinner := httptest.NewRecorder()
		sub.HandleDate(recGoodDinner, reqGoodDinner)
		lastGoodDinner := spy.created[len(spy.created)-1]
		if got := lastGoodDinner.FoodChoice; got != "Thai - Chanon Thai" {
			t.Fatalf("FoodChoice = %q, want Thai - Chanon Thai", got)
		}
		if lastGoodDinner.ExtraContext != "Vegetarian, and mildly allergic to walnuts." {
			t.Fatalf("ExtraContext = %q, want saved value", lastGoodDinner.ExtraContext)
		}
		if len(lastGoodDinner.Messages) == 0 || !strings.Contains(lastGoodDinner.Messages[0].Body, "Additional context: Vegetarian, and mildly allergic to walnuts.") {
			t.Fatalf("initial message missing extra_context summary: %+v", lastGoodDinner.Messages)
		}

		// Dinner date accepts Pitch your own idea + custom_food
		customDinner := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Nova"},
			"date_choice":  {"dinner-date"},
			"food_choice":  {"Pitch your own idea"},
			"custom_food":  {"Takashi Sushi"},
			"reply_method": {"scroll"},
		}
		reqCustomDinner := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(customDinner.Encode()))
		reqCustomDinner.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recCustomDinner := httptest.NewRecorder()
		sub.HandleDate(recCustomDinner, reqCustomDinner)
		if got := spy.created[len(spy.created)-1].FoodChoice; got != "Custom: Takashi Sushi" {
			t.Fatalf("FoodChoice = %q, want Custom: Takashi Sushi", got)
		}

		// Brunch date requires specific brunch restaurant
		missingBrunch := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Nova"},
			"date_choice":  {"brunch-date"},
			"reply_method": {"scroll"},
		}
		reqNoBrunch := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(missingBrunch.Encode()))
		reqNoBrunch.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recNoBrunch := httptest.NewRecorder()
		sub.HandleDate(recNoBrunch, reqNoBrunch)
		if !strings.Contains(recNoBrunch.Body.String(), "Breakfast / Brunch spot") {
			t.Fatalf("expected missing brunch spot error, got:\n%s", recNoBrunch.Body.String())
		}

		goodBrunch := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Nova"},
			"date_choice":  {"brunch-date"},
			"food_choice":  {"Old Cuss Cafe"},
			"reply_method": {"scroll"},
		}
		reqGoodBrunch := httptest.NewRequest(http.MethodPost, "/submit/date", strings.NewReader(goodBrunch.Encode()))
		reqGoodBrunch.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recGoodBrunch := httptest.NewRecorder()
		sub.HandleDate(recGoodBrunch, reqGoodBrunch)
		if got := spy.created[len(spy.created)-1].FoodChoice; got != "Old Cuss Cafe" {
			t.Fatalf("FoodChoice = %q, want Old Cuss Cafe", got)
		}
	})

	t.Run("message email flow and anti-abuse rejection", func(t *testing.T) {
		// Fast submit (< 3s)
		tooFastTS := security.SignFormTimestamp(baseNow.Add(9*time.Second), secret)
		fastForm := url.Values{
			"form_ts":      {tooFastTS},
			"body":         {"Bot fast submit"},
			"reply_method": {"email"},
			"email":        {"bot@example.com"},
		}
		reqFast := httptest.NewRequest(http.MethodPost, "/submit/message", strings.NewReader(fastForm.Encode()))
		reqFast.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recFast := httptest.NewRecorder()
		sub.HandleMessage(recFast, reqFast)
		if !strings.Contains(recFast.Body.String(), "moment before submitting") {
			t.Fatalf("expected fast-submit error, got:\n%s", recFast.Body.String())
		}

		// Honeypot tripped
		botForm := url.Values{
			"form_ts":      {validTS},
			"website_url":  {"https://spam.invalid"},
			"body":         {"Hello"},
			"reply_method": {"scroll"},
		}
		reqBot := httptest.NewRequest(http.MethodPost, "/submit/message", strings.NewReader(botForm.Encode()))
		reqBot.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recBot := httptest.NewRecorder()
		sub.HandleMessage(recBot, reqBot)
		if !strings.Contains(recBot.Body.String(), "automated submission rejected") {
			t.Fatalf("expected honeypot error, got:\n%s", recBot.Body.String())
		}

		// Valid email message
		okForm := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Clara"},
			"body":         {"Loved your philosophy pillars."},
			"reply_method": {"email"},
			"email":        {"clara@example.com"},
		}
		reqOK := httptest.NewRequest(http.MethodPost, "/submit/message", strings.NewReader(okForm.Encode()))
		reqOK.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		recOK := httptest.NewRecorder()
		sub.HandleMessage(recOK, reqOK)
		if !strings.Contains(recOK.Body.String(), "digital raven just dispatched a warm receipt") {
			t.Fatalf("expected email confirmation, got:\n%s", recOK.Body.String())
		}
	})

	t.Run("direct note scroll returns openable private link without PII", func(t *testing.T) {
		msgBody := "Roses are dark, candles burn bright, bonus hair lock arrives tonight."
		form := url.Values{
			"form_ts":      {validTS},
			"sender_name":  {"Anon Bard"},
			"body":         {msgBody},
			"reply_method": {"scroll"},
		}
		req := httptest.NewRequest(http.MethodPost, "/submit/message", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()

		sub.HandleMessage(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		sseBody := rec.Body.String()
		if !strings.Contains(sseBody, `id="message-builder-card"`) {
			t.Fatalf("expected #message-builder-card patch, got:\n%s", sseBody)
		}
		if !strings.Contains(sseBody, "Open Scroll") {
			t.Fatalf("expected Open Scroll action in confirmation, got:\n%s", sseBody)
		}
		if strings.Contains(sseBody, "+15550199999") {
			t.Fatal("leaked ALEX_PHONE_NUMBER in SSE response")
		}

		re := regexp.MustCompile(`https://datealex\.love/scroll/([A-Za-z0-9_-]{22})`)
		m := re.FindStringSubmatch(sseBody)
		if len(m) != 2 {
			t.Fatalf("could not extract scroll token from SSE body:\n%s", sseBody)
		}
		token := m[1]

		getReq := httptest.NewRequest(http.MethodGet, "/scroll/"+token, nil)
		getReq.SetPathValue("token", token)
		getRec := httptest.NewRecorder()
		scr.ViewScroll(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET /scroll status = %d, want 200", getRec.Code)
		}
		page := getRec.Body.String()
		if !strings.Contains(page, msgBody) {
			t.Fatalf("expected submitted message body on scroll page, got:\n%s", page)
		}
		if strings.Contains(page, "+15550199999") {
			t.Fatal("leaked ALEX_PHONE_NUMBER in /scroll view")
		}
	})
}

func TestScrollTwoWayReplyAndUpgrade(t *testing.T) {
	_, scr, mem, spy, secret, baseNow := newTestRig(t)
	validTS := security.SignFormTimestamp(baseNow, secret)

	id, err := store.NewThreadID()
	if err != nil {
		t.Fatal(err)
	}
	if err := mem.Create(t.Context(), &store.Thread{
		ID:          id,
		Type:        store.ThreadPoem,
		CreatedAt:   baseNow,
		UpdatedAt:   baseNow,
		ReplyMethod: store.ReplyScroll,
		Email:       "hidden-visitor@example.com",
		Messages:    []store.Note{{Author: "visitor", Body: "First note", SentAt: baseNow}},
	}); err != nil {
		t.Fatal(err)
	}

	// Visitor view must NOT leak Email or Phone
	reqVisitor := httptest.NewRequest(http.MethodGet, "/scroll/"+id, nil)
	reqVisitor.SetPathValue("token", id)
	recVisitor := httptest.NewRecorder()
	scr.ViewScroll(recVisitor, reqVisitor)
	if strings.Contains(recVisitor.Body.String(), "hidden-visitor@example.com") {
		t.Fatal("visitor view leaked visitor email")
	}
	if strings.Contains(recVisitor.Body.String(), "Seal Alex") {
		t.Fatal("visitor view must not render admin reply button")
	}

	// Admin view with valid HMAC token
	adminMAC := security.SignAdminToken(id, secret)
	reqAdmin := httptest.NewRequest(http.MethodGet, "/scroll/"+id+"?admin="+adminMAC, nil)
	reqAdmin.SetPathValue("token", id)
	recAdmin := httptest.NewRecorder()
	scr.ViewScroll(recAdmin, reqAdmin)
	if !strings.Contains(recAdmin.Body.String(), "Write Back as Alex") {
		t.Fatalf("expected admin reply composer")
	}

	// Admin posts reply
	adminReplyForm := url.Values{
		"admin": {adminMAC},
		"body":  {"Thank you for writing - would love to meet."},
	}
	reqAdminPost := httptest.NewRequest(http.MethodPost, "/scroll/"+id+"/reply", strings.NewReader(adminReplyForm.Encode()))
	reqAdminPost.SetPathValue("token", id)
	reqAdminPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recAdminPost := httptest.NewRecorder()
	scr.HandleReply(recAdminPost, reqAdminPost)
	if !strings.Contains(recAdminPost.Body.String(), "Thank you for writing") {
		t.Fatalf("expected admin reply in SSE patch, got:\n%s", recAdminPost.Body.String())
	}
	if !strings.Contains(recAdminPost.Body.String(), `"scrollReplyBody":""`) {
		t.Fatalf("expected scrollReplyBody signal reset in SSE patch, got:\n%s", recAdminPost.Body.String())
	}

	// Visitor posts follow-up reply (triggers NotifyScrollReply)
	visitorReplyForm := url.Values{
		"form_ts": {validTS},
		"body":    {"Saturday afternoon works great!"},
	}
	reqVisitorPost := httptest.NewRequest(http.MethodPost, "/scroll/"+id+"/reply", strings.NewReader(visitorReplyForm.Encode()))
	reqVisitorPost.SetPathValue("token", id)
	reqVisitorPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recVisitorPost := httptest.NewRecorder()
	scr.HandleReply(recVisitorPost, reqVisitorPost)
	if len(spy.replies) != 1 || spy.replies[0].Author != "visitor" {
		t.Fatalf("expected visitor scroll reply notification, got %+v", spy.replies)
	}

	// Visitor upgrades scroll with phone number
	upgradeForm := url.Values{
		"form_ts": {validTS},
		"phone":   {"206-555-0188"},
	}
	reqUpgrade := httptest.NewRequest(http.MethodPost, "/scroll/"+id+"/upgrade", strings.NewReader(upgradeForm.Encode()))
	reqUpgrade.SetPathValue("token", id)
	reqUpgrade.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recUpgrade := httptest.NewRecorder()
	scr.HandleUpgrade(recUpgrade, reqUpgrade)
	if !strings.Contains(recUpgrade.Body.String(), "Number shared privately with Alex") {
		t.Fatalf("expected upgrade confirmation, got:\n%s", recUpgrade.Body.String())
	}
	if strings.Contains(recUpgrade.Body.String(), "2065550188") || strings.Contains(recUpgrade.Body.String(), "+15550199999") {
		t.Fatal("upgrade SSE leaked phone number")
	}
	if len(spy.upgrades) != 1 || spy.upgrades[0].Phone != "+12065550188" {
		t.Fatalf("expected upgrade notification with normalized phone, got %+v", spy.upgrades)
	}
}

func TestScrollRealtimeStream(t *testing.T) {
	_, scr, mem, _, _, baseNow := newTestRig(t)
	scr.StreamMaxDuration = 250 * time.Millisecond

	id, err := store.NewThreadID()
	if err != nil {
		t.Fatal(err)
	}
	if err := mem.Create(t.Context(), &store.Thread{
		ID:          id,
		Type:        store.ThreadMessage,
		CreatedAt:   baseNow,
		UpdatedAt:   baseNow,
		ReplyMethod: store.ReplyScroll,
		Phone:       "+15550101111",
		Email:       "hidden-stream@example.com",
		Messages:    []store.Note{{Author: "visitor", Body: "Opening note", SentAt: baseNow}},
	}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/scroll/"+id+"/stream?count=1", nil)
	req.SetPathValue("token", id)
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		defer close(done)
		scr.StreamScroll(rec, req)
	}()

	time.Sleep(40 * time.Millisecond)
	if _, err := mem.AppendMessage(t.Context(), id, store.Note{
		Author: "alex",
		Body:   "Realtime hello from Alex",
		SentAt: baseNow.Add(2 * time.Second),
	}); err != nil {
		t.Fatalf("AppendMessage() error: %v", err)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StreamScroll did not exit after StreamMaxDuration")
	}

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
		t.Errorf("Cache-Control = %q, want no-cache", cc)
	}
	if robots := rec.Header().Get("X-Robots-Tag"); robots != "noindex, nofollow" {
		t.Errorf("X-Robots-Tag = %q, want noindex, nofollow", robots)
	}

	streamBody := rec.Body.String()
	if !strings.Contains(streamBody, "id: 2") {
		t.Errorf("expected SSE event id 2, got:\n%s", streamBody)
	}
	if !strings.Contains(streamBody, `id="scroll-messages"`) || !strings.Contains(streamBody, "Realtime hello from Alex") {
		t.Errorf("expected live message patch in SSE stream, got:\n%s", streamBody)
	}
	for _, secretVal := range []string{"+15550101111", "hidden-stream@example.com", "+15550199999"} {
		if strings.Contains(streamBody, secretVal) {
			t.Fatalf("SSE stream leaked PII %q", secretVal)
		}
	}
}

func TestDailySubmissionQuotas(t *testing.T) {
	sub, _, _, spy, secret, baseNow := newTestRig(t)
	sub.IPDailyLimit = 2
	sub.GlobalDailyLimit = 3
	validTS := security.SignFormTimestamp(baseNow, secret)

	postForm := func(ip string, handler http.HandlerFunc, vals url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/submit", strings.NewReader(vals.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = ip + ":12345"
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}

	findScrollCookie := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == scrollCookieName {
				return c
			}
		}
		return nil
	}

	// 1. Validation error must NOT consume a daily quota slot
	badDate := url.Values{
		"form_ts":      {validTS},
		"date_choice":  {"dinner-date"},
		"reply_method": {"scroll"},
	}
	recBad := postForm("203.0.113.10", sub.HandleDate, badDate)
	if !strings.Contains(recBad.Body.String(), "Dinner / Lunch spot") {
		t.Fatalf("expected validation error, got:\n%s", recBad.Body.String())
	}

	// 2. IP A sends 1 valid date + 1 valid poem -> both succeed and set HttpOnly da_scrolls cookie
	goodDate := url.Values{
		"form_ts":      {validTS},
		"date_choice":  {"tea-grotto-tarot"},
		"reply_method": {"scroll"},
	}
	recDate := postForm("203.0.113.10", sub.HandleDate, goodDate)
	if !strings.Contains(recDate.Body.String(), `"dateState":"sealed"`) {
		t.Fatalf("expected first IP A submission to succeed, got:\n%s", recDate.Body.String())
	}
	cookie1 := findScrollCookie(recDate)
	if cookie1 == nil || !cookie1.HttpOnly {
		t.Fatalf("expected HttpOnly %s cookie after scroll date submission, got %+v", scrollCookieName, cookie1)
	}
	dateThreadID := spy.created[0].ID

	goodPoem := url.Values{
		"form_ts":      {validTS},
		"body":         {"A quiet poem."},
		"reply_method": {"scroll"},
	}
	recPoem := postForm("203.0.113.10", sub.HandlePoem, goodPoem, cookie1)
	if !strings.Contains(recPoem.Body.String(), `"poemState":"sealed"`) {
		t.Fatalf("expected second IP A submission to succeed, got:\n%s", recPoem.Body.String())
	}
	cookie2 := findScrollCookie(recPoem)
	if cookie2 == nil || !cookie2.HttpOnly {
		t.Fatalf("expected updated HttpOnly %s cookie after scroll poem submission, got %+v", scrollCookieName, cookie2)
	}
	poemThreadID := spy.created[1].ID

	// 3a. 3rd valid submission from IP A WITH cookie reshows her own scroll links
	recBlockedWithCookie := postForm("203.0.113.10", sub.HandlePoem, goodPoem, cookie2)
	blockedBody := recBlockedWithCookie.Body.String()
	for _, want := range []string{
		"already sent 2 notes or date invitations today",
		"Open Scroll",
		"/scroll/" + dateThreadID,
		"/scroll/" + poemThreadID,
	} {
		if !strings.Contains(blockedBody, want) {
			t.Fatalf("expected IP quota banner to contain %q, got:\n%s", want, blockedBody)
		}
	}

	// 3b. 3rd valid submission from same IP WITHOUT cookie (e.g. shared Wi-Fi/CGNAT) must NOT leak scroll URLs
	recBlockedNoCookie := postForm("203.0.113.10", sub.HandlePoem, goodPoem)
	noCookieBody := recBlockedNoCookie.Body.String()
	if !strings.Contains(noCookieBody, "already sent 2 notes or date invitations today") {
		t.Fatalf("expected IP daily quota message, got:\n%s", noCookieBody)
	}
	if strings.Contains(noCookieBody, dateThreadID) || strings.Contains(noCookieBody, poemThreadID) {
		t.Fatalf("shared IP without cookie leaked another visitor's scroll URL:\n%s", noCookieBody)
	}
	if len(spy.created) != 2 {
		t.Fatalf("expected 2 created threads after IP block, got %d", len(spy.created))
	}

	// 4. IP B gets the 3rd global slot; next from IP C hits global cap
	if rec := postForm("203.0.113.20", sub.HandlePoem, goodPoem); !strings.Contains(rec.Body.String(), `"poemState":"sealed"`) {
		t.Fatalf("expected IP B submission to succeed, got:\n%s", rec.Body.String())
	}
	recBlockedGlobal := postForm("203.0.113.30", sub.HandlePoem, goodPoem)
	if !strings.Contains(recBlockedGlobal.Body.String(), "raven is resting after a busy day") {
		t.Fatalf("expected global daily quota message, got:\n%s", recBlockedGlobal.Body.String())
	}
	if len(spy.created) != 3 {
		t.Fatalf("expected 3 created threads after global block, got %d", len(spy.created))
	}
}
