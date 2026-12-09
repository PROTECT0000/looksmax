package imagegen

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"looksmax/internal/config"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		for y := 0; y < 8; y++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fakeServer(t *testing.T, status int, respond func(dataURL string) string) (*httptest.Server, *map[string]any) {
	t.Helper()
	got := map[string]any{}
	pngData := testPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer k" || r.Header.Get("X-Title") != "Looksmax" {
			t.Errorf("headers %v", r.Header)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, respond("data:image/png;base64,"+base64.StdEncoding.EncodeToString(pngData)))
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func editReq() EditRequest {
	return EditRequest{Task: "hair_preview", Prompt: "give a buzz cut", Images: []Input{{Bytes: []byte("jpegbytes"), MIME: "image/jpeg"}}}
}

func TestOpenRouterImagesField(t *testing.T) {
	srv, got := fakeServer(t, 200, func(u string) string {
		return `{"model":"google/gemini-2.5-flash-image","choices":[{"message":{"role":"assistant","content":"Here you go",
			"images":[{"type":"image_url","image_url":{"url":"` + u + `"}}]}}]}`
	})
	o := &OpenRouter{BaseURL: srv.URL + "/", APIKey: "k", Model: "m"}
	res, err := o.Edit(context.Background(), editReq())
	if err != nil {
		t.Fatal(err)
	}
	if res.MIME != "image/png" || res.Model != "google/gemini-2.5-flash-image" {
		t.Fatalf("result %s %s", res.MIME, res.Model)
	}
	if _, err := png.Decode(bytes.NewReader(res.Bytes)); err != nil {
		t.Fatal("decoded image", err)
	}
	// Request shape.
	if (*got)["model"] != "m" {
		t.Fatalf("model %v", (*got)["model"])
	}
	if _, ok := (*got)["temperature"]; ok {
		t.Fatal("temperature must not be sent")
	}
	mods, _ := (*got)["modalities"].([]any)
	if len(mods) != 2 || mods[0] != "image" {
		t.Fatalf("modalities %v", mods)
	}
	msgs := (*got)["messages"].([]any)
	content := msgs[0].(map[string]any)["content"].([]any)
	if content[0].(map[string]any)["text"] != "give a buzz cut" {
		t.Fatal("prompt part")
	}
	url := content[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	if !strings.HasPrefix(url, "data:image/jpeg;base64,") {
		t.Fatalf("image part %s", url)
	}
}

func TestOpenRouterContentFallback(t *testing.T) {
	srv, _ := fakeServer(t, 200, func(u string) string {
		return `{"choices":[{"message":{"content":[{"type":"text","text":"done"},{"type":"image_url","image_url":{"url":"` + u + `"}}]}}]}`
	})
	res, err := (&OpenRouter{BaseURL: srv.URL, APIKey: "k", Model: "m"}).Edit(context.Background(), editReq())
	if err != nil {
		t.Fatal(err)
	}
	if res.MIME != "image/png" || res.Model != "m" || len(res.Bytes) == 0 {
		t.Fatalf("result %s %s %d", res.MIME, res.Model, len(res.Bytes))
	}
}

func TestOpenRouterNoImage(t *testing.T) {
	srv, _ := fakeServer(t, 200, func(string) string {
		return `{"choices":[{"message":{"content":"I can't edit this photo."}}]}`
	})
	_, err := (&OpenRouter{BaseURL: srv.URL, APIKey: "k", Model: "m"}).Edit(context.Background(), editReq())
	if !errors.Is(err, ErrNoImage) || Retryable(err) {
		t.Fatalf("want ErrNoImage, got %v", err)
	}
}

func TestOpenRouterHTTPError(t *testing.T) {
	srv, _ := fakeServer(t, 402, func(string) string { return `{"error":{"message":"insufficient credits","code":402}}` })
	_, err := (&OpenRouter{BaseURL: srv.URL, APIKey: "k", Model: "m"}).Edit(context.Background(), editReq())
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 402 || !strings.Contains(se.Message, "insufficient credits") || Retryable(err) {
		t.Fatalf("got %v", err)
	}
	if !Retryable(&StatusError{Code: 503}) || !Retryable(&StatusError{Code: 429}) {
		t.Fatal("5xx and 429 are retryable")
	}
}

func TestPlaceholder(t *testing.T) {
	e := New(config.ImageGenConfig{})
	if e.Name() != ProviderPlaceholder {
		t.Fatalf("name %s", e.Name())
	}
	res, err := e.Edit(context.Background(), EditRequest{Task: "hair_preview", Images: []Input{{Bytes: testPNG(t), MIME: "image/png"}}})
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(res.Bytes))
	if err != nil || res.MIME != "image/jpeg" {
		t.Fatalf("jpeg: %v", err)
	}
	r, g, b, _ := img.At(4, 4).RGBA()
	if r != g || g != b {
		t.Fatalf("not grayscale: %d %d %d", r, g, b)
	}
	if _, err := e.Edit(context.Background(), EditRequest{}); err == nil {
		t.Fatal("no input must fail")
	}
}
