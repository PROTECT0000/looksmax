// Command seed upserts the shared catalogs (foods, hairstyles, exercises, skincare products) from backend/seed/*.json
// by slug using the owner role, then embeds rows that lack an embedding when an embedding provider is configured.
//
//	seed [-dir ./seed] [-skip-embed]
//
// With -demo it instead (re)creates three demo accounts with ~60 days of history ending today (see demo.go).
// The catalogs must already be seeded. No LLM or embedding API is called.
//
//	seed -demo [-demo-password ...] [-demo-domain looksmax.app] [-demo-days 60] [-demo-force]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"

	"looksmax/internal/config"
	"looksmax/internal/db"
	"looksmax/internal/llm"
	"looksmax/internal/vectorsearch"
)

type food struct {
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	LocalName       string   `json:"local_name"`
	Aliases         []string `json:"aliases"`
	Category        string   `json:"category"`
	Kcal            float64  `json:"kcal_per_100g"`
	Protein         float64  `json:"protein_per_100g"`
	Carbs           float64  `json:"carbs_per_100g"`
	Fat             float64  `json:"fat_per_100g"`
	Fiber           float64  `json:"fiber_per_100g"`
	Sugar           *float64 `json:"sugar_per_100g"`
	SodiumMg        *float64 `json:"sodium_mg_per_100g"`
	DefaultServingG float64  `json:"default_serving_g"`
	ServingLabel    string   `json:"serving_label"`
}

