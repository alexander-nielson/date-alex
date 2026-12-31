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
	Hero                 HeroSection   `yaml:"hero"`
	Vitals               []VitalPill   `yaml:"vitals"`
	PositiveQualities    []Quality     `yaml:"positive_qualities"`
	Gallery              []GalleryItem `yaml:"gallery"`
	Epigraph             Epigraph      `yaml:"epigraph"`
	LifePhilosophy       Philosophy    `yaml:"life_philosophy"`
	PersonalityNotes     []FactCard    `yaml:"personality_notes"`
	HomeAndRhythm        HomeRhythm    `yaml:"home_and_rhythm"`
	DesiredPartnerTraits []string      `yaml:"desired_partner_traits"`
	CurrentlyInto        CurrentlyInto `yaml:"currently_into"`
	InterestTags         []string      `yaml:"interest_tags"`
	FirstDates           []CuratedDate `yaml:"first_dates"`
	CozyHomeNote         string        `yaml:"cozy_home_note"`
	CozyHomeDates        []CuratedDate `yaml:"cozy_home_dates"`
	FoodMenus            FoodMenus     `yaml:"food_menus"`
	AvailabilityPresets  []string      `yaml:"availability_presets"`
	AvailabilitySummary  string        `yaml:"availability_summary"`
}

// HeroSection holds top-of-page intro copy and media URLs.
type HeroSection struct {
	Badge           string `yaml:"badge"`
	Headline        string `yaml:"headline"`
	Subheadline     string `yaml:"subheadline"`
	IntroVideoURL   string `yaml:"intro_video_url"`
	PortraitURL     string `yaml:"portrait_url"`
	PortraitCaption string `yaml:"portrait_caption"`
}

// VitalPill represents an "At a Glance" quick fact under the hero.
type VitalPill struct {
	Label string `yaml:"label"`
	Value string `yaml:"value"`
}

// Quality represents a positive personal trait with supporting detail.
type Quality struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
}

// GalleryItem describes a Tarot-framed photo or video slot (supports empty URL placeholders).
type GalleryItem struct {
	Title            string `yaml:"title"`
	Caption          string `yaml:"caption"`
	URL              string `yaml:"url"`
	PosterURL        string `yaml:"poster_url,omitempty"`
	Kind             string `yaml:"kind"` // "image" | "video"
	ArcanaNumber     string `yaml:"arcana_number,omitempty"`
	ArcanaName       string `yaml:"arcana_name,omitempty"`
	PlaceholderGlyph string `yaml:"placeholder_glyph"`
}

// Epigraph holds a pull-quote divider.
type Epigraph struct {
	Quote  string `yaml:"quote"`
	Author string `yaml:"author"`
	Source string `yaml:"source"`
}

// Philosophy holds Alex's life philosophy summary and guiding pillars.
type Philosophy struct {
	Summary string   `yaml:"summary"`
	Pillars []string `yaml:"pillars"`
}

// FactCard is a labeled personality/cosmic detail.
type FactCard struct {
	Label string `yaml:"label"`
	Value string `yaml:"value"`
}

// HomeRhythm groups lifestyle, Sunday rhythm, and cats/family notes.
type HomeRhythm struct {
	IdealSunday   string `yaml:"ideal_sunday"`
	NightRitual   string `yaml:"night_ritual"`
	CatsAndFamily string `yaml:"cats_and_family"`
}

// CurrentlyInto powers the mini-shelf and icebreaker sparks.
type CurrentlyInto struct {
	Books       []string `yaml:"books"`
	Music       []string `yaml:"music"`
	DailyRitual string   `yaml:"daily_ritual"`
	Icebreakers []string `yaml:"icebreakers"`
}

// CuratedDate describes a date option rendered in the Date Builder.
type CuratedDate struct {
	Slug       string   `yaml:"slug"`
	Title      string   `yaml:"title"`
	Vibe       string   `yaml:"vibe"`
	SubOptions []string `yaml:"sub_options,omitempty"`
}

// FoodGenreGroup groups individual restaurants under a cuisine/genre heading.
type FoodGenreGroup struct {
	Genre string   `yaml:"genre"`
	Spots []string `yaml:"spots"`
}

