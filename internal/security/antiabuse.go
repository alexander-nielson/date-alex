package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	MinFormFillDuration = 3 * time.Second
	MaxFormAge          = 24 * time.Hour
)

var (
	ErrHoneypotTripped = errors.New("automated submission rejected")
	ErrInvalidFormTS   = errors.New("form token is invalid; please refresh and try again")
	ErrTooFast         = errors.New("please take a moment before submitting")
	ErrExpiredForm     = errors.New("this form expired; please refresh the page and try again")
)

// CheckHoneypot fails if the hidden decoy field contains any non-whitespace value.
func CheckHoneypot(value string) error {
	if strings.TrimSpace(value) != "" {
		return ErrHoneypotTripped
	}
	return nil
}

// SignFormTimestamp creates an HMAC-SHA256 signed render timestamp ("unix.hexmac").
func SignFormTimestamp(now time.Time, secret []byte) string {
	tsStr := strconv.FormatInt(now.Unix(), 10)
	mac := computeMAC("ts:"+tsStr, secret)
	return tsStr + "." + mac
}

// VerifyFormTimestamp verifies the HMAC signature and enforces MinFormFillDuration <= age <= MaxFormAge.
func VerifyFormTimestamp(token string, now time.Time, secret []byte) error {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ErrInvalidFormTS
	}
	tsSec, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return ErrInvalidFormTS
	}
	expected := computeMAC("ts:"+parts[0], secret)
	if !constantTimeHexEqual(parts[1], expected) {
		return ErrInvalidFormTS
	}

	renderedAt := time.Unix(tsSec, 0)
	elapsed := now.Sub(renderedAt)
	if elapsed < MinFormFillDuration {
		return ErrTooFast
	}
	if elapsed > MaxFormAge {
		return ErrExpiredForm
	}
	return nil
}

// SignAdminToken returns the HMAC-SHA256 authentication token for Alex's /scroll/{id}?admin=... link.
func SignAdminToken(threadID string, secret []byte) string {
	return computeMAC("admin:"+threadID, secret)
}

// VerifyAdminToken verifies an admin query token in constant time using hmac.Equal.
func VerifyAdminToken(threadID, providedHex string, secret []byte) bool {
	if threadID == "" || providedHex == "" || len(secret) == 0 {
		return false
	}
	expected := computeMAC("admin:"+threadID, secret)
	return constantTimeHexEqual(strings.TrimSpace(providedHex), expected)
}

// HashDailyIPKey returns a privacy-preserving Firestore document key for a visitor IP and UTC day
// without ever persisting raw IP addresses.
func HashDailyIPKey(day, clientIP string, secret []byte) string {
	digest := computeMAC("quota:"+day+":"+strings.TrimSpace(clientIP), secret)
	if len(digest) > 32 {
		digest = digest[:32]
	}
	return "ip_" + day + "_" + digest
}

const maxRememberedScrolls = 4

// SignScrollCookie builds an HMAC-SHA256 signed cookie value ("id1,id2.hexmac")
// containing up to the 4 most recent unique scroll IDs created by this browser.
func SignScrollCookie(ids []string, secret []byte) string {
	if len(secret) == 0 {
		return ""
	}
	var cleaned []string
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || strings.ContainsAny(id, ",.") {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		cleaned = append(cleaned, id)
	}
	if len(cleaned) > maxRememberedScrolls {
		cleaned = cleaned[len(cleaned)-maxRememberedScrolls:]
	}
	if len(cleaned) == 0 {
		return ""
	}
	joined := strings.Join(cleaned, ",")
	return joined + "." + computeMAC("scrolls:"+joined, secret)
}

// VerifyScrollCookie verifies an HMAC-signed scroll cookie value and returns its IDs.
func VerifyScrollCookie(raw string, secret []byte) []string {
	if len(secret) == 0 {
		return nil
	}
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil
	}
	expected := computeMAC("scrolls:"+parts[0], secret)
	if !constantTimeHexEqual(parts[1], expected) {
		return nil
	}
	var out []string
	for _, id := range strings.Split(parts[0], ",") {
		id = strings.TrimSpace(id)
		if id != "" {
			out = append(out, id)
		}
	}
	if len(out) > maxRememberedScrolls {
		out = out[len(out)-maxRememberedScrolls:]
	}
	return out
}

func computeMAC(message string, secret []byte) string {
	h := hmac.New(sha256.New, secret)
	_, _ = fmt.Fprint(h, message)
	return hex.EncodeToString(h.Sum(nil))
}

func constantTimeHexEqual(a, b string) bool {
	ab, errA := hex.DecodeString(strings.ToLower(a))
	bb, errB := hex.DecodeString(strings.ToLower(b))
	if errA != nil || errB != nil || len(ab) == 0 || len(ab) != len(bb) {
		return false
	}
	return hmac.Equal(ab, bb)
}