type hairstyle struct {
	Slug         string          `json:"slug"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	FaceShapes   []string        `json:"face_shapes"`
	HairTextures []string        `json:"hair_textures"`
	Lengths      []string        `json:"lengths"`
	Maintenance  string          `json:"maintenance"`
	Barber       json.RawMessage `json:"barber_instructions"`
	Styling      string          `json:"styling"`
	Tags         []string        `json:"tags"`
}

type exercise struct {
	Slug              string   `json:"slug"`
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	Category          string   `json:"category"`
	PrimaryMuscles    []string `json:"primary_muscles"`
	SecondaryMuscles  []string `json:"secondary_muscles"`
	Equipment         []string `json:"equipment"`
	Level             string   `json:"level"`
	Cues              []string `json:"cues"`
	Contraindications []string `json:"contraindications"`
	MET               float64  `json:"met"`
	Tags              []string `json:"tags"`
}

type product struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Brand       string   `json:"brand"`
	Category    string   `json:"category"`
	PriceTier   string   `json:"price_tier"`
	Ingredients []string `json:"ingredients"`
	Actives     []string `json:"actives"`
	Description string   `json:"description"`
	Rx          bool     `json:"rx"`
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	dir := flag.String("dir", "seed", "directory with foods.json, hairstyles.json, exercises.json, skincare_products.json")
	skipEmbed := flag.Bool("skip-embed", false, "do not compute embeddings")
	demo := flag.Bool("demo", false, "seed the demo accounts (after the catalogs) instead of the catalogs")
	demoPassword := flag.String("demo-password", envOr("DEMO_PASSWORD", defaultDemoPass), "password of every demo account (env DEMO_PASSWORD)")
	demoDomain := flag.String("demo-domain", envOr("DEMO_EMAIL_DOMAIN", defaultDemoDomain), "email domain of the demo accounts (env DEMO_EMAIL_DOMAIN)")
	demoDays := flag.Int("demo-days", defaultDemoHistory, "days of history to generate, ending today (Asia/Jakarta)")
	demoForce := flag.Bool("demo-force", false, "also delete and recreate accounts with a demo email that were not created by the demo seeder")
	flag.Parse()
	if *demo {
		if err := runDemo(context.Background(), demoOptions{Password: *demoPassword, Domain: *demoDomain, Days: *demoDays, Force: *demoForce}); err != nil {
			slog.Error("demo seed failed", "err", err)
			os.Exit(1)
		}
		return
	}
	if err := run(context.Background(), *dir, *skipEmbed); err != nil {
		slog.Error("seed failed", "err", err)
		os.Exit(1)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func load[T any](dir, name string) ([]T, error) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	var out []T
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

func nn(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func run(ctx context.Context, dir string, skipEmbed bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	database, err := db.Open(ctx, cfg.DatabaseOwnerURL)
	if err != nil {
		return err
	}
	defer database.Close()

	foods, err := load[food](dir, "foods.json")
	if err != nil {
		return err
	}
	hairs, err := load[hairstyle](dir, "hairstyles.json")
	if err != nil {
		return err
	}
	exs, err := load[exercise](dir, "exercises.json")
	if err != nil {
		return err
	}
	prods, err := load[product](dir, "skincare_products.json")
	if err != nil {
		return err
	}

	err = database.WithSystemTx(ctx, func(tx pgx.Tx) error {
		// Embeddings are cleared only when the embedded text changes.
		for _, f := range foods {
			if _, err := tx.Exec(ctx, `INSERT INTO foods (slug, name, local_name, aliases, category, kcal_per_100g, protein_per_100g, carbs_per_100g,
					fat_per_100g, fiber_per_100g, sugar_per_100g, sodium_mg_per_100g, default_serving_g, serving_label, source)
				VALUES ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, 'seed')
				ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name, local_name = EXCLUDED.local_name, aliases = EXCLUDED.aliases,
					category = EXCLUDED.category, kcal_per_100g = EXCLUDED.kcal_per_100g, protein_per_100g = EXCLUDED.protein_per_100g,
					carbs_per_100g = EXCLUDED.carbs_per_100g, fat_per_100g = EXCLUDED.fat_per_100g, fiber_per_100g = EXCLUDED.fiber_per_100g,
					sugar_per_100g = EXCLUDED.sugar_per_100g, sodium_mg_per_100g = EXCLUDED.sodium_mg_per_100g,
					default_serving_g = EXCLUDED.default_serving_g, serving_label = EXCLUDED.serving_label,
					embedding = CASE WHEN (foods.name, foods.local_name, foods.aliases, foods.category) IS NOT DISTINCT FROM
						(EXCLUDED.name, EXCLUDED.local_name, EXCLUDED.aliases, EXCLUDED.category) THEN foods.embedding END`,
				f.Slug, f.Name, f.LocalName, nn(f.Aliases), f.Category, f.Kcal, f.Protein, f.Carbs, f.Fat, f.Fiber, f.Sugar, f.SodiumMg, f.DefaultServingG, f.ServingLabel); err != nil {
				return fmt.Errorf("food %s: %w", f.Slug, err)
			}
		}
		for _, h := range hairs {
			if len(h.Barber) == 0 {
				h.Barber = json.RawMessage("{}")
			}
			if _, err := tx.Exec(ctx, `INSERT INTO hairstyles (slug, name, description, face_shapes, hair_textures, lengths, maintenance, barber_instructions, styling, tags)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
				ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description, face_shapes = EXCLUDED.face_shapes,
					hair_textures = EXCLUDED.hair_textures, lengths = EXCLUDED.lengths, maintenance = EXCLUDED.maintenance,
					barber_instructions = EXCLUDED.barber_instructions, styling = EXCLUDED.styling, tags = EXCLUDED.tags,
					embedding = CASE WHEN (hairstyles.name, hairstyles.description, hairstyles.face_shapes, hairstyles.hair_textures, hairstyles.lengths, hairstyles.maintenance, hairstyles.tags)
						IS NOT DISTINCT FROM (EXCLUDED.name, EXCLUDED.description, EXCLUDED.face_shapes, EXCLUDED.hair_textures, EXCLUDED.lengths, EXCLUDED.maintenance, EXCLUDED.tags)
						THEN hairstyles.embedding END`,
				h.Slug, h.Name, h.Description, nn(h.FaceShapes), nn(h.HairTextures), nn(h.Lengths), h.Maintenance, h.Barber, h.Styling, nn(h.Tags)); err != nil {
				return fmt.Errorf("hairstyle %s: %w", h.Slug, err)
			}
		}
		for _, e := range exs {
			if _, err := tx.Exec(ctx, `INSERT INTO exercises (slug, name, description, category, primary_muscles, secondary_muscles, equipment, level, cues, contraindications, met, tags)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
				ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description, category = EXCLUDED.category,
					primary_muscles = EXCLUDED.primary_muscles, secondary_muscles = EXCLUDED.secondary_muscles, equipment = EXCLUDED.equipment,
					level = EXCLUDED.level, cues = EXCLUDED.cues, contraindications = EXCLUDED.contraindications, met = EXCLUDED.met, tags = EXCLUDED.tags,
					embedding = CASE WHEN (exercises.name, exercises.description, exercises.category, exercises.primary_muscles, exercises.secondary_muscles, exercises.equipment, exercises.level, exercises.tags)
						IS NOT DISTINCT FROM (EXCLUDED.name, EXCLUDED.description, EXCLUDED.category, EXCLUDED.primary_muscles, EXCLUDED.secondary_muscles, EXCLUDED.equipment, EXCLUDED.level, EXCLUDED.tags)
						THEN exercises.embedding END`,
				e.Slug, e.Name, e.Description, e.Category, nn(e.PrimaryMuscles), nn(e.SecondaryMuscles), nn(e.Equipment), e.Level, nn(e.Cues), nn(e.Contraindications), e.MET, nn(e.Tags)); err != nil {
				return fmt.Errorf("exercise %s: %w", e.Slug, err)
			}
		}
		for _, p := range prods {
			if _, err := tx.Exec(ctx, `INSERT INTO skincare_products (slug, name, brand, category, price_tier, ingredients, actives, description, rx)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name, brand = EXCLUDED.brand, category = EXCLUDED.category, price_tier = EXCLUDED.price_tier,
					ingredients = EXCLUDED.ingredients, actives = EXCLUDED.actives, description = EXCLUDED.description, rx = EXCLUDED.rx,
					embedding = CASE WHEN (skincare_products.name, skincare_products.brand, skincare_products.category, skincare_products.actives)
						IS NOT DISTINCT FROM (EXCLUDED.name, EXCLUDED.brand, EXCLUDED.category, EXCLUDED.actives) THEN skincare_products.embedding END`,
				p.Slug, p.Name, p.Brand, p.Category, p.PriceTier, nn(p.Ingredients), nn(p.Actives), p.Description, p.Rx); err != nil {
				return fmt.Errorf("product %s: %w", p.Slug, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	slog.Info("catalogs upserted", "foods", len(foods), "hairstyles", len(hairs), "exercises", len(exs), "skincare_products", len(prods))

	if skipEmbed || !cfg.Embedding.Enabled() {
		slog.Info("embeddings skipped (EMBEDDING_API_KEY not set or -skip-embed); search uses full-text + trigram")
		return nil
	}
	emb, err := llm.NewEmbedder(cfg.Embedding)
	if err != nil {
		return err
	}
	if emb == nil {
		return nil
	}
	return vectorsearch.New(emb, slog.Default()).Backfill(ctx, database)
}
