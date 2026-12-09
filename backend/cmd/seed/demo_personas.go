package main

// Demo personas. Code and comments are English; the user-facing content (plan tasks, routine steps, notes,
// coach conversations, memories) is Indonesian because every demo account uses locale "id", exactly as the
// app would have produced it for these users.

import (
	"looksmax/internal/hair"
	"looksmax/internal/plan"
)

type mealItem struct {
	Slug  string
	Grams float64
}

// mealOption is one plausible meal; the day's grams are scaled together to land near the calorie goal.
type mealOption []mealItem

type mealPools struct {
	Breakfast, Lunch, Dinner, Snack []mealOption
	// Weekend options replace lunch/dinner/snack about half of the time on Saturday and Sunday.
	WeekendLunch, WeekendDinner, WeekendSnack []mealOption
}

type exDef struct {
	Slug                   string
	Sets, RepsMin, RepsMax int
	RPE                    float64
	Rest                   int
	Notes                  string
	StartKG                float64 // 0 = bodyweight
	StepKG                 float64
	MaxJumpKG              float64
}

type dayDef struct {
	Name      string
	Weekday   int
	Exercises []exDef
}

type programDef struct {
	Name, Goal, Notes string
	Weeks             int
	Days              []dayDef
}

type routineStep struct {
	Category, Name, Product, Instructions, Frequency string
	RxAccepted                                       bool
}

// taskDef is a plan task plus how the simulated user completes it: Link ties completion to real activity
// ("log_food" = at least three meals logged, "protein" = protein target reached, "skin_log" = skin log written),
// otherwise P is the daily completion probability.
type taskDef struct {
	Spec plan.TaskSpec
	P    float64
	Link string
}

type planDef struct {
	Summary plan.Summary
	Tasks   []taskDef
}

type exchange struct{ User, Assistant string }

type convDef struct {
	DaysAgo, Hour, Minute int
	Exchanges             []exchange
}

type memDef struct {
	Kind, Content       string
	Importance, DaysAgo int
}

type hairStyleDef struct {
	Slug, Why, Styling string
	Fit                float64
	Card               hair.BarberCard
}

type hairRoutineItem struct {
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Frequency string `json:"frequency"`
}

type persona struct {
	Key, EmailLocal, DisplayName, City string
	Seed                               uint64

	// Onboarding answers (steps 1-6, same bodies as PUT /onboarding/steps/{n}). birth_date is filled at run time.
	Sex           string
	Age           int
	BirthOffset   int // days since the last birthday (> 60 so the age is stable over the history)
	HeightCM      float64
	Activity      string
	Step3, Step4  map[string]any
	Step5, Step6  map[string]any
	StartWeight   float64
	EndWeight     float64
	WeightSD      float64
	WeightEase    float64
	BodyFat       [2]float64 // start, end (weekly measurement)
	Waist         [2]float64 // start, end (0 = not measured)
	KcalFactor    float64    // logged energy relative to the calorie target
	Meals         mealPools
	Program       programDef
	TrainAt       [2]int // hour, minute
	MissWorkout   float64
	GrowthWeek    float64
	MissDay       float64 // share of days without any app use
	AM, PM        []routineStep
	SkinDays      []int
	SkinScore     [2]float64
	SkinNotes     [3][]string // early, middle, late
	Plan1, Plan2  planDef
	HairStyles    []hairStyleDef
	HairRoutine   []hairRoutineItem
	Conversations []convDef
	Memories      []memDef
}

var parqClear = map[string]any{"chest_pain": false, "dizziness": false, "heart_condition": false, "joint_problem": false,
	"blood_pressure_medication": false, "other_reason": false}

func daily() plan.Schedule           { return plan.Schedule{Type: "daily"} }
func weekly(d ...int) plan.Schedule  { return plan.Schedule{Type: "weekly", Days: d} }
func task(module, title, desc, slot string, s plan.Schedule, xp int, p float64, link string) taskDef {
	return taskDef{Spec: plan.TaskSpec{Module: module, Title: title, Description: desc, Slot: slot, Schedule: s, XP: xp}, P: p, Link: link}
}

func m(items ...mealItem) mealOption       { return items }
func f(slug string, grams float64) mealItem { return mealItem{slug, grams} }

func personas() []persona {
	return []persona{rafi(), nadia(), dimas()}
}

// ---------------------------------------------------------------------------
// Rafi: 24, Jakarta, fat loss + jawline/skin, oily acne-prone skin, gym 3x/week.
// ---------------------------------------------------------------------------

