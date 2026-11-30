package handlers

import (
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"unicode"

	"github.com/alexander-nielson/date-alex/internal/store"
)

const (
	MaxNameLen       = 80
	MaxBodyLen       = 4000
	MaxCustomIdeaLen = 600
	MaxSocialURLLen  = 250
	MaxInterestLen   = 100
	MaxPrefDayLen    = 120
)

// NormalizePhone validates and normalizes a phone number to E.164 format.
func NormalizePhone(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("please enter your phone number so Alex can text you")
	}

	hasPlus := strings.HasPrefix(trimmed, "+")
	var digits strings.Builder
	for _, r := range trimmed {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		} else if r == '+' || r == '-' || r == ' ' || r == '(' || r == ')' || r == '.' {
			continue
		} else {
			return "", errors.New("phone number contains invalid characters")
		}
	}

	d := digits.String()
	if !hasPlus {
		switch len(d) {
		case 10:
			return "+1" + d, nil
		case 11:
			if strings.HasPrefix(d, "1") {
				return "+" + d, nil
			}
			return "", errors.New("please include country code (e.g. +1) for non-US numbers")
		default:
			return "", errors.New("please enter a valid 10-digit US phone number or E.164 format")
		}
	}

	if len(d) < 10 || len(d) > 15 {
		return "", errors.New("phone number must be between 10 and 15 digits")
	}
	return "+" + d, nil
}

// ValidateEmail checks that raw is a clean single email address.
func ValidateEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("please enter your email address")
	}
	if len(trimmed) > 254 {
		return "", errors.New("email address is too long")
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || !strings.EqualFold(addr.Address, trimmed) {
		return "", errors.New("please enter a valid email address")
	}
	parts := strings.Split(addr.Address, "@")
	if len(parts) != 2 || !strings.Contains(parts[1], ".") {
		return "", errors.New("please enter a valid email address")
	}
	return addr.Address, nil
}

// ValidateSocialURL enforces an optional strict https:// URL (<= 250 chars).
func ValidateSocialURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > MaxSocialURLLen {
		return "", errors.New("profile link must be 250 characters or fewer")
	}
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return "", errors.New("profile link cannot contain spaces")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || u.Host == "" || !strings.Contains(u.Host, ".") || u.User != nil {
		return "", errors.New("profile link must be a valid https:// URL")
	}
	return u.String(), nil
}

// ParseReplyMethod validates the 3-pill selector choice and corresponding contact field.
func ParseReplyMethod(rawMethod, rawPhone, rawEmail string) (store.ReplyMethod, string, string, error) {
	method := store.ReplyMethod(strings.ToLower(strings.TrimSpace(rawMethod)))
	switch method {
	case store.ReplySMS:
		phone, err := NormalizePhone(rawPhone)
		if err != nil {
			return "", "", "", err
		}
		return store.ReplySMS, phone, "", nil
	case store.ReplyEmail:
		email, err := ValidateEmail(rawEmail)
		if err != nil {
			return "", "", "", err
		}
		return store.ReplyEmail, "", email, nil
	case store.ReplyScroll:
		return store.ReplyScroll, "", "", nil
	default:
		return "", "", "", errors.New("please choose how you would like Alex to reply")
	}
}

func truncateClean(s string, max int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > max {
		return string(runes[:max])
	}
	return s
}

func validateBody(raw string, label string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("please write a " + label + " before sending")
	}
	if len([]rune(trimmed)) > MaxBodyLen {
		return "", errors.New(label + " must be 4,000 characters or fewer")
	}
	return trimmed, nil
}
