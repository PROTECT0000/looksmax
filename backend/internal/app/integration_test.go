//go:build integration

// Integration test of the domain modules against the docker-compose Postgres (migrated + seeded), with an
// in-memory object store and a scripted fake LLM. Run:
//
//	LOOKSMAX_TEST_DATABASE_URL=postgres://looksmax_app:app@localhost:5433/looksmax?sslmode=disable \
//	  env -u GOROOT go test -tags integration -run TestDomainFlow -v ./internal/app/
package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/analytics"
	"looksmax/internal/config"
	"looksmax/internal/db"
	"looksmax/internal/httpx"
	"looksmax/internal/jobs"
	"looksmax/internal/llm"
	"looksmax/internal/llm/llmtest"
)

// memStore is an in-memory storage.Store.
type memStore struct {
	mu   sync.Mutex
	objs map[string][]byte
}

func (m *memStore) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	b, err := io.ReadAll(r)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objs[key] = b
	return err
}
func (m *memStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.objs[key]
	if !ok {
		return nil, fmt.Errorf("not found: %s", key)
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}
func (m *memStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objs, key)
	return nil
}
func (m *memStore) DeletePrefix(_ context.Context, prefix string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.objs {
		if strings.HasPrefix(k, prefix) {
			delete(m.objs, k)
		}
	}
	return nil
}
func (m *memStore) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "mem://" + key, nil
}

type uuidVerifier struct{}

func (uuidVerifier) VerifyAccessToken(token string) (uuid.UUID, string, error) {
	id, err := uuid.Parse(token)
	return id, "en", err
}

var (
	refLine   = regexp.MustCompile(`(?m)^(e\d+) \| [^|]+ \| (\w+) \|.*level (\w+)`)
	foodLine  = regexp.MustCompile(`(?m)^(f\d+) \| [^|]+ \| [^|]+ \| [^|]+ \| per 100 g: (\d+) kcal`)
	targetRe  = regexp.MustCompile(`Daily targets: (\d+) kcal`)
	daysRe    = regexp.MustCompile(`Training days per week: (\d+)`)
	productRe = regexp.MustCompile(`(?m)^(p\d+) \|`)
)

func lastUserText(req llm.Request) string {
	if len(req.Messages) == 0 {
		return ""
	}
	return req.Messages[len(req.Messages)-1].Text()
}

