package imagegen

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // register decoder

	_ "golang.org/x/image/webp" // register decoder
)

// Placeholder is the offline editor used when no image model is configured: it returns a grayscale copy of the
// first input so the preview flow works end to end without calling any API.
type Placeholder struct{}

func (Placeholder) Name() string { return ProviderPlaceholder }

func (Placeholder) Edit(_ context.Context, req EditRequest) (Result, error) {
	if len(req.Images) == 0 {
		return Result{}, errors.New("imagegen: no input image")
	}
	src, _, err := image.Decode(bytes.NewReader(req.Images[0].Bytes))
	if err != nil {
		return Result{}, err
	}
	gray := image.NewGray(src.Bounds())
	draw.Draw(gray, gray.Bounds(), src, src.Bounds().Min, draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, gray, &jpeg.Options{Quality: 88}); err != nil {
		return Result{}, err
	}
	return Result{Bytes: buf.Bytes(), MIME: "image/jpeg"}, nil
}
