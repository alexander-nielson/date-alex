package content

import "testing"

func TestLoadEmbeddedProfile(t *testing.T) {
	p, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if p.Hero.Headline == "" {
		t.Fatal("expected non-empty hero headline")
	}
	if len(p.PositiveQualities) < 1 {
		t.Fatal("expected positive qualities")
	}
	if len(p.HobbiesAndFun) < 1 {
		t.Fatal("expected hobbies and fun")
	}
	if p.LifePhilosophy.Summary == "" || len(p.LifePhilosophy.Pillars) < 1 {
		t.Fatal("expected life philosophy summary and pillars")
	}
	if len(p.DesiredPartnerTraits) < 1 {
		t.Fatal("expected desired partner traits")
	}
	if !p.HasCuratedDate("coffee-stroll") {
		t.Fatal("expected coffee-stroll curated date")
	}
	if !p.HasCuratedDate("custom") {
		t.Fatal("expected custom curated date option")
	}
	if p.HasCuratedDate("does-not-exist") {
		t.Fatal("did not expect unknown curated date slug")
	}
	if got := p.CuratedDateTitle("sunset-tacos"); got == "" {
		t.Fatal("expected title for sunset-tacos")
	}
	if len(p.AvailabilityPresets) < 1 {
		t.Fatal("expected availability presets")
	}
}