func fakeHandler(req llm.Request) (*llm.Response, error) {
	j := llmtest.JSON
	switch req.Task {
	case "classifier":
		return j(map[string]any{"categories": []string{}, "rationale": ""}), nil
	case "summarize":
		return llmtest.Text("Earlier we discussed skincare."), nil
	case "face_quality":
		return j(map[string]any{"ok": true, "photos": []any{map[string]any{"photo_index": 0, "usable": true, "issues": []string{}}}, "guidance": ""}), nil
	case "face_observe":
		pt := func(n string, x, y float64) map[string]any { return map[string]any{"name": n, "x": x, "y": y} }
		return j(map[string]any{"face_shape": "oval",
			"observations": map[string]string{"jawline": "defined", "cheekbones": "medium", "symmetry": "balanced", "skin": "mild acne", "hair": "short", "grooming": "tidy", "leanness": "lean", "posture": ""},
			"photos": []any{map[string]any{"photo_index": 0,
				"landmarks":    []any{pt("hairline", 400, 150), pt("glabella", 400, 380), pt("nose_base", 400, 600), pt("chin", 400, 850), pt("cheekbone_left", 250, 450), pt("cheekbone_right", 550, 450)},
				"skin_markers": []any{map[string]any{"type": "acne", "box": []float64{300, 300, 340, 340}, "note": "small papule"}}}}}), nil
	case "face_review":
		return j(map[string]any{"scores": map[string]float64{"overall": 6.4, "potential": 7.6, "skin": 5.8, "jawline": 6.5, "hair": 6, "grooming": 6.2, "facial_leanness": 6.8, "symmetry": 7},
			"summary": "Solid base with clear wins available.", "strengths": []any{map[string]string{"title": "Symmetry", "detail": "Balanced features"}},
			"improvements": []any{
				map[string]any{"area": "skin", "title": "Daily sunscreen", "detail": "SPF 30 every morning", "kind": "softmax", "priority": 1, "timeframe": "4 weeks"},
				map[string]any{"area": "hair", "title": "Textured crop", "detail": "Ask for a low taper", "kind": "softmax", "priority": 2, "timeframe": "1 week"}},
			"quick_wins": []string{"Trim eyebrows"}}), nil
	case "plan_builder":
		t := func(module, title, slot string) map[string]any {
			return map[string]any{"module": module, "title": title, "description": "Do it.", "slot": slot, "schedule": map[string]any{"type": "daily"}, "xp": 10}
		}
		return j(map[string]any{"summary": map[string]any{"headline": "Glow up", "focus": []string{"skin"}, "notes": "Be consistent."},
			"tasks": []any{t("skin", "Sunscreen", "am"), t("skin", "Night cleanse", "pm"), t("lifestyle", "Water 2L", "anytime"), t("nutrition", "Protein target", "anytime")}}), nil
	case "hair_recommend":
		s := func(ref string) map[string]any {
			return map[string]any{"hairstyle_ref": ref, "why": "Suits an oval face.", "fit_score": 8, "styling": "Matte paste.",
				"barber_card": map[string]string{"summary": "s", "top": "5 cm", "sides": "#2", "back": "#2", "fade": "low", "clipper_guard": "2", "finish": "textured", "ask_for": "A low taper textured crop."}}
		}
		return j(map[string]any{"styles": []any{s("h1"), s("h2"), s("h3")}, "routine": []any{map[string]string{"title": "Wash", "detail": "Mild shampoo", "frequency": "3x per week"}}, "hairline_note": ""}), nil
	case "skincare_routine":
		st := func(cat, name string) map[string]any {
			return map[string]any{"category": cat, "name": name, "product_ref": "", "instructions": "Apply.", "frequency": "daily"}
		}
		ref := ""
		if m := productRe.FindStringSubmatch(lastUserText(req)); m != nil {
			ref = m[1]
		}
		am := []any{st("cleanser", "Gentle cleanser"), st("moisturizer", "Light moisturizer"), st("sunscreen", "SPF 50")}
		am[0].(map[string]any)["product_ref"] = ref
		return j(map[string]any{"am": am, "pm": []any{st("cleanser", "Gentle cleanser"), st("moisturizer", "Night cream")}, "notes": "Patch test."}), nil
	case "workout_builder":
		days := 3
		if m := daysRe.FindStringSubmatch(req.System); m != nil {
			days, _ = strconv.Atoi(m[1])
		}
		var refs []string
		for _, m := range refLine.FindAllStringSubmatch(lastUserText(req), -1) {
			if m[2] == "strength" && m[3] == "beginner" {
				refs = append(refs, m[1])
			}
		}
		var out []any
		for d := 0; d < days; d++ {
			var ex []any
			for k := 0; k < 3; k++ {
				ex = append(ex, map[string]any{"exercise_ref": refs[(d*3+k)%len(refs)], "sets": 2, "reps_min": 8, "reps_max": 12, "rpe": 7, "rest_seconds": 90, "notes": ""})
			}
			out = append(out, map[string]any{"day_index": d, "name": fmt.Sprintf("Day %d", d+1), "weekday": []int{1, 3, 5, 6, 7, 2}[d], "exercises": ex})
		}
		return j(map[string]any{"name": "Starter", "goal": "v_taper", "weeks": 4, "notes": "Warm up.", "days": out}), nil
	case "meal_planner":
		target := 2000.0
		if m := targetRe.FindStringSubmatch(req.System); m != nil {
			target, _ = strconv.ParseFloat(m[1], 64)
		}
		ref, kcal := "", 0.0
		for _, m := range foodLine.FindAllStringSubmatch(lastUserText(req), -1) {
			k, _ := strconv.ParseFloat(m[2], 64)
			if k >= 120 {
				ref, kcal = m[1], k
				break
			}
		}
		grams := target / 4 / kcal * 100
		var days []any
		for d := 0; d < 7; d++ {
			var meals []any
			for _, meal := range []string{"breakfast", "lunch", "dinner", "snack"} {
				meals = append(meals, map[string]any{"meal": meal, "name": "Meal", "description": "Tasty.", "items": []any{map[string]any{"food_ref": ref, "grams": grams}}})
			}
			days = append(days, map[string]any{"day_index": d, "meals": meals})
		}
		return j(map[string]any{"days": days, "tips": []string{"Drink water."}}), nil
	case "food_parse_text":
		est := map[string]float64{"kcal": 150, "protein_g": 8, "carbs_g": 15, "fat_g": 6, "fiber_g": 1, "sugar_g": 2, "sodium_mg": 450}
		return j(map[string]any{"items": []any{
			map[string]any{"name": "Fried rice", "local_name": "nasi goreng", "quantity": "1 plate", "grams": 250, "est_per_100g": est},
			map[string]any{"name": "Zorblax stew", "local_name": "", "quantity": "1 bowl", "grams": 200, "est_per_100g": est}}}), nil
	case "food_detect", "food_detect_region":
		est := map[string]float64{"kcal": 180, "protein_g": 6, "carbs_g": 25, "fat_g": 6, "fiber_g": 1, "sugar_g": 2, "sodium_mg": 480}
		name, local := "Fried rice", "nasi goreng"
		if req.Task == "food_detect_region" {
			name, local = "Fried egg", "telur ceplok"
		}
		return j(map[string]any{"is_food": true, "reject_reason": "", "items": []any{map[string]any{"name": name, "local_name": local, "box": []float64{100, 100, 500, 500},
			"grams": 250, "household": "1 plate", "cooking": "fried", "hidden_calories": []string{"oil"}, "confidence": 0.8, "est_per_100g": est}}}), nil
	case "product_scan":
		return j(map[string]any{"is_label": true, "reject_reason": "", "name": "Test Retinol Serum " + uuid.NewString()[:6], "brand": "", "category": "serum",
			"ingredients": []any{map[string]any{"name": "Aqua", "box": []float64{10, 10, 100, 30}}, map[string]any{"name": "Retinol", "box": []float64{10, 40, 100, 60}}},
			"fit":         map[string]any{"score": 7, "summary": "Good for aging concerns.", "good": []string{"Retinol"}, "watch": []string{}}}), nil
	case "memory_extract":
		return j(map[string]any{"memories": []any{map[string]any{"kind": "preference", "content": "Likes spicy food", "importance": 3}}}), nil
	case "coach":
		last := req.Messages[len(req.Messages)-1]
		for _, b := range last.Blocks {
			if b.Type == llm.BlockToolResult && b.ToolResult.ToolUseID == "t-log" {
				return llmtest.ToolCall(llmtest.Use("t-plan", "propose_plan_change", map[string]any{
					"changes": []any{map[string]any{"op": "add", "task": map[string]any{"module": "lifestyle", "title": "Evening walk", "description": "20 minutes",
						"slot": "pm", "schedule": map[string]any{"type": "weekly", "days": []int{2, 4}}, "xp": 15}}},
					"reason": "More steps."})), nil
			}
			if b.Type == llm.BlockToolResult && b.ToolResult.ToolUseID == "t-plan" {
				return llmtest.Text("Your meal is ready to review and I proposed an evening walk."), nil
			}
		}
		return llmtest.ToolCall(
			llmtest.Use("t-tasks", "get_today_tasks", map[string]any{}),
			llmtest.Use("t-log", "prepare_food_log", map[string]any{"meal": "lunch", "items": []any{map[string]any{"name": "nasi goreng", "grams": 200}}}),
		), nil
	}
	return nil, fmt.Errorf("unexpected task %q", req.Task)
}