func rafi() persona {
	return persona{
		Key: "rafi", EmailLocal: "demo.rafi", DisplayName: "Rafi Pratama", City: "Jakarta", Seed: 240101,
		Sex: "male", Age: 24, BirthOffset: 140, HeightCM: 172, Activity: "light",
		Step3: map[string]any{"focus_areas": []string{"face", "skin", "body", "nutrition"}, "primary_goal": "lose_fat", "daily_minutes": 20, "budget_tier": "low",
			"fitness": map[string]any{"level": "beginner", "days_per_week": 3, "session_minutes": 60, "equipment": []string{"gym"}, "injuries": []string{}, "parq": parqClear}},
		Step4: map[string]any{"answers": map[string]int{"shine_midday": 4, "tightness_after_wash": 1, "breakouts": 4, "sensitivity": 2, "flaking": 1, "pores": 3},
			"concerns": []string{"acne", "oiliness", "texture"}},
		Step5:       map[string]any{"texture": "straight", "length": "short", "density": "thick", "concerns": []string{"oily_scalp"}},
		Step6:       map[string]any{"sleep_hours": 6.5, "water_liters": 1.8, "smoking": false, "diet": map[string]any{"halal": true, "vegetarian": false, "allergies": []string{}}},
		StartWeight: 78.0, EndWeight: 74.5, WeightSD: 0.35, WeightEase: 1.2,
		BodyFat: [2]float64{24.5, 21.8}, Waist: [2]float64{89, 84.5},
		KcalFactor: 0.96,
		Meals: mealPools{
			Breakfast: []mealOption{
				m(f("telur-rebus", 100), f("egg-white", 99), f("roti-tawar", 60), f("kopi-hitam", 200)),
				m(f("bubur-ayam", 350), f("telur-rebus", 50), f("teh-tawar", 250)),
				m(f("oats-cooked", 240), f("whey-protein-powder", 30), f("pisang", 100)),
				m(f("nasi-uduk", 150), f("telur-balado", 70), f("tempe-orek", 50)),
				m(f("whole-wheat-bread", 64), f("telur-dadar", 120), f("kopi-hitam", 200)),
			},
			Lunch: []mealOption{
				m(f("nasi-putih", 150), f("ayam-bakar", 180), f("tumis-kangkung", 150)),
				m(f("nasi-putih", 150), f("pecel-lele", 150), f("tahu-goreng", 60), f("lalapan", 50)),
				m(f("soto-ayam", 350), f("nasi-putih", 100), f("telur-rebus", 50)),
				m(f("nasi-merah", 150), f("chicken-breast-grilled", 180), f("capcay", 200)),
				m(f("gado-gado", 300), f("telur-rebus", 100)),
				m(f("nasi-putih", 150), f("ikan-bakar", 200), f("sayur-asem", 250)),
			},
			Dinner: []mealOption{
				m(f("nasi-merah", 130), f("ikan-bakar", 200), f("tumis-buncis", 150)),
				m(f("sate-taichan", 200), f("lontong", 100)),
				m(f("chicken-breast-grilled", 200), f("sweet-potato-baked", 150), f("brokoli", 90)),
				m(f("nasi-putih", 120), f("tahu-bacem", 120), f("tempe-bacem", 100), f("sayur-bayam", 200)),
				m(f("bakso", 400), f("telur-rebus", 50)),
				m(f("nasi-putih", 120), f("ayam-pop", 150), f("sayur-sop", 250)),
			},
			Snack: []mealOption{
				m(f("whey-protein-powder", 30), f("skim-milk", 250)),
				m(f("greek-yogurt", 170)),
				m(f("apel", 180)),
				m(f("pisang", 100), f("telur-rebus", 50)),
			},
			WeekendLunch:  []mealOption{m(f("nasi-padang", 400)), m(f("nasi-putih", 200), f("ayam-geprek", 150)), m(f("mie-ayam", 300), f("es-jeruk", 250))},
			WeekendDinner: []mealOption{m(f("nasi-goreng", 300), f("kerupuk", 15)), m(f("sate-ayam", 180), f("lontong", 150)), m(f("martabak-telur", 150))},
			WeekendSnack:  []mealOption{m(f("martabak-manis", 100)), m(f("kopi-susu-gula-aren", 250)), m(f("pisang-goreng", 140))},
		},
		Program: programDef{Name: "Full Body Pemula 3x Seminggu", Goal: "fat_loss", Weeks: 8,
			Notes: "Pemanasan 5-10 menit sebelum mulai. Naikkan repetisi dulu sampai batas atas, baru tambah beban. Sisakan 1-2 repetisi di tiap set.",
			Days: []dayDef{
				{Name: "Full Body A", Weekday: 1, Exercises: []exDef{
					{Slug: "barbell-back-squat", Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 7.5, Rest: 150, StartKG: 50, StepKG: 2.5},
					{Slug: "barbell-bench-press", Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 7.5, Rest: 150, StartKG: 42.5, StepKG: 2.5},
					{Slug: "lat-pulldown", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 90, StartKG: 40, StepKG: 2.5},
					{Slug: "dumbbell-lateral-raise", Sets: 3, RepsMin: 12, RepsMax: 15, RPE: 8, Rest: 60, StartKG: 6, StepKG: 1, MaxJumpKG: 2},
					{Slug: "plank", Sets: 3, RepsMin: 30, RepsMax: 60, RPE: 7, Rest: 45, Notes: "Repetisi = detik."},
				}},
				{Name: "Full Body B", Weekday: 3, Exercises: []exDef{
					{Slug: "dumbbell-romanian-deadlift", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 7.5, Rest: 120, StartKG: 16, StepKG: 2, MaxJumpKG: 4},
					{Slug: "incline-dumbbell-press", Sets: 3, RepsMin: 8, RepsMax: 12, RPE: 8, Rest: 120, StartKG: 16, StepKG: 2},
					{Slug: "seated-cable-row", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 90, StartKG: 40, StepKG: 2.5},
					{Slug: "cable-face-pull", Sets: 3, RepsMin: 12, RepsMax: 15, RPE: 7.5, Rest: 60, StartKG: 15, StepKG: 2.5},
				}},
				{Name: "Full Body C", Weekday: 5, Exercises: []exDef{
					{Slug: "leg-press", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 120, StartKG: 100, StepKG: 5},
					{Slug: "seated-dumbbell-shoulder-press", Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 8, Rest: 120, StartKG: 12, StepKG: 2},
					{Slug: "dumbbell-row", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 90, StartKG: 20, StepKG: 2},
					{Slug: "cable-triceps-pushdown", Sets: 2, RepsMin: 12, RepsMax: 15, RPE: 8, Rest: 60, StartKG: 20, StepKG: 2.5},
					{Slug: "dumbbell-biceps-curl", Sets: 2, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 60, StartKG: 8, StepKG: 1, MaxJumpKG: 2},
				}},
			}},
		TrainAt: [2]int{18, 45}, MissWorkout: 0.1, GrowthWeek: 0.025, MissDay: 0.12,
		AM: []routineStep{
			{"cleanser", "Pembersih gel salicylic acid", "salicylic-acid-gel-cleanser", "Pijat di wajah basah 30-60 detik, bilas dengan air biasa.", "daily", false},
			{"serum", "Serum niacinamide 10%", "niacinamide-10-zinc-serum", "2-3 tetes ke seluruh wajah untuk kontrol minyak.", "daily", false},
			{"moisturizer", "Pelembap oil-free", "oil-free-moisturizing-lotion", "Lapisan tipis, tunggu meresap sebelum sunscreen.", "daily", false},
			{"sunscreen", "Sunscreen gel SPF 50", "oil-control-gel-sunscreen-spf50", "Dua ruas jari untuk wajah dan leher, ulangi siang hari kalau di luar ruangan.", "daily", false},
		},
		PM: []routineStep{
			{"cleanser", "Pembersih wajah niacinamide", "foaming-facial-cleanser", "Cuci muka setelah aktivitas, keringkan dengan ditepuk.", "daily", false},
			{"treatment", "Adapalene 0,1% (resep dokter)", "adapalene-0-1-gel", "Sebesar biji jagung untuk seluruh wajah di kulit kering, hindari sudut mata dan bibir. Sesuai anjuran dokter.", "2-3x_week", true},
			{"moisturizer", "Pelembap gel", "water-gel-moisturizer", "Oles setelah adapalene untuk mengurangi kering dan mengelupas.", "daily", false},
		},
		SkinDays: []int{1, 4, 6}, SkinScore: [2]float64{2.0, 4.0},
		SkinNotes: [3][]string{
			{"Jerawat di dagu masih meradang, wajah cepat berminyak siang hari.", "Mulai adapalene 2x seminggu, agak kering di sekitar hidung.", "Ada 3 jerawat baru di pipi kiri, mungkin karena kurang tidur.", "Muncul komedo kecil di dahi, kata coach bisa jadi purging."},
			{"Kemerahan berkurang, minyak masih ada tapi lebih terkontrol.", "Jerawat baru cuma 1, bekasnya mulai memudar.", "Adapalene naik jadi 3x seminggu, kulit sudah lebih toleran.", "Sunscreen gel enak, tidak lengket di kantor."},
			{"Kulit jauh lebih bersih, tinggal bekas jerawat di pipi.", "Hampir tidak ada jerawat aktif minggu ini.", "Pori-pori kelihatan lebih kecil, wajah tidak kusam.", "Satu jerawat muncul karena begadang, cepat kempes."},
		},
		Plan1: planDef{
			Summary: plan.Summary{Headline: "Fase 1: bangun kebiasaan dasar", Focus: []string{"face", "skin", "body", "nutrition"},
				Notes: "Defisit kalori ringan, latihan 3x seminggu, dan rutinitas anti-jerawat yang sederhana. Konsisten lebih penting dari sempurna."},
			Tasks: []taskDef{
				task("skin", "Skincare pagi + sunscreen", "Pembersih salicylic, niacinamide, pelembap, lalu sunscreen SPF 50.", "am", daily(), 10, 0.9, ""),
				task("skin", "Skincare malam", "Bersihkan wajah, adapalene tipis sesuai jadwal, tutup dengan pelembap.", "pm", daily(), 10, 0.85, ""),
				task("nutrition", "Catat semua makan hari ini", "Log sarapan, makan siang, dan makan malam supaya defisit terukur.", "anytime", daily(), 10, 0, "log_food"),
				task("nutrition", "Capai target protein", "Protein tinggi menjaga otot selama defisit dan bikin kenyang lebih lama.", "anytime", daily(), 15, 0, "protein"),
				task("lifestyle", "Jalan kaki 8.000 langkah", "Naik tangga dan jalan saat istirahat kantor juga dihitung.", "anytime", daily(), 10, 0.6, ""),
				task("lifestyle", "Tidur sebelum jam 23.00", "Tidur cukup membantu kulit dan menahan lapar.", "pm", daily(), 10, 0.55, ""),
				task("face", "Latihan postur: chin tucks 3x15", "Tarik dagu ke belakang tanpa menunduk, tahan 2 detik.", "anytime", weekly(2, 4, 6), 10, 0.7, ""),
				task("grooming", "Rapikan alis dan jenggot", "Bersihkan bulu liar dan jaga garis jenggot tetap tegas.", "anytime", weekly(7), 10, 0.8, ""),
			},
		},
		Plan2: planDef{
			Summary: plan.Summary{Headline: "Fase 2: defisit konsisten, kulit makin bersih", Focus: []string{"body", "skin", "face", "nutrition"},
				Notes: "Berat turun sesuai jalur. Langkah harian dinaikkan dan gorengan dibatasi supaya defisit tetap jalan tanpa lapar berlebihan."},
			Tasks: []taskDef{
				task("skin", "Skincare pagi + sunscreen", "Pembersih salicylic, niacinamide, pelembap, lalu sunscreen SPF 50.", "am", daily(), 10, 0.92, ""),
				task("skin", "Skincare malam + adapalene", "Adapalene 3x seminggu sesuai anjuran dokter, malam lain cukup pelembap.", "pm", daily(), 10, 0.88, ""),
				task("nutrition", "Catat semua makan hari ini", "Log semua makan, termasuk camilan dan minuman manis.", "anytime", daily(), 10, 0, "log_food"),
				task("nutrition", "Capai target protein", "Tambah telur, dada ayam, atau whey kalau masih kurang di sore hari.", "anytime", daily(), 15, 0, "protein"),
				task("lifestyle", "Jalan kaki 10.000 langkah", "Langkah harian membantu defisit tanpa harus mengurangi makan lagi.", "anytime", daily(), 15, 0.6, ""),
				task("nutrition", "Gorengan maksimal 1x sehari", "Pilih yang dibakar, direbus, atau dikukus.", "anytime", daily(), 10, 0.75, ""),
				task("lifestyle", "Tidur 7 jam", "Matikan layar 30 menit sebelum tidur.", "pm", weekly(1, 2, 3, 4, 5), 10, 0.6, ""),
				task("face", "Latihan postur: chin tucks 3x15", "Tarik dagu ke belakang tanpa menunduk, tahan 2 detik.", "anytime", weekly(2, 4, 6), 10, 0.75, ""),
				task("grooming", "Rapikan alis dan jenggot", "Garis jenggot yang rapi bikin rahang terlihat lebih tegas.", "anytime", weekly(7), 10, 0.85, ""),
			},
		},
		HairStyles: []hairStyleDef{
			{Slug: "textured-crop", Fit: 8.6, Why: "Rambut lurus dan tebal cocok dibuat tekstur di atas, sisi pendek membuat rahang terlihat lebih tegas.",
				Styling: "Keringkan dengan handuk, ambil clay matte seukuran kacang, acak bagian atas dengan jari.",
				Card: hair.BarberCard{Summary: "Crop bertekstur dengan sisi pendek.", Top: "Sisakan 3-5 cm, potong point cut supaya bertekstur.", Sides: "Pendek, nomor 1-2 dengan gradasi.",
					Back: "Gradasi rapi mengikuti sisi.", Fade: "Low atau mid fade.", ClipperGuard: "Nomor 1 di bawah, nomor 2 ke atas.", Finish: "Poni pendek dan sedikit tidak rata, garis leher natural.",
					AskFor: "\"Textured crop, samping mid fade nomor 1 ke 2, atas sisakan 4 cm dibuat bertekstur.\""}},
			{Slug: "two-block", Fit: 8.1, Why: "Volume di atas dengan sisi rapat cocok untuk rambut tebal dan tetap rapi di kantor.",
				Styling: "Blow dry ke belakang sedikit, pakai pomade ringan berbasis air.",
				Card: hair.BarberCard{Summary: "Two block ala Korea, atas panjang menutupi sisi.", Top: "Sisakan 6-8 cm, di-layer supaya ringan.", Sides: "Dicukur pendek nomor 2 tanpa gradasi.",
					Back: "Pendek mengikuti sisi.", Fade: "Tanpa fade, ada sambungan tegas.", ClipperGuard: "Nomor 2 di sisi dan belakang.", Finish: "Atas jatuh menutupi garis potong.",
					AskFor: "\"Two block, samping nomor 2, atas panjang di-layer.\""}},
			{Slug: "french-crop", Fit: 7.8, Why: "Perawatan mudah dan rapi, poni pendek menyeimbangkan dahi.",
				Styling: "Sedikit clay, sisir poni ke depan dengan jari.",
				Card: hair.BarberCard{Summary: "French crop dengan poni pendek lurus.", Top: "3-4 cm, poni dipotong lurus.", Sides: "Pendek nomor 1-2.",
					Back: "Gradasi rapi.", Fade: "Mid fade.", ClipperGuard: "Nomor 1 ke 2.", Finish: "Poni tegas di atas alis.",
					AskFor: "\"French crop, mid fade, poni pendek lurus.\""}},
		},
		HairRoutine: []hairRoutineItem{
			{"Keramas dengan sampo untuk kulit kepala berminyak", "Pijat kulit kepala 1 menit, bilas bersih.", "2 hari sekali"},
			{"Clay matte untuk styling", "Pakai sedikit saja supaya tidak lepek di siang hari.", "setiap hari"},
			{"Potong rapi di barbershop", "Jaga bentuk fade tetap bersih.", "setiap 3-4 minggu"},
		},
		Conversations: []convDef{
			{DaysAgo: 52, Hour: 21, Minute: 10, Exchanges: []exchange{
				{"Aku baru mulai adapalene, kok malah muncul jerawat kecil-kecil di dahi ya? Normal nggak?",
					"Itu cukup umum di minggu-minggu awal retinoid, sering disebut purging: komedo yang sudah ada jadi cepat naik ke permukaan. Biasanya muncul di area yang memang sering berjerawat dan membaik dalam 4-6 minggu.\n\nSupaya lebih nyaman:\n- Pakai sebesar biji jagung untuk seluruh wajah, 2-3 malam per minggu dulu.\n- Oles di kulit yang benar-benar kering, lalu tutup dengan pelembap.\n- Sunscreen setiap pagi wajib.\n\nKalau muncul jerawat besar yang nyeri, iritasi berat, atau tidak membaik setelah 8 minggu, konsultasikan lagi ke dokter kulit yang meresepkan."},
				{"Oke, berarti lanjut aja ya. Boleh langsung tiap malam biar cepat?",
					"Sebaiknya jangan dulu. Naikkan bertahap: 2-3 malam seminggu selama 2 minggu, kalau kulit tidak perih atau mengelupas parah baru naik ke selang sehari. Lebih cepat tidak membuat hasilnya lebih cepat, malah memperbesar risiko iritasi. Aku catat di rencana skincare malammu."},
			}},
			{DaysAgo: 33, Hour: 13, Minute: 5, Exchanges: []exchange{
				{"Berat udah turun hampir 2 kg tapi minggu ini stuck. Perlu potong kalori lagi?",
					"Belum perlu. Lihat garis tren di grafik berat, bukan angka harian: berat harian naik turun 0,5-1 kg karena air, garam, dan isi pencernaan. Trenmu masih turun sekitar 0,4 kg per minggu, itu laju yang sehat.\n\nYang bisa dicek dulu:\n- Apakah semua makan, termasuk camilan dan minuman manis, sudah tercatat?\n- Protein harian sudah mendekati target?\n- Langkah harian stabil?\n\nKalau tren datar selama 2-3 minggu berturut-turut, baru kita turunkan target sekitar 100-150 kkal."},
			}},
			{DaysAgo: 6, Hour: 20, Minute: 40, Exchanges: []exchange{
				{"Squat tadi semua set udah tembus 10 repetisi dan masih kerasa ringan. Minggu depan naik berapa?",
					"Mantap, itu tanda progres yang bagus. Rentang repetisi squat-mu 8-10, jadi kalau semua set sudah 10 repetisi dengan RPE 8 atau lebih ringan, sesi berikutnya naikkan 5 kg dan mulai lagi dari 8 repetisi. Aplikasi akan menampilkan saran beban ini otomatis di sesi Full Body A. Jaga teknik: kedalaman sama, punggung netral."},
			}},
		},
		Memories: []memDef{
			{"constraint", "Makanan harus halal.", 5, 58},
			{"goal", "Ingin turun ke sekitar 73 kg dan rahang terlihat lebih tegas.", 4, 58},
			{"preference", "Latihan di gym sore hari setelah kerja, sekitar jam 18.45.", 3, 50},
			{"insight", "Kulit berminyak dan mudah berjerawat; memakai adapalene 0,1% dengan resep dokter.", 4, 52},
			{"event", "Berat sempat stagnan di minggu ke-4 lalu turun lagi.", 2, 33},
		},
	}
}

