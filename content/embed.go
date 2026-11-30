package content

import (
	_ "embed"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed profile.yaml
var profileYAML []byte

// Profile holds Alex's embedded dating profile and date options.
type Profile struct {
	Hero                HeroSection   `yaml:"hero"`
	PositiveQualities   []Quality     `yaml:"positive_qualities"`
	HobbiesAndFun       []string      `yaml:"hobbies_and_fun"`
	LifePhilosophy      Philosophy    `yaml:"life_philosophy"`
	DesiredPartnerTraits []string     `yaml:"desired_partner_traits"`
	InterestTags        []string      `yaml:"interest_tags"`
	CuratedDates        []CuratedDate `yaml:"curated_dates"`
	AvailabilityPresets []string      `yaml:"availability_presets"`
}

// HeroSection holds top-of-page intro copy and media URLs.
type HeroSection struct {
	Headline      string `yaml:"headline"`
	Subheadline   string `yaml:"subheadline"`
	IntroVideoURL string `yaml:"intro_video_url"`
	PortraitURL   string `yaml:"portrait_url"`
}

// Quality represents a positive personal trait with supporting detail.
type Quality struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
}

// Philosophy holds Alex's life philosophy summary and guiding pillars.
type Philosophy struct {
	Summary string   `yaml:"summary"`
	Pillars []string `yaml:"pillars"`
}

// CuratedDate describes a date option rendered in the Date Builder.
type CuratedDate struct {
	Slug  string `yaml:"slug"`
	Title string `yaml:"title"`
	Vibe  string `yaml:"vibe"`
}

// Load parses and validates the embedded profile.yaml into a Profile struct.
func Load() (*Profile, error) {
	var p Profile
	if err := yaml.Unmarshal(profileYAML, &p); err != nil {
		return nil, fmt.Errorf("decode embedded profile.yaml: %w", err)
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// MustLoad returns the embedded Profile or panics if invalid.
func MustLoad() *Profile {
	p, err := Load()
	if err != nil {
		panic(err)
	}
	return p
}

// Validate checks that required profile sections and slugs are populated.
func (p *Profile) Validate() error {
	if strings.TrimSpace(p.Hero.Headline) == "" {
		return fmt.Errorf("profile hero.headline must not be empty")
	}
	if strings.TrimSpace(p.Hero.Subheadline) == "" {
		return fmt.Errorf("profile hero.subheadline must not be empty")
	}
	if len(p.PositiveQualities) == 0 {
		return fmt.Errorf("profile positive_qualities must not be empty")
	}
	if len(p.HobbiesAndFun) == 0 {
		return fmt.Errorf("profile hobbies_and_fun must not be empty")
	}
	if strings.TrimSpace(p.LifePhilosophy.Summary) == "" || len(p.LifePhilosophy.Pillars) == 0 {
		return fmt.Errorf("profile life_philosophy must include summary and pillars")
	}
	if len(p.DesiredPartnerTraits) == 0 {
		return fmt.Errorf("profile desired_partner_traits must not be empty")
	}
	if len(p.CuratedDates) == 0 {
		return fmt.Errorf("profile curated_dates must not be empty")
	}
	if len(p.AvailabilityPresets) == 0 {
		return fmt.Errorf("profile availability_presets must not be empty")
	}
	seenSlugs := make(map[string]struct{}, len(p.CuratedDates))
	for _, d := range p.CuratedDates {
		if strings.TrimSpace(d.Slug) == "" || strings.TrimSpace(d.Title) == "" {
			return fmt.Errorf("curated date missing slug or title")
		}
		if _, dup := seenSlugs[d.Slug]; dup {
			return fmt.Errorf("duplicate curated date slug %q", d.Slug)
		}
		seenSlugs[d.Slug] = struct{}{}
	}
	return nil
}

// HasCuratedDate reports whether slug matches one of the configured curated dates.
func (p *Profile) HasCuratedDate(slug string) bool {
	for _, d := range p.CuratedDates {
		if d.Slug == slug {
			return true
		}
	}
	return false
}

// CuratedDateTitle returns the display title for a curated date slug, or empty if unknown.
func (p *Profile) CuratedDateTitle(slug string) string {
	for _, d := range p.CuratedDates {
		if d.Slug == slug {
			return d.Title
		}
	}
	return ""
}