type client struct {
	t     *testing.T
	srv   *httptest.Server
	token string
}

func (c *client) do(method, path string, body any) (int, []byte) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.srv.URL+"/api"+path, rd)
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func (c *client) must(method, path string, body any, want int) map[string]any {
	c.t.Helper()
	code, out := c.do(method, path, body)
	if code != want {
		c.t.Fatalf("%s %s = %d, want %d: %s", method, path, code, want, out)
	}
	var v map[string]any
	_ = json.Unmarshal(out, &v)
	return v
}

func (c *client) mustList(method, path string, body any, want int) []any {
	c.t.Helper()
	code, out := c.do(method, path, body)
	if code != want {
		c.t.Fatalf("%s %s = %d, want %d: %s", method, path, code, want, out)
	}
	var v []any
	if err := json.Unmarshal(out, &v); err != nil {
		c.t.Fatalf("%s %s: not a list: %s", method, path, out)
	}
	return v
}

func (c *client) upload(kind string, w, h int) string {
	c.t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, x%h, color.RGBA{200, 120, 90, 255})
	}
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("kind", kind)
	fw, _ := mw.CreateFormFile("file", "x.png")
	_, _ = fw.Write(pngBuf.Bytes())
	_ = mw.Close()
	req, _ := http.NewRequest("POST", c.srv.URL+"/api/photos", &body)
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 201 {
		c.t.Fatalf("upload %d: %s", resp.StatusCode, out)
	}
	var p map[string]any
	_ = json.Unmarshal(out, &p)
	return p["id"].(string)
}

