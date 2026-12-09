package imagegen

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenRouter calls an OpenRouter-compatible chat completions endpoint with image output enabled.
type OpenRouter struct {
	BaseURL string // e.g. https://openrouter.ai/api/v1
	APIKey  string
	Model   string
	HTTP    *http.Client // nil = 90s timeout client
}

func (o *OpenRouter) Name() string { return ProviderOpenRouter }

type orImageURL struct {
	URL string `json:"url"`
}

type orPart struct {
	Type     string      `json:"type"`
	Text     string      `json:"text,omitempty"`
	ImageURL *orImageURL `json:"image_url,omitempty"`
}

type orRequest struct {
	Model      string      `json:"model"`
	Messages   []orMessage `json:"messages"`
	Modalities []string    `json:"modalities"`
}

type orMessage struct {
	Role    string   `json:"role"`
	Content []orPart `json:"content"`
}

type orResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message struct {
			Content json.RawMessage `json:"content"`
			Images  []orPart        `json:"images"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"error"`
}

func (o *OpenRouter) Edit(ctx context.Context, req EditRequest) (Result, error) {
	parts := []orPart{{Type: "text", Text: req.Prompt}}
	for _, img := range req.Images {
		mime := img.MIME
		if mime == "" {
			mime = "image/jpeg"
		}
		parts = append(parts, orPart{Type: "image_url", ImageURL: &orImageURL{
			URL: "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(img.Bytes)}})
	}
	body, err := json.Marshal(orRequest{Model: o.Model, Messages: []orMessage{{Role: "user", Content: parts}}, Modalities: []string{"image", "text"}})
	if err != nil {
		return Result{}, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("Authorization", "Bearer "+o.APIKey)
	hreq.Header.Set("X-Title", "Looksmax")
	client := o.HTTP
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	resp, err := client.Do(hreq)
	if err != nil {
		return Result{}, fmt.Errorf("imagegen: request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return Result{}, fmt.Errorf("imagegen: read response: %w", err)
	}
	var out orResponse
	jerr := json.Unmarshal(raw, &out)
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(raw))
		if jerr == nil && out.Error != nil && out.Error.Message != "" {
			msg = out.Error.Message
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return Result{}, &StatusError{Code: resp.StatusCode, Message: msg}
	}
	if jerr != nil {
		return Result{}, fmt.Errorf("imagegen: decode response: %w", jerr)
	}
	if out.Error != nil && out.Error.Message != "" {
		return Result{}, &StatusError{Code: http.StatusBadGateway, Message: out.Error.Message}
	}
	model := out.Model
	if model == "" {
		model = o.Model
	}
	data, mime, err := parseImage(out)
	if err != nil {
		return Result{}, err
	}
	return Result{Bytes: data, MIME: mime, Model: model}, nil
}

// parseImage extracts the first generated image from message.images, falling back to image parts (or a bare
// data URL) in message.content.
func parseImage(out orResponse) ([]byte, string, error) {
	var urls []string
	for _, c := range out.Choices {
		for _, im := range c.Message.Images {
			if im.ImageURL != nil {
				urls = append(urls, im.ImageURL.URL)
			}
		}
		var parts []orPart
		var text string
		if json.Unmarshal(c.Message.Content, &parts) == nil {
			for _, p := range parts {
				if p.ImageURL != nil {
					urls = append(urls, p.ImageURL.URL)
				}
			}
		} else if json.Unmarshal(c.Message.Content, &text) == nil && strings.HasPrefix(strings.TrimSpace(text), "data:image/") {
			urls = append(urls, strings.TrimSpace(text))
		}
	}
	for _, u := range urls {
		if data, mime, err := decodeDataURL(u); err == nil {
			return data, mime, nil
		}
	}
	return nil, "", ErrNoImage
}

func decodeDataURL(u string) ([]byte, string, error) {
	rest, ok := strings.CutPrefix(u, "data:")
	if !ok {
		return nil, "", errors.New("not a data URL")
	}
	meta, payload, ok := strings.Cut(rest, ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return nil, "", errors.New("not a base64 data URL")
	}
	mime := strings.TrimSuffix(meta, ";base64")
	if !strings.HasPrefix(mime, "image/") {
		return nil, "", errors.New("not an image")
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(data) == 0 {
		return nil, "", errors.New("bad base64 payload")
	}
	return data, mime, nil
}
