package content

import "testing"

func TestLoadEmbeddedProfile(t *testing.T) {
	p, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if p.Hero.Headline == "" || p.Hero.Subheadline == "" {
		t.Fatal("expected non-empty hero headline and subheadline")
	}
	if len(p.Vitals) < 4 {
		t.Fatal("expected vitals pills")
	}
	if len(p.PositiveQualities) != 4 {
		t.Fatalf("expected 4 positive qualities, got %d", len(p.PositiveQualities))
	}
	if len(p.Gallery) < 4 {
		t.Fatal("expected gallery placeholder items")
	}
	for _, g := range p.Gallery {
		if g.ArcanaNumber == "" || g.ArcanaName == "" {
			t.Errorf("gallery item %q missing ArcanaNumber or ArcanaName", g.Title)
		}
	}
	if p.Epigraph.Quote == "" || p.Epigraph.Author == "" {
		t.Fatal("expected epigraph quote and author")
	}
	if p.LifePhilosophy.Summary == "" || len(p.LifePhilosophy.Pillars) < 1 {
		t.Fatal("expected life philosophy summary and pillars")
	}
	if len(p.PersonalityNotes) < 4 {
		t.Fatal("expected personality notes")
	}
	if p.HomeAndRhythm.IdealSunday == "" || p.HomeAndRhythm.NightRitual == "" {
		t.Fatal("expected home and rhythm details")
	}
	if len(p.DesiredPartnerTraits) < 4 {
		t.Fatal("expected desired partner traits")
	}
	if len(p.CurrentlyInto.Books) < 1 || len(p.CurrentlyInto.Music) < 1 || len(p.CurrentlyInto.Icebreakers) < 1 {
		t.Fatal("expected currently_into books, music, and icebreakers")
	}
	if len(p.InterestTags) < 10 {
		t.Fatal("expected Alex's full interest tag list")
	}
	if !p.HasCuratedDate("tea-grotto-tarot") || !p.HasCuratedDate("let-fate-decide") || !p.HasCuratedDate("custom") {
		t.Fatal("expected first date slugs")
	}
	if !p.HasCuratedDate("candle-crafts") || !p.IsCozyDate("cuddle-sesh") || !p.IsCozyDate("love-poem-sesh") || !p.IsCozyDate("love-spells") || !p.IsCozyDate("cozy-let-fate-decide") {
		t.Fatal("expected cozy home date slugs")
	}
	if p.IsCozyDate("slc-cemetery") || p.IsCozyDate("let-fate-decide") {
		t.Fatal("did not expect first date slugs to be marked cozy")
	}
	if p.HasCuratedDate("does-not-exist") {
		t.Fatal("did not expect unknown curated date slug")
	}
	if got := p.CuratedDateTitle("slc-cemetery"); got == "" {
		t.Fatal("expected title for slc-cemetery")
	}
	if len(p.FoodMenus.DinnerGroups) < 5 || len(p.FoodMenus.Brunch) < 5 || len(p.FoodMenus.Dessert) < 3 {
		t.Fatal("expected dinner_groups, brunch, and dessert food menus")
	}
	if !p.HasDinnerSpot("Thai - Skewered Thai") || !p.HasDinnerSpot("Thai - Chanon Thai") {
		t.Fatal("expected individual Thai restaurant selections")
	}
	if p.HasDinnerSpot("Thai") {
		t.Fatal("did not expect bare genre 'Thai' to be selectable")
	}
	if !p.HasBrunchSpot("Old Cuss Cafe") {
		t.Fatal("expected Old Cuss Cafe brunch spot")
	}
	if len(p.DateSubOptions("trail-park-walk")) < 3 {
		t.Fatal("expected sub_options for trail-park-walk")
	}
	if len(p.AvailabilityPresets) < 4 {
		t.Fatal("expected availability presets")
	}
}