// sse posts and returns the events (type, data) of the stream.
func (c *client) sse(path string, body any) [][2]string {
	c.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", c.srv.URL+"/api"+path, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		out, _ := io.ReadAll(resp.Body)
		c.t.Fatalf("sse %s = %d: %s", path, resp.StatusCode, out)
	}
	var events [][2]string
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<22)
	var ev string
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "event: "); ok {
			ev = v
		} else if v, ok := strings.CutPrefix(line, "data: "); ok {
			events = append(events, [2]string{ev, v})
		}
	}
	return events
}

func (c *client) waitJob(id string) map[string]any {
	c.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		j := c.must("GET", "/jobs/"+id, nil, 200)
		switch j["status"] {
		case "succeeded":
			return j
		case "failed":
			c.t.Fatalf("job %s failed: %v", id, j["error"])
		}
		time.Sleep(200 * time.Millisecond)
	}
	c.t.Fatalf("job %s timed out", id)
	return nil
}

func TestDomainFlow(t *testing.T) {
	url := os.Getenv("LOOKSMAX_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("LOOKSMAX_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	database, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	fake := llmtest.New()
	fake.Handler = fakeHandler
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	store := &memStore{objs: map[string][]byte{}}
	cfg := config.Config{WorkerCount: 2, WorkerEnabled: true, LLM: config.LLMConfig{VisionCoords: "pixels"}}
	reg := agent.NewRegistry()
	d := &Deps{Cfg: cfg, DB: database, Store: store, LLM: fake, Tracker: analytics.Noop{}, Registry: reg, Logger: logger}
	RegisterTools(reg, d)
	d.Runner = agent.NewRunner(agent.RunnerDeps{LLM: fake, DB: database, Registry: reg, Profiles: Profiles(), Logger: logger,
		LoadImage: d.Services().Media.LoadImage})
	if err := StartWorkers(ctx, d); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		api.Group(func(p chi.Router) {
			p.Use(httpx.RequireAuth(uuidVerifier{}))
			Mount(p, d)
		})
	})
	srv := httptest.NewServer(r)
	defer srv.Close()

	var uid uuid.UUID
	err = database.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT auth_create_user($1, 'x', 'Tester', 'en')`, "it-"+uuid.NewString()+"@example.com").Scan(&uid)
	})
	if err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, srv: srv, token: uid.String()}

	// Onboarding
	c.must("PUT", "/onboarding/steps/1", map[string]any{"locale": "en", "age_confirmed": true, "consents": map[string]any{"disclaimer": true, "photo_storage": true}}, 200)
	code, out := c.do("PUT", "/onboarding/steps/2", map[string]any{"sex": "male", "birth_date": "2012-01-01", "height_cm": 175, "weight_kg": 70, "activity_level": "moderate"})
	if code != 422 || !strings.Contains(string(out), "18") {
		t.Fatalf("minor must be rejected: %d %s", code, out)
	}
	c.must("PUT", "/onboarding/steps/2", map[string]any{"sex": "male", "birth_date": "1996-05-01", "height_cm": 175, "weight_kg": 70, "activity_level": "moderate"}, 200)
	c.must("PUT", "/onboarding/steps/3", map[string]any{"focus_areas": []string{"face", "skin", "hair", "body", "nutrition"}, "primary_goal": "lose fat", "daily_minutes": 20, "budget_tier": "low",
		"fitness": map[string]any{"level": "beginner", "days_per_week": 3, "session_minutes": 45, "equipment": []string{"dumbbells", "bench"}, "injuries": []string{"knee"},
			"parq": map[string]bool{"chest_pain": false, "dizziness": false, "heart_condition": false, "joint_problem": false, "blood_pressure_medication": false, "other_reason": false}}}, 200)
	s4 := c.must("PUT", "/onboarding/steps/4", map[string]any{"answers": map[string]int{"shine_midday": 4, "tightness_after_wash": 1, "breakouts": 3, "sensitivity": 1, "flaking": 1, "pores": 4}, "concerns": []string{"acne"}}, 200)
	if s4["data"].(map[string]any)["skin"].(map[string]any)["skin_type"] != "oily" {
		t.Fatalf("skin type: %v", s4["data"])
	}
	c.must("PUT", "/onboarding/steps/5", map[string]any{"texture": "straight", "length": "short", "density": "thick", "concerns": []string{}}, 200)
	c.must("PUT", "/onboarding/steps/6", map[string]any{"sleep_hours": 7, "water_liters": 2, "smoking": false, "diet": map[string]any{"halal": true, "vegetarian": false, "allergies": []string{}}}, 200)
	front, side := c.upload("face_front", 800, 1000), c.upload("face_side", 800, 1000)
	st7 := c.must("PUT", "/onboarding/steps/7", map[string]any{"photos": map[string]any{"front": front, "side": side}}, 200)
	if st7["step"].(float64) != 7 {
		t.Fatalf("step %v", st7["step"])
	}
	job := c.must("POST", "/onboarding/complete", nil, 202)
	res := c.waitJob(job["job_id"].(string))
	result := res["result"].(map[string]any)
	if result["plan_id"] == nil || result["analysis_id"] == nil || len(result["failed_steps"].([]any)) != 0 {
		t.Fatalf("baseline result %v", result)
	}
	if res["progress"].(map[string]any)["stage"] != "done" {
		t.Fatalf("progress %v", res["progress"])
	}

	// Analysis + annotations
	an := c.must("GET", "/analyses/"+result["analysis_id"].(string), nil, 200)
	if an["status"] != "succeeded" || an["scores"].(map[string]any)["overall"].(float64) != 6.4 {
		t.Fatalf("analysis %v", an)
	}
	anns := an["annotations"].(map[string]any)[front].([]any)
	if len(anns) < 5 {
		t.Fatalf("annotations %v", anns)
	}
	c.mustList("GET", "/analyses?kind=face", nil, 200)
	cmp := c.must("GET", "/analyses/compare?a="+result["analysis_id"].(string)+"&b="+result["analysis_id"].(string), nil, 200)
	if cmp["delta"].(map[string]any)["overall"].(float64) != 0 {
		t.Fatalf("compare %v", cmp["delta"])
	}

	// Plan, tasks, dashboard
	plan := c.must("GET", "/plans/active", nil, 200)
	tasks := plan["tasks"].([]any)
	if len(tasks) < 5 { // 4 generated + workout days
		t.Fatalf("plan tasks %v", tasks)
	}
	today := c.must("GET", "/tasks/today", nil, 200)
	firstTask := today["tasks"].([]any)[0].(map[string]any)["id"].(string)
	prog := c.must("POST", "/tasks/"+firstTask+"/complete", map[string]any{}, 200)
	if prog["xp"].(float64) != 10 || prog["level_progress"] == nil {
		t.Fatalf("complete %v", prog)
	}
	c.must("POST", "/tasks/"+firstTask+"/complete", map[string]any{}, 200) // idempotent
	if p := c.must("GET", "/tasks/today", nil, 200); p["xp"].(float64) != 10 {
		t.Fatalf("idempotent completion %v", p["xp"])
	}
	c.must("DELETE", "/tasks/"+firstTask+"/complete", nil, 200)
	dash := c.must("GET", "/dashboard", nil, 200)
	if len(dash["insights"].(map[string]any)) != 7 {
		t.Fatalf("dashboard %v", dash)
	}
	if len(dash["insights"].(map[string]any)["habit_grid"].(map[string]any)["days"].([]any)) != 35 {
		t.Fatal("habit grid days")
	}
	c.must("PUT", "/dashboard/layout", map[string]any{"layout": []string{"calories", "tasks"}}, 200)
	if d := c.must("GET", "/dashboard", nil, 200); len(d["insights"].(map[string]any)) != 2 {
		t.Fatalf("layout %v", d["layout"])
	}

	// Nutrition
	tg := c.must("GET", "/nutrition/targets", nil, 200)
	if tg["goal"] != "lose" || tg["calories"].(float64) < 1500 {
		t.Fatalf("targets %v", tg)
	}
	c.must("POST", "/nutrition/targets/recompute", map[string]any{"goal": "maintain"}, 200)
	foods := c.mustList("GET", "/foods/search?q=nasgor", nil, 200)
	if len(foods) == 0 || !strings.Contains(strings.ToLower(fmt.Sprint(foods[0])), "goreng") {
		t.Fatalf("food search nasgor: %v", foods)
	}
	tl := c.must("POST", "/nutrition/logs/text", map[string]any{"text": "nasi goreng + zorblax stew", "meal": "lunch"}, 201)
	items := tl["items"].([]any)
	if items[0].(map[string]any)["estimated"] != false || items[1].(map[string]any)["estimated"] != true {
		t.Fatalf("text log items %v", items)
	}
	ml := c.must("POST", "/nutrition/logs", map[string]any{"meal": "dinner", "items": []any{map[string]any{"name": "tempe goreng", "grams": 100}}}, 201)
	day := c.must("GET", "/nutrition/day", nil, 200)
	if len(day["logs"].([]any)) != 2 {
		t.Fatalf("day logs %v", day["logs"])
	}
	c.must("DELETE", "/nutrition/logs/"+ml["id"].(string), nil, 204)
	c.must("GET", "/nutrition/history?days=14", nil, 200)
	mp := c.must("POST", "/nutrition/meal-plan", nil, 202)
	c.waitJob(mp["job_id"].(string))
	mplan := c.must("GET", "/nutrition/meal-plan", nil, 200)
	if len(mplan["days"].([]any)) != 7 {
		t.Fatalf("meal plan %v", mplan)
	}

	// Food Lens
	foodPhoto := c.upload("food", 1200, 900)
	events := c.sse("/foodlens/scans", map[string]any{"photo_id": foodPhoto})
	if len(events) < 3 || events[len(events)-1][0] != "done" {
		t.Fatalf("food lens events %v", events)
	}
	var done struct {
		Scan struct {
			ID    string `json:"id"`
			Items []struct {
				ID     string    `json:"id"`
				Box    []float64 `json:"box"`
				FoodID *string   `json:"food_id"`
				Grams  float64   `json:"grams"`
			} `json:"items"`
			Totals map[string]float64 `json:"totals"`
		} `json:"scan"`
	}
	_ = json.Unmarshal([]byte(events[len(events)-1][1]), &done)
	if len(done.Scan.Items) != 1 || done.Scan.Items[0].FoodID == nil || done.Scan.Items[0].Box[2] > 0.42 || done.Scan.Items[0].Box[2] < 0.41 {
		t.Fatalf("scan %+v", done.Scan)
	}
	scanID, itemID := done.Scan.ID, done.Scan.Items[0].ID
	rc := c.must("POST", "/foodlens/scans/"+scanID+"/recalc", map[string]any{"items": []any{map[string]any{"id": itemID, "name": "tempe goreng", "grams": 100}}}, 200)
	if rc["totals"].(map[string]any)["kcal"].(float64) == done.Scan.Totals["kcal"] {
		t.Fatal("recalc did not change totals")
	}
	added := c.must("POST", "/foodlens/scans/"+scanID+"/items", map[string]any{"box": []float64{0.5, 0.5, 0.9, 0.9}}, 201)
	if added["name"] != "Fried egg" {
		t.Fatalf("added %v", added)
	}
	fl := c.must("POST", "/foodlens/scans/"+scanID+"/log", map[string]any{"meal": "dinner", "items": []any{}}, 201)
	if len(fl["items"].([]any)) != 2 || fl["source"] != "photo" {
		t.Fatalf("food lens log %v", fl)
	}
	c.must("POST", "/foodlens/scans/"+scanID+"/log", map[string]any{"meal": "dinner", "items": []any{}}, 409)

	// Skincare
	rt := c.must("GET", "/skincare/routine", nil, 200)
	if len(rt["am"].([]any)) != 3 || rt["skin_type"] != "oily" {
		t.Fatalf("routine %v", rt)
	}
	cf := c.must("POST", "/skincare/check-conflicts", map[string]any{"ingredients": []string{"Retinol", "Glycolic Acid"}}, 200)
	if len(cf["conflicts"].([]any)) != 1 {
		t.Fatalf("conflicts %v", cf)
	}
	prods := c.mustList("GET", "/skincare/products?q=niacinamide", nil, 200)
	if len(prods) == 0 {
		t.Fatal("product search")
	}
	c.mustList("GET", "/skincare/products/"+prods[0].(map[string]any)["id"].(string)+"/dupes", nil, 200)
	c.must("PUT", "/skincare/routine/pm", map[string]any{"steps": []any{
		map[string]any{"order": 1, "category": "cleanser", "name": "Cleanser", "instructions": "", "frequency": "daily"},
		map[string]any{"order": 2, "category": "treatment", "name": "Glycolic acid toner", "instructions": "", "frequency": "2-3x_week"}}}, 200)
	scan := c.must("POST", "/skincare/products/scan", map[string]any{"photo_id": c.upload("product", 600, 800)}, 202)
	ps := c.waitJob(scan["job_id"].(string))["result"].(map[string]any)
	if len(ps["conflicts"].([]any)) == 0 || len(ps["annotations"].([]any)) != 2 {
		t.Fatalf("product scan %v", ps)
	}
	c.must("POST", "/skincare/logs", map[string]any{"condition": 3, "notes": "Breakout on chin after dairy"}, 201)
	c.mustList("GET", "/skincare/logs", nil, 200)

	// Hair
	hr := c.must("GET", "/hair/recommendations", nil, 200)
	if len(hr["styles"].([]any)) != 3 {
		t.Fatalf("hair %v", hr)
	}
	styles := c.mustList("GET", "/hair/styles?q=fade&texture=straight", nil, 200)
	c.mustList("GET", "/hair/styles/"+styles[0].(map[string]any)["id"].(string)+"/similar", nil, 200)
	// Try-on preview (offline placeholder editor: no image API key in this config).
	styleID := styles[0].(map[string]any)["id"].(string)
	pj := c.must("POST", "/hair/styles/"+styleID+"/preview", map[string]any{}, 202)
	pres := c.waitJob(pj["job_id"].(string))["result"].(map[string]any)["preview"].(map[string]any)
	if pres["provider"] != "placeholder" || pres["photo"] == nil || pres["source_photo"] == nil {
		t.Fatalf("preview %v", pres)
	}
	pl := c.must("GET", "/hair/previews?style_id="+styleID, nil, 200)
	if pl["provider"] != "placeholder" || len(pl["previews"].([]any)) != 1 {
		t.Fatalf("previews %v", pl)
	}

	// Workout
	pg := c.must("GET", "/workout/program", nil, 200)
	days := pg["days"].([]any)
	if len(days) != 3 {
		t.Fatalf("program %v", pg)
	}
	day0 := days[0].(map[string]any)
	ex0 := day0["exercises"].([]any)[0].(map[string]any)["exercise"].(map[string]any)["id"].(string)
	alts := c.mustList("GET", "/exercises/"+ex0+"/alternatives?equipment=dumbbells,bench&injury=knee", nil, 200)
	if len(alts) > 0 {
		to := alts[0].(map[string]any)["id"].(string)
		code, out := c.do("POST", "/workout/program/days/"+day0["id"].(string)+"/swap", map[string]any{"from_exercise_id": ex0, "to_exercise_id": to})
		if code != 200 && code != 422 {
			t.Fatalf("swap %d %s", code, out)
		}
		if code == 200 {
			ex0 = to
		}
	}
	c.mustList("GET", "/exercises?q=lateral%20raise&equipment=dumbbells", nil, 200)
	sess := c.must("POST", "/workout/sessions", map[string]any{"program_day_id": day0["id"]}, 201)
	sid := sess["id"].(string)
	c.must("GET", "/workout/sessions/active", nil, 200)
	for i := 1; i <= 3; i++ {
		c.must("POST", "/workout/sessions/"+sid+"/sets", map[string]any{"exercise_id": ex0, "set_index": i, "reps": 12, "weight_kg": 20}, 201)
	}
	fin := c.must("POST", "/workout/sessions/"+sid+"/finish", map[string]any{"notes": "good"}, 200)
	if fin["summary"].(map[string]any)["volume_kg"].(float64) != 720 {
		t.Fatalf("finish %v", fin["summary"])
	}
	s2 := c.must("POST", "/workout/sessions", map[string]any{"program_day_id": day0["id"]}, 201)
	sug := s2["exercises"].([]any)[0].(map[string]any)["suggestion"].(map[string]any)
	if sug["note"] != "increase_load" && sug["note"] != "add_reps" {
		t.Fatalf("suggestion %v", sug)
	}
	pr := c.must("POST", "/workout/sessions/"+s2["id"].(string)+"/sets", map[string]any{"exercise_id": ex0, "set_index": 1, "reps": 10, "weight_kg": 30}, 201)
	if pr["pr"] == nil {
		t.Fatalf("expected a PR: %v", pr)
	}
	c.must("DELETE", "/workout/sets/"+pr["set"].(map[string]any)["id"].(string), nil, 204)
	c.must("POST", "/workout/sessions/"+s2["id"].(string)+"/finish", nil, 200)
	c.must("GET", "/workout/history?days=30", nil, 200)
	c.mustList("GET", "/workout/prs", nil, 200)
	gen := c.must("POST", "/workout/program/generate", map[string]any{"days_per_week": 4}, 202)
	c.waitJob(gen["job_id"].(string))

	// Progress
	c.must("POST", "/progress/metrics", map[string]any{"weight_kg": 69.5, "waist_cm": 80}, 204)
	ov := c.must("GET", "/progress/overview", nil, 200)
	if len(ov["metrics"].([]any)) == 0 || len(ov["strength"].([]any)) == 0 {
		t.Fatalf("overview %v", ov)
	}

	// Coach
	conv := c.must("POST", "/coach/conversations", nil, 201)
	cid := conv["id"].(string)
	evs := c.sse("/coach/conversations/"+cid+"/messages", map[string]any{"text": "I had nasi goreng for lunch"})
	var actionID string
	var gotDone bool
	for _, e := range evs {
		if e[0] == "action_proposed" {
			var a map[string]any
			_ = json.Unmarshal([]byte(e[1]), &a)
			actionID, _ = a["action_id"].(string)
		}
		if e[0] == "message_done" {
			gotDone = true
		}
		if e[0] == "error" {
			t.Fatalf("coach error %s", e[1])
		}
	}
	if !gotDone || actionID == "" {
		t.Fatalf("coach events %v", evs)
	}
	msgs := c.mustList("GET", "/coach/conversations/"+cid+"/messages", nil, 200)
	if len(msgs) != 2 || msgs[1].(map[string]any)["text"] == "" {
		t.Fatalf("messages %v", msgs)
	}
	dec := c.must("POST", "/coach/actions/"+actionID, map[string]any{"approve": true}, 200)
	if dec["status"] != "applied" {
		t.Fatalf("decide %v", dec)
	}
	c.must("POST", "/coach/actions/"+actionID, map[string]any{"approve": true}, 409)
	convs := c.mustList("GET", "/coach/conversations", nil, 200)
	if convs[0].(map[string]any)["title"] != "I had nasi goreng for lunch" {
		t.Fatalf("title %v", convs[0])
	}
	// The coach only prepares a meal draft: nothing is logged until the user saves it in Nutrition.
	var coachLogs int
	_ = database.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM food_logs WHERE source = 'coach'`).Scan(&coachLogs)
	})
	if coachLogs != 0 {
		t.Fatalf("coach wrote %d food logs; it must only prepare a draft", coachLogs)
	}
	if raw, _ := json.Marshal(msgs[1]); !bytes.Contains(raw, []byte(`"food_draft"`)) {
		t.Fatalf("assistant message has no food_draft card: %s", raw)
	}

	// Memory
	mem := d.Services().Memory
	_ = database.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		_, err := mem.SaveTx(ctx, tx, uid, "preference", "Prefers morning workouts", 4, map[string]any{"type": "user"})
		return err
	})
	mems := c.mustList("GET", "/memories", nil, 200)
	mid := mems[0].(map[string]any)["id"].(string)
	c.must("PATCH", "/memories/"+mid, map[string]any{"importance": 5}, 200)
	c.must("DELETE", "/memories/"+mid, nil, 204)
	j := d.Services().Jobs
	_ = j
	ex, err := mem.Extract(ctx, jobsJob(uid, cid), nil)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	_ = ex

	// Personal search
	sr := c.mustList("GET", "/search?q=dairy", nil, 200)
	if len(sr) == 0 || sr[0].(map[string]any)["kind"] != "skin_log" {
		t.Fatalf("search %v", sr)
	}
	c.mustList("GET", "/search?q=nasi%20goreng&kinds=food_log", nil, 200)

	// Account deletion
	c.must("DELETE", "/me", nil, 204)
	var n int
	_ = database.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE id = $1`, uid).Scan(&n)
	})
	if n != 0 {
		t.Fatal("user not deleted")
	}
	for k := range store.objs {
		if strings.Contains(k, uid.String()) {
			t.Fatalf("object left: %s", k)
		}
	}
}

func jobsJob(uid uuid.UUID, convID string) jobs.Job {
	return jobs.Job{ID: uuid.New(), UserID: uid, Locale: "en", Kind: "memory_extract", Payload: json.RawMessage(`{"conversation_id":"` + convID + `"}`)}
}
