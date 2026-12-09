// Package config loads runtime configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env         string // development | production
	HTTPAddr    string
	MetricsAddr string
	PublicURL   string // used for CORS in development and cookie settings

	DatabaseURL      string // runtime role (RLS enforced)
	DatabaseOwnerURL string // owner role, used for migrations and seeding only

	JWTSecret       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	S3Endpoint  string
	S3AccessKey string
	S3SecretKey string
	S3Bucket    string
	S3UseSSL    bool
	// S3PublicEndpoint (host[:port]) signs browser-facing presigned URLs when the API reaches storage on a
	// private address (e.g. rustfs:9000 in Docker) but browsers load media through a public host.
	S3PublicEndpoint string
	S3PublicUseSSL   bool
	S3Region         string

	LLM       LLMConfig
	Embedding EmbeddingConfig
	ImageGen  ImageGenConfig

	AIDailyQuota  int // max LLM calls per user per day
	WorkerCount   int
	WorkerEnabled bool
}

type LLMConfig struct {
	Provider          string // anthropic | openai
	BaseURL           string // empty = provider default
	APIKey            string
	Model             string            // default model for every task
	ModelOverrides    map[string]string // task -> model, e.g. vision:..., classifier:...
	StructuredMode    string            // native | prompt
	VisionCoords      string            // pixels | normalized_1000
	AnthropicFallback bool              // server-side refusal fallbacks (official Anthropic API only)
	RequestTimeout    time.Duration
	// Pricing per million tokens, used for cost metrics. Defaults match claude-opus-5-5.
	InputPricePerMTok  float64
	OutputPricePerMTok float64
}

type EmbeddingConfig struct {
	BaseURL string // OpenAI-compatible /v1 base (OpenAI, Voyage, ...)
	APIKey  string // empty disables embeddings: search falls back to full-text + trigram
	Model   string
	Dim     int
	// SendDimensions sends the "dimensions" request field (OpenAI text-embedding-3 can shorten to 1024).
	SendDimensions bool
}

// ImageGenConfig configures the image-edit model (hairstyle try-on). An empty APIKey uses the offline placeholder.
type ImageGenConfig struct {
	BaseURL string // OpenRouter-compatible /chat/completions base
	APIKey  string
	Model   string
}

// Enabled reports whether an embedding provider is configured.
func (c EmbeddingConfig) Enabled() bool { return c.APIKey != "" && c.BaseURL != "" }

// ModelFor returns the model configured for a task, falling back to the default model.
func (c LLMConfig) ModelFor(task string) string {
	if m, ok := c.ModelOverrides[task]; ok && m != "" {
		return m
	}
	return c.Model
}

func Load() (Config, error) {
	c := Config{
		Env:              env("APP_ENV", "development"),
		HTTPAddr:         env("HTTP_ADDR", ":8090"),
		MetricsAddr:      env("METRICS_ADDR", ":9464"),
		PublicURL:        env("PUBLIC_URL", "http://localhost:5174"),
		DatabaseURL:      env("DATABASE_URL", "postgres://looksmax_app:app@localhost:5433/looksmax?sslmode=disable"),
		DatabaseOwnerURL: env("DATABASE_OWNER_URL", "postgres://looksmax_owner:owner@localhost:5433/looksmax?sslmode=disable"),
		JWTSecret:        env("JWT_SECRET", ""),
		AccessTokenTTL:   envDuration("ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:  envDuration("REFRESH_TOKEN_TTL", 30*24*time.Hour),
		S3Endpoint:       env("S3_ENDPOINT", "localhost:9100"),
		S3AccessKey:      env("S3_ACCESS_KEY", "looksmax"),
		S3SecretKey:      env("S3_SECRET_KEY", "looksmax-secret"),
		S3Bucket:         env("S3_BUCKET", "looksmax"),
		S3UseSSL:         envBool("S3_USE_SSL", false),
		S3PublicEndpoint: env("S3_PUBLIC_ENDPOINT", ""),
		S3PublicUseSSL:   envBool("S3_PUBLIC_USE_SSL", true),
		S3Region:         env("S3_REGION", "us-east-1"),
		LLM: LLMConfig{
			Provider:           env("LLM_PROVIDER", "anthropic"),
			BaseURL:            env("LLM_BASE_URL", ""),
			APIKey:             env("LLM_API_KEY", ""),
			Model:              env("LLM_MODEL", "claude-opus-5-5"),
			ModelOverrides:     parseMap(env("LLM_MODEL_OVERRIDES", "")),
			StructuredMode:     env("LLM_STRUCTURED_MODE", "native"),
			VisionCoords:       env("LLM_VISION_COORDS", "pixels"),
			AnthropicFallback:  envBool("LLM_ANTHROPIC_FALLBACKS", false),
			RequestTimeout:     envDuration("LLM_REQUEST_TIMEOUT", 5*time.Minute),
			InputPricePerMTok:  envFloat("LLM_INPUT_PRICE_PER_MTOK", 4.0),
			OutputPricePerMTok: envFloat("LLM_OUTPUT_PRICE_PER_MTOK", 20.0),
		},
		Embedding: EmbeddingConfig{
			BaseURL:        env("EMBEDDING_BASE_URL", "https://api.openai.com/v1"),
			APIKey:         env("EMBEDDING_API_KEY", ""),
			Model:          env("EMBEDDING_MODEL", "text-embedding-3-small"),
			Dim:            envInt("EMBEDDING_DIM", 1024),
			SendDimensions: envBool("EMBEDDING_SEND_DIMENSIONS", true),
		},
		ImageGen: ImageGenConfig{
			BaseURL: env("IMAGEGEN_BASE_URL", "https://openrouter.ai/api/v1"),
			APIKey:  env("IMAGEGEN_API_KEY", ""),
			Model:   env("IMAGEGEN_MODEL", "google/gemini-3.1-flash-image"),
		},
		AIDailyQuota:  envInt("AI_DAILY_QUOTA", 200),
		WorkerCount:   envInt("WORKER_COUNT", 4),
		WorkerEnabled: envBool("WORKER_ENABLED", true),
	}
	if c.JWTSecret == "" {
		if c.Env == "production" {
			return c, fmt.Errorf("JWT_SECRET is required in production")
		}
		c.JWTSecret = "dev-insecure-secret-change-me"
	}
	if c.Embedding.Dim != 1024 {
		return c, fmt.Errorf("EMBEDDING_DIM=%d but the database schema uses vector(1024); add a migration before changing it", c.Embedding.Dim)
	}
	switch c.LLM.Provider {
	case "anthropic", "openai":
	default:
		return c, fmt.Errorf("LLM_PROVIDER must be anthropic or openai, got %q", c.LLM.Provider)
	}
	return c, nil
}

func (c Config) IsProduction() bool { return c.Env == "production" }

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v, err := strconv.ParseFloat(os.Getenv(key), 64); err == nil {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

// parseMap parses "a:b,c:d" into a map.
func parseMap(s string) map[string]string {
	out := map[string]string{}
	for _, pair := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(pair), ":")
		if ok && k != "" {
			out[k] = v
		}
	}
	return out
}