// ---------------------------------------------------------------------------
// Nadia: 27, Bandung, skin glow + toning, combination skin with dark spots, home dumbbells 3x/week.
// ---------------------------------------------------------------------------

func nadia() persona {
	return persona{
		Key: "nadia", EmailLocal: "demo.nadia", DisplayName: "Nadia Putri", City: "Bandung", Seed: 270202,
		Sex: "female", Age: 27, BirthOffset: 210, HeightCM: 160, Activity: "light",
		Step3: map[string]any{"focus_areas": []string{"skin", "body", "nutrition", "hair"}, "primary_goal": "overall_glow_up", "daily_minutes": 20, "budget_tier": "mid",
			"fitness": map[string]any{"level": "beginner", "days_per_week": 3, "session_minutes": 40, "equipment": []string{"dumbbells", "bands"}, "injuries": []string{}, "parq": parqClear}},
		Step4: map[string]any{"answers": map[string]int{"shine_midday": 3, "tightness_after_wash": 3, "breakouts": 2, "sensitivity": 2, "flaking": 2, "pores": 3},
			"concerns": []string{"dark_spots", "dullness", "texture"}},
		Step5:       map[string]any{"texture": "wavy", "length": "long", "density": "medium", "concerns": []string{"frizz"}},
		Step6:       map[string]any{"sleep_hours": 7, "water_liters": 2.0, "smoking": false, "diet": map[string]any{"halal": true, "vegetarian": false, "allergies": []string{}}},
		StartWeight: 56.2, EndWeight: 55.9, WeightSD: 0.2,
		BodyFat: [2]float64{27.0, 25.6},
		KcalFactor: 1.03,
		Meals: mealPools{
			Breakfast: []mealOption{
				m(f("oats-cooked", 240), f("berries-mixed", 100), f("chia-seeds", 10)),
				m(f("roti-tawar", 60), f("telur-dadar", 60), f("teh-tawar", 250)),
				m(f("greek-yogurt", 170), f("granola", 30), f("pisang", 60)),
				m(f("bubur-kacang-hijau", 250)),
				m(f("whole-wheat-bread", 64), f("peanut-butter", 16), f("susu-kedelai", 250)),
			},
			Lunch: []mealOption{
				m(f("gado-gado", 300), f("lontong", 80)),
				m(f("nasi-merah", 150), f("tempe-bacem", 100), f("sayur-lodeh", 250)),
				m(f("karedok", 200), f("lontong", 100), f("tahu-goreng", 60)),
				m(f("nasi-putih", 150), f("pepes-ikan", 120), f("tumis-buncis", 150)),
				m(f("pecel", 250), f("nasi-putih", 100), f("telur-rebus", 50)),
			},
			Dinner: []mealOption{
				m(f("capcay", 250), f("tahu-putih", 100), f("nasi-merah", 100)),
				m(f("quinoa-cooked", 150), f("chickpeas-cooked", 100), f("green-salad", 100), f("olive-oil", 7)),
				m(f("nasi-putih", 120), f("telur-balado", 70), f("sayur-bayam", 200)),
				m(f("lentils-cooked", 150), f("nasi-merah", 100), f("urap", 150)),
				m(f("tempe-orek", 50), f("nasi-merah", 120), f("sayur-sop", 250)),
			},
			Snack: []mealOption{
				m(f("apel", 180)),
				m(f("kacang-mete", 25)),
				m(f("susu-kedelai", 250)),
				m(f("buah-naga", 200)),
				m(f("greek-yogurt", 120)),
			},
			WeekendLunch:  []mealOption{m(f("siomay", 250)), m(f("mie-ayam", 250)), m(f("nasi-putih", 150), f("tahu-isi", 60), f("sayur-asem", 250))},
			WeekendDinner: []mealOption{m(f("seblak", 250)), m(f("batagor", 200)), m(f("nasi-liwet", 200), f("tahu-goreng", 60), f("lalapan", 50))},
			WeekendSnack:  []mealOption{m(f("serabi", 120)), m(f("bubble-tea", 500)), m(f("cireng", 80)), m(f("jamu-kunyit-asam", 200))},
		},
		Program: programDef{Name: "Toning di Rumah: Dumbbell 3x Seminggu", Goal: "general_fitness", Weeks: 8,
			Notes: "Latihan pagi 35-40 menit. Gerakan pelan dan terkontrol, tambah repetisi dulu sebelum menaikkan beban dumbbell.",
			Days: []dayDef{
				{Name: "Lower + Core", Weekday: 2, Exercises: []exDef{
					{Slug: "goblet-squat", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 7.5, Rest: 90, StartKG: 8, StepKG: 1, MaxJumpKG: 2},
					{Slug: "dumbbell-romanian-deadlift", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 7.5, Rest: 90, StartKG: 6, StepKG: 1, MaxJumpKG: 2},
					{Slug: "glute-bridge", Sets: 3, RepsMin: 12, RepsMax: 20, RPE: 7, Rest: 60},
					{Slug: "dead-bug", Sets: 2, RepsMin: 8, RepsMax: 12, RPE: 7, Rest: 45},
				}},
				{Name: "Upper Body", Weekday: 4, Exercises: []exDef{
					{Slug: "dumbbell-overhead-press", Sets: 3, RepsMin: 8, RepsMax: 12, RPE: 8, Rest: 90, StartKG: 4, StepKG: 1, MaxJumpKG: 1},
					{Slug: "incline-push-up", Sets: 3, RepsMin: 8, RepsMax: 15, RPE: 7.5, Rest: 60},
					{Slug: "band-face-pull", Sets: 3, RepsMin: 12, RepsMax: 15, RPE: 7, Rest: 45},
					{Slug: "dumbbell-reverse-fly", Sets: 2, RepsMin: 12, RepsMax: 15, RPE: 7.5, Rest: 60, StartKG: 2, StepKG: 1, MaxJumpKG: 1},
					{Slug: "overhead-triceps-extension", Sets: 2, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 60, StartKG: 4, StepKG: 1, MaxJumpKG: 1},
				}},
				{Name: "Full Body Sculpt", Weekday: 6, Exercises: []exDef{
					{Slug: "dumbbell-walking-lunge", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 90, StartKG: 4, StepKG: 1, MaxJumpKG: 1},
					{Slug: "knee-push-up", Sets: 3, RepsMin: 8, RepsMax: 15, RPE: 7.5, Rest: 60},
					{Slug: "dumbbell-lateral-raise", Sets: 3, RepsMin: 12, RepsMax: 15, RPE: 7.5, Rest: 60, StartKG: 2, StepKG: 1, MaxJumpKG: 1},
					{Slug: "dumbbell-biceps-curl", Sets: 2, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 60, StartKG: 4, StepKG: 1, MaxJumpKG: 1},
					{Slug: "side-plank", Sets: 2, RepsMin: 20, RepsMax: 40, RPE: 7, Rest: 45, Notes: "Repetisi = detik per sisi."},
				}},
			}},
		TrainAt: [2]int{6, 10}, MissWorkout: 0.15, GrowthWeek: 0.03, MissDay: 0.12,
		AM: []routineStep{
			{"cleanser", "Pembersih gel lembut", "gentle-hydrating-gel-cleanser", "Cuci muka dengan air hangat suam, keringkan dengan ditepuk.", "daily", false},
			{"serum", "Serum vitamin C derivatif", "ascorbyl-glucoside-serum", "3 tetes ke seluruh wajah untuk mencerahkan dan bantu memudarkan flek.", "daily", false},
			{"moisturizer", "Losion ceramide ringan", "lightweight-ceramide-lotion", "Fokus di pipi yang cenderung kering, tipis saja di T-zone.", "daily", false},
			{"sunscreen", "Sunscreen tinted SPF 50", "tinted-hybrid-sunscreen-spf50", "Dua ruas jari, ulangi tiap 3-4 jam saat di luar. Kunci utama supaya flek tidak makin gelap.", "daily", false},
		},
		PM: []routineStep{
			{"cleanser", "Cleansing balm", "cleansing-balm", "Pijat di wajah kering untuk angkat sunscreen, emulsikan dengan air.", "daily", false},
			{"cleanser", "Pembersih gel lembut", "gentle-hydrating-gel-cleanser", "Langkah kedua double cleansing.", "daily", false},
			{"serum", "Serum tranexamic acid + alpha arbutin", "tranexamic-arbutin-serum", "2-3 tetes, fokus di area flek.", "daily", false},
			{"treatment", "Krim azelaic acid 10%", "azelaic-acid-10-cream", "Lapisan tipis di seluruh wajah. Mulai selang sehari, kalau nyaman jadi tiap malam.", "daily", false},
			{"moisturizer", "Losion ceramide ringan", "lightweight-ceramide-lotion", "Kunci kelembapan di akhir.", "daily", false},
		},
		SkinDays: []int{2, 5, 7}, SkinScore: [2]float64{2.8, 4.3},
		SkinNotes: [3][]string{
			{"Flek di pipi masih jelas, kulit agak kusam.", "T-zone berminyak tapi pipi kering setelah cuci muka.", "Mulai azelaic acid, sedikit gatal di awal tapi hilang sendiri.", "Tekstur di dahi masih kasar."},
			{"Tekstur lebih halus, flek belum banyak berubah.", "Kulit lebih cerah di pagi hari.", "Rajin re-apply sunscreen, flek tidak makin gelap.", "Azelaic acid sudah tiap malam, tidak perih lagi."},
			{"Flek di pipi mulai memudar, kulit terlihat lebih glowing.", "Teman kantor bilang kulitku kelihatan lebih segar.", "Kulit lembap dan cerah, T-zone lebih seimbang.", "Bekas jerawat lama di dagu makin samar."},
		},
		Plan1: planDef{
			Summary: plan.Summary{Headline: "Glow up dari dalam dan luar", Focus: []string{"skin", "body", "nutrition", "hair"},
				Notes: "Fokus memudarkan flek dengan sunscreen disiplin dan bahan pencerah, latihan dumbbell 3x seminggu, dan makan seimbang."},
			Tasks: []taskDef{
				task("skin", "Skincare pagi: vitamin C + sunscreen", "Vitamin C, pelembap, lalu sunscreen SPF 50 sebelum keluar rumah.", "am", daily(), 10, 0.93, ""),
				task("skin", "Double cleansing + azelaic acid", "Cleansing balm, pembersih gel, serum flek, azelaic acid, pelembap.", "pm", daily(), 10, 0.85, ""),
				task("nutrition", "Catat semua makan hari ini", "Supaya kelihatan apakah protein dan sayur sudah cukup.", "anytime", daily(), 10, 0, "log_food"),
				task("nutrition", "Protein di setiap makan", "Tempe, tahu, telur, yogurt, atau kacang-kacangan di tiap piring.", "anytime", daily(), 15, 0.65, ""),
				task("lifestyle", "Minum 2 liter air", "Bawa botol 1 liter, habiskan 2 kali.", "anytime", daily(), 5, 0.8, ""),
				task("skin", "Foto dan catat kondisi kulit", "Foto di cahaya yang sama supaya progres flek terlihat.", "pm", weekly(2, 5, 7), 10, 0, "skin_log"),
				task("hair", "Hair mask anti-frizz", "Pakai di batang rambut 10 menit lalu bilas dengan air dingin.", "pm", weekly(3, 7), 10, 0.7, ""),
			},
		},
		Plan2: planDef{
			Summary: plan.Summary{Headline: "Fase 2: pertahankan glow, tambah kekuatan", Focus: []string{"skin", "body", "nutrition"},
				Notes: "Kulit sudah membaik. Pertahankan sunscreen, tambah beban dumbbell bertahap, dan jaga tidur."},
			Tasks: []taskDef{
				task("skin", "Skincare pagi: vitamin C + sunscreen", "Vitamin C, pelembap, lalu sunscreen SPF 50 sebelum keluar rumah.", "am", daily(), 10, 0.95, ""),
				task("skin", "Re-apply sunscreen siang", "Ulangi sunscreen sekitar jam 12 kalau beraktivitas di luar.", "anytime", daily(), 10, 0.6, ""),
				task("skin", "Double cleansing + azelaic acid", "Cleansing balm, pembersih gel, serum flek, azelaic acid, pelembap.", "pm", daily(), 10, 0.88, ""),
				task("nutrition", "Catat semua makan hari ini", "Termasuk minuman manis di akhir pekan.", "anytime", daily(), 10, 0, "log_food"),
				task("nutrition", "Protein di setiap makan", "Tempe, tahu, telur, yogurt, atau kacang-kacangan di tiap piring.", "anytime", daily(), 15, 0.7, ""),
				task("lifestyle", "Minum 2 liter air", "Bawa botol 1 liter, habiskan 2 kali.", "anytime", daily(), 5, 0.85, ""),
				task("skin", "Foto dan catat kondisi kulit", "Foto di cahaya yang sama supaya progres flek terlihat.", "pm", weekly(2, 5, 7), 10, 0, "skin_log"),
				task("hair", "Hair mask anti-frizz", "Pakai di batang rambut 10 menit lalu bilas dengan air dingin.", "pm", weekly(3, 7), 10, 0.75, ""),
			},
		},
		HairStyles: []hairStyleDef{
			{Slug: "long-layers", Fit: 8.8, Why: "Layer panjang memberi gerak pada rambut bergelombang dan mengurangi kesan mengembang.",
				Styling: "Krim anti-frizz di rambut setengah kering, keringkan dengan diffuser atau biarkan kering alami.",
				Card: hair.BarberCard{Summary: "Layer panjang yang ringan.", Top: "Layer mulai dari dagu.", Sides: "Face-framing layer di sekitar wajah.", Back: "Panjang dipertahankan, ujung dirapikan 2 cm.",
					Fade: "Tidak ada.", ClipperGuard: "Tidak memakai clipper.", Finish: "Ujung ditipiskan supaya tidak berat.", AskFor: "\"Layer panjang mulai dari dagu, face-framing, ujung dirapikan 2 cm saja.\""}},
			{Slug: "curtain-bangs", Fit: 8.2, Why: "Poni curtain melembutkan dahi dan menonjolkan tulang pipi.",
				Styling: "Keringkan poni dengan sisir bulat ke arah samping.",
				Card: hair.BarberCard{Summary: "Poni curtain terbelah tengah.", Top: "Poni sepanjang tulang pipi.", Sides: "Menyatu ke layer samping.", Back: "Panjang tetap.",
					Fade: "Tidak ada.", ClipperGuard: "Tidak memakai clipper.", Finish: "Poni ditipiskan di ujung.", AskFor: "\"Curtain bangs belah tengah sepanjang tulang pipi.\""}},
			{Slug: "lob", Fit: 7.5, Why: "Pilihan lebih praktis kalau ingin perawatan singkat di pagi hari sebelum latihan.",
				Styling: "Sedikit sea-salt spray untuk tekstur gelombang alami.",
				Card: hair.BarberCard{Summary: "Long bob sebahu.", Top: "Layer ringan.", Sides: "Sedikit lebih panjang di depan.", Back: "Sebahu.",
					Fade: "Tidak ada.", ClipperGuard: "Tidak memakai clipper.", Finish: "Ujung bertekstur.", AskFor: "\"Long bob sebahu, depan sedikit lebih panjang, ujung bertekstur.\""}},
		},
		HairRoutine: []hairRoutineItem{
			{"Sampo lembut tanpa sulfat", "Fokus di kulit kepala, kondisioner di batang rambut.", "3x seminggu"},
			{"Hair mask anti-frizz", "Diamkan 10 menit, bilas dengan air dingin.", "2x seminggu"},
			{"Rapikan ujung rambut", "Cegah ujung bercabang.", "setiap 8 minggu"},
		},
		Conversations: []convDef{
			{DaysAgo: 48, Hour: 21, Minute: 30, Exchanges: []exchange{
				{"Aku pakai vitamin C pagi dan azelaic acid malam, aman nggak?",
					"Aman, dan pembagiannya sudah tepat. Vitamin C di pagi hari membantu perlindungan antioksidan bersama sunscreen, sedangkan azelaic acid di malam hari membantu memudarkan flek dan meratakan warna kulit.\n\nTips:\n- Mulai azelaic acid selang sehari selama 1-2 minggu, lalu tiap malam kalau tidak perih.\n- Rasa gatal ringan di awal itu umum dan biasanya hilang.\n- Sunscreen tetap kunci utama: tanpa sunscreen, flek mudah kembali gelap."},
			}},
			{DaysAgo: 25, Hour: 12, Minute: 15, Exchanges: []exchange{
				{"Menu tinggi protein tanpa daging yang gampang dicari di Bandung apa ya? Bosan tempe terus.",
					"Beberapa pilihan yang gampang ditemukan:\n- Tahu putih atau tahu bacem (sekitar 10 g protein per potong besar).\n- Telur rebus atau telur balado.\n- Pepes ikan kalau sedang mau ikan.\n- Greek yogurt atau susu kedelai untuk camilan.\n- Gado-gado dengan tambahan telur.\n\nTargetmu sekitar 90 g protein per hari, jadi coba pastikan tiap makan ada satu sumber protein sekitar 20-30 g."},
				{"Kalau malam aku lagi malas masak?",
					"Siomay atau batagor bisa jadi opsi praktis, tapi pilih yang dikukus dan bumbu kacangnya secukupnya. Alternatif lain: telur dadar dengan sayur bayam dan nasi merah, siap dalam 10 menit."},
			}},
			{DaysAgo: 4, Hour: 20, Minute: 5, Exchanges: []exchange{
				{"Flek hitamku mulai pudar! Kapan sebaiknya aku ke dokter kulit?",
					"Senang mendengarnya, dari catatan kulitmu skor kondisi juga naik stabil. Ke dokter kulit disarankan kalau:\n- Flek tidak berubah setelah 12 minggu pemakaian rutin.\n- Ada flek yang berubah bentuk, warna tidak rata, atau gatal dan berdarah.\n- Kamu ingin opsi lebih kuat seperti peeling atau obat resep.\n\nUntuk sekarang lanjutkan rutinitas dan sunscreen, progresmu sudah di jalur yang benar."},
			}},
		},
		Memories: []memDef{
			{"preference", "Hampir vegetarian, sesekali makan ikan.", 4, 58},
			{"constraint", "Latihan di rumah hanya dengan dumbbell dan resistance band.", 4, 58},
			{"goal", "Ingin kulit glowing dan flek hitam di pipi memudar.", 5, 57},
			{"preference", "Lebih suka latihan pagi sebelum kerja.", 3, 45},
			{"insight", "Kulit kombinasi: T-zone berminyak, pipi cenderung kering.", 3, 48},
		},
	}
}

