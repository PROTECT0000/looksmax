package media

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"looksmax/internal/ai/vision"
)

func TestProcessResizesAndReencodes(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	for x := 0; x < 1920; x += 7 {
		img.Set(x, x%1080, color.RGBA{255, 0, 0, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p, err := Process(&buf, vision.TierStandard)
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != 1920 || p.Height != 1080 || p.AnalysisW != 1456 || p.AnalysisH != 819 {
		t.Fatalf("sizes %+v", p)
	}
	a, err := jpeg.DecodeConfig(bytes.NewReader(p.Analysis))
	if err != nil || a.Width != 1456 || a.Height != 819 {
		t.Fatalf("analysis jpeg %v %+v", err, a)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(p.Original)); err != nil {
		t.Fatal(err)
	}
	// Re-encoded JPEG must not carry an EXIF APP1 segment.
	if bytes.Contains(p.Original[:64], []byte("Exif")) {
		t.Fatal("EXIF not stripped")
	}
}

func TestProcessRejectsGarbage(t *testing.T) {
	if _, err := Process(bytes.NewReader([]byte("not an image")), vision.TierHigh); err != ErrUnsupportedImage {
		t.Fatalf("want ErrUnsupportedImage, got %v", err)
	}
}

func TestCropImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	c, err := CropImage(img, []float64{0.25, 0.5, 0.75, 1})
	if err != nil {
		t.Fatal(err)
	}
	if c.Bounds().Dx() != 100 || c.Bounds().Dy() != 50 {
		t.Fatalf("crop %v", c.Bounds())
	}
	if _, err := CropImage(img, []float64{0, 0, 0.01, 0.01}); err == nil {
		t.Fatal("tiny crop should fail")
	}
}