// FoodMenus holds SLC dinner (grouped by genre), brunch, and dessert options.
type FoodMenus struct {
	DinnerGroups []FoodGenreGroup `yaml:"dinner_groups"`
	Brunch       []string         `yaml:"brunch"`
	Dessert      []string         `yaml:"dessert"`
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
	if strings.TrimSpace(p.LifePhilosophy.Summary) == "" || len(p.LifePhilosophy.Pillars) == 0 {
		return fmt.Errorf("profile life_philosophy must include summary and pillars")
	}
	if len(p.DesiredPartnerTraits) == 0 {
		return fmt.Errorf("profile desired_partner_traits must not be empty")
	}
	if len(p.FirstDates) == 0 {
		return fmt.Errorf("profile first_dates must not be empty")
	}
	if len(p.AvailabilityPresets) == 0 {
		return fmt.Errorf("profile availability_presets must not be empty")
	}
	seenSlugs := make(map[string]struct{}, len(p.FirstDates)+len(p.CozyHomeDates))
	for _, group := range [][]CuratedDate{p.FirstDates, p.CozyHomeDates} {
		for _, d := range group {
			if strings.TrimSpace(d.Slug) == "" || strings.TrimSpace(d.Title) == "" {
				return fmt.Errorf("curated date missing slug or title")
			}
			if _, dup := seenSlugs[d.Slug]; dup {
				return fmt.Errorf("duplicate curated date slug %q", d.Slug)
			}
			seenSlugs[d.Slug] = struct{}{}
		}
	}
	return nil
}

// HasCuratedDate reports whether slug matches a First Date or Cozy At-Home Date.
func (p *Profile) HasCuratedDate(slug string) bool {
	for _, d := range p.FirstDates {
		if d.Slug == slug {
			return true
		}
	}
	for _, d := range p.CozyHomeDates {
		if d.Slug == slug {
			return true
		}
	}
	return false
}

// IsCozyDate reports whether slug belongs to the Cozy At-Home Dates tier.
func (p *Profile) IsCozyDate(slug string) bool {
	for _, d := range p.CozyHomeDates {
		if d.Slug == slug {
			return true
		}
	}
	return false
}

// CuratedDateTitle returns the display title for a date slug across both tiers, or empty if unknown.
func (p *Profile) CuratedDateTitle(slug string) string {
	for _, d := range p.FirstDates {
		if d.Slug == slug {
			return d.Title
		}
	}
	for _, d := range p.CozyHomeDates {
		if d.Slug == slug {
			return d.Title
		}
	}
	return ""
}

// DateSubOptions returns the required venue/spot sub-options for a multi-option date slug, if any.
func (p *Profile) DateSubOptions(slug string) []string {
	for _, d := range p.FirstDates {
		if d.Slug == slug {
			return d.SubOptions
		}
	}
	for _, d := range p.CozyHomeDates {
		if d.Slug == slug {
			return d.SubOptions
		}
	}
	return nil
}

// DinnerSpotValue formats the submitted radio value for an individual dinner restaurant.
func (p *Profile) DinnerSpotValue(genre, spot string) string {
	if spot == "Pitch your own idea" || spot == "Let Fate Decide (Alex Picks)" || genre == "More SLC Favorites" {
		return spot
	}
	return fmt.Sprintf("%s - %s", genre, spot)
}

// HasDinnerSpot reports whether val matches any selectable dinner spot across all genre groups.
func (p *Profile) HasDinnerSpot(val string) bool {
	for _, g := range p.FoodMenus.DinnerGroups {
		for _, spot := range g.Spots {
			if p.DinnerSpotValue(g.Genre, spot) == val {
				return true
			}
		}
	}
	return false
}

// HasBrunchSpot reports whether val matches any selectable brunch spot.
func (p *Profile) HasBrunchSpot(val string) bool {
	for _, spot := range p.FoodMenus.Brunch {
		if spot == val {
			return true
		}
	}
	return false
}

// HasDateSubOption reports whether val is an allowlisted preset sub-option for slug (excluding custom pitch).
func (p *Profile) HasDateSubOption(slug, val string) bool {
	if val == "Pitch your own spot" {
		return false
	}
	for _, opt := range p.DateSubOptions(slug) {
		if opt == val {
			return true
		}
	}
	return false
}

// HasDessertSpot reports whether val is an allowlisted sweet treat option (excluding custom pitch).
func (p *Profile) HasDessertSpot(val string) bool {
	if val == "Pitch your own idea" {
		return false
	}
	for _, treat := range p.FoodMenus.Dessert {
		if treat == val {
			return true
		}
	}
	return false
}

// HasInterestTag reports whether val matches one of Alex's preset interest tags.
func (p *Profile) HasInterestTag(val string) bool {
	for _, tag := range p.InterestTags {
		if tag == val {
			return true
		}
	}
	return false
}

// HasAvailabilityPreset reports whether val matches one of Alex's preset availability slots.
func (p *Profile) HasAvailabilityPreset(val string) bool {
	for _, slot := range p.AvailabilityPresets {
		if slot == val {
			return true
		}
	}
	return false
}