// ---------------------------------------------------------------------------
// Dimas: 31, Surabaya, muscle gain / V-taper, normal skin, gym 4x/week intermediate.
// ---------------------------------------------------------------------------

func dimas() persona {
	return persona{
		Key: "dimas", EmailLocal: "demo.dimas", DisplayName: "Dimas Saputra", City: "Surabaya", Seed: 310303,
		Sex: "male", Age: 31, BirthOffset: 95, HeightCM: 175, Activity: "moderate",
		Step3: map[string]any{"focus_areas": []string{"body", "nutrition", "face", "hair"}, "primary_goal": "build_muscle", "daily_minutes": 45, "budget_tier": "mid",
			"fitness": map[string]any{"level": "intermediate", "days_per_week": 4, "session_minutes": 75, "equipment": []string{"gym"}, "injuries": []string{}, "parq": parqClear}},
		Step4: map[string]any{"answers": map[string]int{"shine_midday": 2, "tightness_after_wash": 2, "breakouts": 1, "sensitivity": 1, "flaking": 1, "pores": 2},
			"concerns": []string{"dullness", "dark_circles"}},
		Step5:       map[string]any{"texture": "straight", "length": "short", "density": "medium", "concerns": []string{"dandruff"}},
		Step6:       map[string]any{"sleep_hours": 6.5, "water_liters": 2.5, "smoking": false, "diet": map[string]any{"halal": true, "vegetarian": false, "allergies": []string{"udang"}}},
		StartWeight: 68.0, EndWeight: 70.5, WeightSD: 0.3,
		BodyFat: [2]float64{15.0, 15.6}, Waist: [2]float64{78, 79},
		KcalFactor: 1.12,
		Meals: mealPools{
			Breakfast: []mealOption{
				m(f("nasi-putih", 200), f("telur-ceplok", 100), f("tempe-goreng", 50)),
				m(f("oats-cooked", 300), f("whey-protein-powder", 30), f("pisang", 120), f("peanut-butter", 32)),
				m(f("pecel", 250), f("nasi-putih", 150), f("telur-ceplok", 50)),
				m(f("roti-bakar", 120), f("milk-whole", 250), f("telur-rebus", 100)),
			},
			Lunch: []mealOption{
				m(f("nasi-putih", 250), f("rawon", 350), f("telur-asin", 60)),
				m(f("nasi-putih", 250), f("ayam-penyet", 150), f("tempe-goreng", 50)),
				m(f("nasi-campur", 350), f("telur-rebus", 50)),
				m(f("nasi-putih", 250), f("beef-steak", 150), f("brokoli", 90)),
				m(f("soto-ayam", 350), f("nasi-putih", 200), f("perkedel-kentang", 50)),
			},
			Dinner: []mealOption{
				m(f("nasi-putih", 250), f("ayam-bakar", 150), f("sayur-sop", 250)),
				m(f("nasi-goreng", 300), f("telur-ceplok", 50)),
				m(f("chicken-breast-grilled", 200), f("nasi-putih", 250), f("capcay", 200)),
				m(f("mie-goreng", 250), f("telur-ceplok", 50), f("sate-ayam", 90)),
				m(f("nasi-putih", 200), f("ikan-bakar", 150), f("tahu-goreng", 60)),
			},
			Snack: []mealOption{
				m(f("whey-protein-powder", 30), f("milk-whole", 300)),
				m(f("pisang", 120), f("peanut-butter", 32)),
				m(f("greek-yogurt", 170), f("granola", 40)),
				m(f("kacang-tanah", 40)),
				m(f("protein-bar", 60)),
			},
			WeekendLunch:  []mealOption{m(f("nasi-bebek", 350)), m(f("nasi-padang", 400)), m(f("bakso", 400), f("nasi-putih", 100))},
			WeekendDinner: []mealOption{m(f("sate-kambing", 180), f("nasi-putih", 200)), m(f("martabak-telur", 150), f("teh-tarik", 250)), m(f("nasi-putih", 200), f("bebek-goreng", 120), f("lalapan", 50))},
			WeekendSnack:  []mealOption{m(f("martabak-manis", 100)), m(f("kopi-susu-gula-aren", 250)), m(f("jus-alpukat", 300))},
		},
		Program: programDef{Name: "Upper/Lower V-Taper 4 Hari", Goal: "v_taper", Weeks: 8,
			Notes: "Prioritas bahu samping dan punggung lebar. Double progression: penuhi rentang repetisi di semua set sebelum menaikkan beban. Deload ringan di minggu ke-7 bila perlu.",
			Days: []dayDef{
				{Name: "Upper A", Weekday: 1, Exercises: []exDef{
					{Slug: "barbell-bench-press", Sets: 4, RepsMin: 6, RepsMax: 8, RPE: 8, Rest: 180, StartKG: 70, StepKG: 2.5},
					{Slug: "pull-up", Sets: 4, RepsMin: 6, RepsMax: 10, RPE: 8, Rest: 150},
					{Slug: "barbell-overhead-press", Sets: 3, RepsMin: 6, RepsMax: 8, RPE: 8, Rest: 150, StartKG: 40, StepKG: 2.5},
					{Slug: "cable-lateral-raise", Sets: 3, RepsMin: 12, RepsMax: 15, RPE: 8.5, Rest: 60, StartKG: 7.5, StepKG: 2.5},
					{Slug: "cable-face-pull", Sets: 3, RepsMin: 12, RepsMax: 15, RPE: 8, Rest: 60, StartKG: 22.5, StepKG: 2.5},
				}},
				{Name: "Lower A", Weekday: 2, Exercises: []exDef{
					{Slug: "barbell-back-squat", Sets: 4, RepsMin: 6, RepsMax: 8, RPE: 8, Rest: 180, StartKG: 90, StepKG: 2.5},
					{Slug: "barbell-romanian-deadlift", Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 8, Rest: 150, StartKG: 80, StepKG: 2.5},
					{Slug: "leg-curl", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 90, StartKG: 40, StepKG: 2.5},
					{Slug: "cable-crunch", Sets: 3, RepsMin: 10, RepsMax: 15, RPE: 8, Rest: 60, StartKG: 30, StepKG: 2.5},
				}},
				{Name: "Upper B", Weekday: 4, Exercises: []exDef{
					{Slug: "incline-dumbbell-press", Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 8, Rest: 150, StartKG: 26, StepKG: 2},
					{Slug: "barbell-row", Sets: 4, RepsMin: 8, RepsMax: 10, RPE: 8, Rest: 150, StartKG: 65, StepKG: 2.5},
					{Slug: "arnold-press", Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 8, Rest: 120, StartKG: 16, StepKG: 2},
					{Slug: "dumbbell-lateral-raise", Sets: 3, RepsMin: 12, RepsMax: 15, RPE: 8.5, Rest: 60, StartKG: 10, StepKG: 2, MaxJumpKG: 2},
					{Slug: "hammer-curl", Sets: 3, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 60, StartKG: 14, StepKG: 2},
				}},
				{Name: "Lower B", Weekday: 5, Exercises: []exDef{
					{Slug: "leg-press", Sets: 4, RepsMin: 10, RepsMax: 12, RPE: 8, Rest: 150, StartKG: 160, StepKG: 5},
					{Slug: "bulgarian-split-squat", Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 8, Rest: 120, StartKG: 16, StepKG: 2},
					{Slug: "barbell-hip-thrust", Sets: 3, RepsMin: 8, RepsMax: 10, RPE: 8, Rest: 120, StartKG: 80, StepKG: 5},
					{Slug: "leg-extension", Sets: 3, RepsMin: 12, RepsMax: 15, RPE: 8.5, Rest: 60, StartKG: 45, StepKG: 2.5},
				}},
			}},
		TrainAt: [2]int{19, 30}, MissWorkout: 0.08, GrowthWeek: 0.012, MissDay: 0.10,
		AM: []routineStep{
			{"cleanser", "Pembersih gel lembut", "gentle-hydrating-gel-cleanser", "Cuci muka singkat setelah bangun tidur.", "daily", false},
			{"serum", "Serum hyaluronic acid", "hyaluronic-acid-serum", "2 tetes di kulit yang masih sedikit lembap.", "daily", false},
			{"moisturizer", "Pelembap gel", "water-gel-moisturizer", "Lapisan tipis.", "daily", false},
			{"sunscreen", "Sunscreen SPF 50 ringan", "chemical-sunscreen-spf50", "Dua ruas jari untuk wajah dan leher sebelum berangkat.", "daily", false},
		},
		PM: []routineStep{
			{"cleanser", "Pembersih krim ceramide", "gentle-hydrating-cream-cleanser", "Cuci muka setelah gym untuk angkat keringat dan sunscreen.", "daily", false},
			{"serum", "Serum retinol 0,3%", "retinol-03-serum", "3 malam seminggu, sebesar biji jagung. Hindari malam setelah bercukur.", "2-3x_week", false},
			{"moisturizer", "Krim ceramide", "ceramide-barrier-cream", "Oles setelah retinol atau langsung setelah cuci muka.", "daily", false},
			{"other", "Krim mata peptide + kafein", "peptide-caffeine-eye-cream", "Tepuk-tepuk sedikit di bawah mata.", "daily", false},
		},
		SkinDays: []int{3, 7}, SkinScore: [2]float64{3.2, 4.4},
		SkinNotes: [3][]string{
			{"Kulit normal, agak kusam karena kurang tidur.", "Lingkar mata gelap, kebanyakan begadang kerja.", "Coba retinol pertama kali, aman tidak iritasi."},
			{"Retinol 3x seminggu, sedikit mengelupas di hidung.", "Kulit lebih cerah, lingkar mata masih ada.", "Habis cukur agak perih, retinol diliburkan semalam."},
			{"Kulit halus dan rata, rutinitas sudah jadi kebiasaan.", "Tidur lebih teratur, lingkar mata membaik.", "Wajah kelihatan lebih segar di foto."},
		},
		Plan1: planDef{
			Summary: plan.Summary{Headline: "Lean bulk + V-taper", Focus: []string{"body", "nutrition", "face", "hair"},
				Notes: "Surplus kalori ringan sekitar 10%, protein tinggi, latihan upper/lower 4x seminggu dengan fokus bahu dan punggung."},
			Tasks: []taskDef{
				task("skin", "Cuci muka + sunscreen", "Pembersih gel, hyaluronic acid, pelembap, sunscreen.", "am", daily(), 10, 0.85, ""),
				task("skin", "Skincare malam", "Cuci muka setelah gym, retinol sesuai jadwal, krim ceramide.", "pm", daily(), 10, 0.8, ""),
				task("nutrition", "Catat semua makan hari ini", "Surplus hanya terukur kalau semua makan tercatat.", "anytime", daily(), 10, 0, "log_food"),
				task("nutrition", "Capai target protein", "Bagi rata di 4-5 kali makan, termasuk shake setelah latihan.", "anytime", daily(), 15, 0, "protein"),
				task("lifestyle", "Tidur 7-8 jam", "Pemulihan otot terjadi saat tidur.", "pm", daily(), 10, 0.6, ""),
				task("lifestyle", "Minum 3 liter air", "Lebih banyak di hari latihan.", "anytime", daily(), 5, 0.75, ""),
				task("hair", "Sampo anti-ketombe", "Diamkan 3-5 menit sebelum dibilas.", "am", weekly(1, 4), 10, 0.8, ""),
				task("face", "Latihan leher + chin tucks", "Isometric neck hold 3x20 detik dan chin tucks 2x15.", "anytime", weekly(3, 6), 10, 0.65, ""),
				task("grooming", "Rapikan jenggot dan garis rambut", "Trim tipis supaya rahang terlihat tegas.", "anytime", weekly(6), 10, 0.85, ""),
			},
		},
		Plan2: planDef{
			Summary: plan.Summary{Headline: "Fase 2: dorong progres beban", Focus: []string{"body", "nutrition", "face"},
				Notes: "Berat naik sesuai jalur (sekitar 0,3 kg per minggu). Pertahankan surplus, perbaiki tidur, dan kejar progres di lateral raise dan pull-up."},
			Tasks: []taskDef{
				task("skin", "Cuci muka + sunscreen", "Pembersih gel, hyaluronic acid, pelembap, sunscreen.", "am", daily(), 10, 0.88, ""),
				task("skin", "Skincare malam", "Cuci muka setelah gym, retinol sesuai jadwal, krim ceramide.", "pm", daily(), 10, 0.82, ""),
				task("nutrition", "Catat semua makan hari ini", "Surplus hanya terukur kalau semua makan tercatat.", "anytime", daily(), 10, 0, "log_food"),
				task("nutrition", "Capai target protein", "Bagi rata di 4-5 kali makan, termasuk shake setelah latihan.", "anytime", daily(), 15, 0, "protein"),
				task("nutrition", "Karbohidrat sebelum latihan", "Nasi, roti, atau pisang 1-2 jam sebelum gym.", "anytime", weekly(1, 2, 4, 5), 10, 0.75, ""),
				task("lifestyle", "Tidur 7-8 jam", "Layar dimatikan jam 22.30.", "pm", daily(), 10, 0.7, ""),
				task("lifestyle", "Minum 3 liter air", "Lebih banyak di hari latihan.", "anytime", daily(), 5, 0.8, ""),
				task("hair", "Sampo anti-ketombe", "Diamkan 3-5 menit sebelum dibilas.", "am", weekly(1, 4), 10, 0.85, ""),
				task("face", "Latihan leher + chin tucks", "Isometric neck hold 3x20 detik dan chin tucks 2x15.", "anytime", weekly(3, 6), 10, 0.7, ""),
				task("grooming", "Rapikan jenggot dan garis rambut", "Trim tipis supaya rahang terlihat tegas.", "anytime", weekly(6), 10, 0.85, ""),
			},
		},
		HairStyles: []hairStyleDef{
			{Slug: "quiff", Fit: 8.4, Why: "Volume di depan menambah tinggi dan menyeimbangkan bahu yang makin lebar.",
				Styling: "Blow dry ke atas dan belakang, kunci dengan pomade matte.",
				Card: hair.BarberCard{Summary: "Quiff klasik dengan sisi pendek.", Top: "Depan 6-7 cm, makin pendek ke belakang.", Sides: "Nomor 2 dengan gradasi.", Back: "Gradasi rapi.",
					Fade: "Low fade.", ClipperGuard: "Nomor 1 ke 2.", Finish: "Garis leher rapi.", AskFor: "\"Quiff, depan 6-7 cm, samping low fade nomor 1 ke 2.\""}},
			{Slug: "side-part", Fit: 8.0, Why: "Rapi untuk kerja dan mudah ditata dengan rambut lurus.",
				Styling: "Sisir belahan samping dengan pomade berbasis air.",
				Card: hair.BarberCard{Summary: "Side part dengan belahan tegas.", Top: "4-5 cm.", Sides: "Nomor 2.", Back: "Gradasi.",
					Fade: "Taper rendah.", ClipperGuard: "Nomor 2.", Finish: "Garis belahan dicukur tipis.", AskFor: "\"Side part, taper rendah nomor 2, garis belahan dipertegas.\""}},
			{Slug: "crew-cut", Fit: 7.6, Why: "Paling praktis untuk 4x gym seminggu dan membantu perawatan kulit kepala berketombe.",
				Styling: "Tanpa produk atau sedikit clay.",
				Card: hair.BarberCard{Summary: "Crew cut pendek.", Top: "2-3 cm.", Sides: "Nomor 1-2.", Back: "Gradasi.",
					Fade: "Mid fade.", ClipperGuard: "Nomor 1 ke 2.", Finish: "Rapi di sekitar telinga.", AskFor: "\"Crew cut, atas 2-3 cm, samping mid fade.\""}},
		},
		HairRoutine: []hairRoutineItem{
			{"Sampo anti-ketombe (ketoconazole atau zinc pyrithione)", "Diamkan 3-5 menit, selang-seling dengan sampo biasa.", "2x seminggu"},
			{"Bilas keringat setelah gym", "Air saja kalau sudah keramas di pagi hari.", "setiap latihan"},
			{"Potong rapi", "Jaga bentuk fade.", "setiap 3 minggu"},
		},
		Conversations: []convDef{
			{DaysAgo: 55, Hour: 22, Minute: 0, Exchanges: []exchange{
				{"Program upper/lower ini cukup buat V-taper nggak? Aku pengen bahu lebih lebar.",
					"Cukup, asal progresinya konsisten. Untuk bentuk V-taper yang paling berpengaruh adalah bahu samping dan punggung bagian lat. Di programmu ada:\n- Lateral raise 2x seminggu (cable dan dumbbell) untuk bahu samping.\n- Pull-up dan barbell row untuk lebar punggung.\n- Overhead press dan Arnold press untuk bahu depan.\n\nTotal sekitar 9-12 set per minggu untuk bahu samping, itu sudah bagus untuk level intermediate. Fokus naikkan repetisi lateral raise dulu, bebannya kecil saja asal tekniknya bersih."},
			}},
			{DaysAgo: 30, Hour: 7, Minute: 45, Exchanges: []exchange{
				{"Berat naik sekitar 1 kg dalam 3-4 minggu, terlalu cepat nggak buat lean bulk?",
					"Masih di rentang ideal. Untuk lean bulk targetnya sekitar 0,25-0,5% berat badan per minggu, untukmu kira-kira 0,2-0,35 kg per minggu. Lihat garis tren di grafik, bukan angka harian.\n\nKalau lingkar pinggang naik lebih dari 1 cm per bulan, kita kurangi surplus sedikit. Sejauh ini lingkar pinggangmu stabil, jadi lanjutkan."},
				{"Oke. Perlu tambah kalori lagi?",
					"Belum perlu. Target kalorimu baru saja dihitung ulang dari berat terbaru. Pastikan protein tercapai tiap hari, itu lebih penting dari menambah kalori."},
			}},
			{DaysAgo: 9, Hour: 21, Minute: 20, Exchanges: []exchange{
				{"Bench press stuck di repetisi yang sama dua sesi terakhir. Perlu deload?",
					"Belum. Aturan di aplikasi: kalau dua sesi berturut-turut set teratas di bawah batas bawah rentang repetisi, baru disarankan deload 10%. Kalau repetisimu masih di dalam rentang 6-8, ulangi beban yang sama dan coba tambah satu repetisi.\n\nCek juga tidur dan makan di hari sebelum Upper A, sering kali itu penyebabnya. Istirahat antar set 3 menit untuk bench juga membantu."},
			}},
		},
		Memories: []memDef{
			{"constraint", "Alergi udang.", 5, 58},
			{"goal", "Ingin naik ke sekitar 71 kg dengan bentuk V-taper.", 4, 58},
			{"preference", "Latihan gym 4x seminggu sekitar jam 19.30 setelah kerja.", 3, 55},
			{"insight", "Sering begadang karena kerja, lingkar mata gelap.", 3, 40},
			{"event", "Bench press sempat stagnan di minggu ke-7.", 2, 9},
		},
	}
}
