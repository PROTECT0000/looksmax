package hair

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"looksmax/internal/ai/prompts"
)

func TestValidateRec(t *testing.T) {
	refs := map[string]Hairstyle{"h1": {ID: uuid.New()}, "h2": {ID: uuid.New()}, "h3": {ID: uuid.New()}}
	st := func(ref string) recStyle {
		return recStyle{HairstyleRef: ref, Why: "suits you", FitScore: 8, BarberCard: BarberCard{AskFor: "a low taper"}}
	}
	ok := &recOut{Styles: []recStyle{st("h1"), st("h2"), st("h3")}}
	if err := ValidateRec(ok, refs); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRec(&recOut{Styles: []recStyle{st("h1"), st("h2")}}, refs); err == nil {
		t.Fatal("too few")
	}
	if err := ValidateRec(&recOut{Styles: []recStyle{st("h1"), st("h1"), st("h3")}}, refs); err == nil {
		t.Fatal("duplicate")
	}
	if err := ValidateRec(&recOut{Styles: []recStyle{st("h1"), st("h2"), st("h9")}}, refs); err == nil {
		t.Fatal("unknown ref")
	}
	bad := st("h3")
	bad.Why = "this is a PSL god tier cut"
	if err := ValidateRec(&recOut{Styles: []recStyle{st("h1"), st("h2"), bad}}, refs); err == nil {
		t.Fatal("slang must be rejected")
	}
}

func TestAttributeSimilarity(t *testing.T) {
	a := Hairstyle{Tags: []string{"fade", "textured"}, Lengths: []string{"short"}, HairTextures: []string{"straight"}, FaceShapes: []string{"oval"}}
	if AttributeSimilarity(a, a) != 1 {
		t.Fatal("identical = 1")
	}
	b := Hairstyle{Tags: []string{"long"}, Lengths: []string{"long"}}
	if AttributeSimilarity(a, b) != 0 {
		t.Fatal("disjoint = 0")
	}
}

func TestPreviewQuota(t *testing.T) {
	if PreviewQuotaExceeded("placeholder", 1000) {
		t.Fatal("placeholder previews are not limited")
	}
	if PreviewQuotaExceeded("openrouter", PreviewDailyLimit-1) {
		t.Fatal("under the limit")
	}
	if !PreviewQuotaExceeded("openrouter", PreviewDailyLimit) {
		t.Fatal("at the limit")
	}
}

func TestPreviewPrompt(t *testing.T) {
	text, version, err := prompts.Render("hair_preview", map[string]any{"Name": "Textured crop", "Description": "Short textured top",
		"Barber": "low taper; 2-3 cm on top", "Texture": "wavy"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Textured crop", "low taper", "wavy hair texture", "Safety rules", "No text"} {
		if !strings.Contains(text, want) {
			t.Fatalf("prompt missing %q:\n%s", want, text)
		}
	}
	if version != "hair_preview@v1" {
		t.Fatal(version)
	}
}
