package workout

import (
	"errors"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/app/kit"
	"looksmax/internal/onboarding/profile"
)

const (
	UndoWorkoutSet      = "workout_set"
	ActionWorkoutChange = "workout_change"
)

type searchIn struct {
	Query     string   `json:"query" jsonschema:"description=What to search\\, e.g. shoulder exercise without equipment\\, pull-up alternative"`
	Equipment []string `json:"equipment,omitempty" jsonschema:"description=Available equipment: gym\\, dumbbells\\, barbell\\, kettlebell\\, bands\\, pullup_bar\\, bench\\, cable\\, machine; empty = any"`
	Muscle    string   `json:"muscle,omitempty" jsonschema:"description=Target muscle\\, e.g. side_delts\\, lats\\, neck\\, chest\\, quads"`
	Category  string   `json:"category,omitempty" jsonschema:"enum=strength,enum=cardio,enum=mobility,enum=posture,enum=core"`
}

type altIn struct {
	ExerciseID string   `json:"exercise_id"`
	Equipment  []string `json:"equipment,omitempty" jsonschema:"description=Equipment the user has; empty = any"`
	Injuries   []string `json:"injuries,omitempty" jsonschema:"description=Injuries or pain areas to avoid\\, e.g. shoulder\\, knee"`
}

type historyIn struct {
	Days int `json:"days,omitempty" jsonschema:"description=Look-back window in days (default 28\\, max 180)"`
}

type loadsIn struct {
	ExerciseIDs []string `json:"exercise_ids,omitempty" jsonschema:"description=Exercises to suggest loads for; omit to use the active session or the next program day"`
}

type logSetIn struct {
	ExerciseID string   `json:"exercise_id"`
	Reps       int      `json:"reps"`
	WeightKG   float64  `json:"weight_kg" jsonschema:"description=0 for bodyweight"`
	RPE        *float64 `json:"rpe,omitempty" jsonschema:"description=Effort 1-10 if the user said it"`
	IsWarmup   bool     `json:"is_warmup,omitempty"`
}

// ChangeOp is one edit of the active program.
type ChangeOp struct {
	Op           string   `json:"op" jsonschema:"enum=swap,enum=update,enum=add,enum=remove"`
	DayID        string   `json:"day_id" jsonschema:"description=Program day id from get_active_plan / program"`
	ExerciseID   string   `json:"exercise_id" jsonschema:"description=Exercise to swap/update/remove\\, or to add"`
	ToExerciseID string   `json:"to_exercise_id,omitempty" jsonschema:"description=For swap: the replacement exercise"`
	Sets         *int     `json:"sets,omitempty"`
	RepsMin      *int     `json:"reps_min,omitempty"`
	RepsMax      *int     `json:"reps_max,omitempty"`
	RPE          *float64 `json:"rpe,omitempty"`
	RestSeconds  *int     `json:"rest_seconds,omitempty"`
	Notes        *string  `json:"notes,omitempty"`
}

// WorkoutChange is the payload of a workout_change action.
type WorkoutChange struct {
	Ops    []ChangeOp `json:"ops"`
	Reason string     `json:"reason" jsonschema:"description=Why\\, one sentence in the user's language (e.g. deload after a stall)"`
}

func exBrief(e Exercise) map[string]any {
	return map[string]any{"id": e.ID, "name": e.Name, "category": e.Category, "primary_muscles": e.PrimaryMuscles,
		"equipment": e.Equipment, "level": e.Level, "cues": e.Cues, "contraindications": e.Contraindications}
}

func parseUUID(s, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		return id, fmt.Errorf("%w: %s must be a UUID", agent.ErrInvalidInput, field)
	}
	return id, nil
}

// ApplyChanges edits program days in memory (pure; validated afterwards).
func ApplyChanges(days []ProgramDay, ops []ChangeOp) ([]ProgramDay, error) {
	out := make([]ProgramDay, len(days))
	for i, d := range days {
		d.Exercises = kit.Clone(d.Exercises)
		out[i] = d
	}
	for i, op := range ops {
		dayID, err := uuid.Parse(op.DayID)
		if err != nil {
			return nil, fmt.Errorf("op %d: invalid day_id", i)
		}
		exID, err := uuid.Parse(op.ExerciseID)
		if err != nil {
			return nil, fmt.Errorf("op %d: invalid exercise_id", i)
		}
		di := -1
		for j := range out {
			if out[j].ID == dayID {
				di = j
			}
		}
		if di < 0 {
			return nil, fmt.Errorf("op %d: day not in the active program", i)
		}
		d := &out[di]
		ei := -1
		for j, e := range d.Exercises {
			if e.ExerciseID == exID {
				ei = j
			}
		}
		apply := func(pe *ProgramExercise) {
			if op.Sets != nil {
				pe.Sets = *op.Sets
			}
			if op.RepsMin != nil {
				pe.RepsMin = *op.RepsMin
			}
			if op.RepsMax != nil {
				pe.RepsMax = *op.RepsMax
			}
			if op.RPE != nil {
				pe.RPE = *op.RPE
			}
			if op.RestSeconds != nil {
				pe.RestSeconds = *op.RestSeconds
			}
			if op.Notes != nil {
				pe.Notes = *op.Notes
			}
		}
		switch op.Op {
		case "swap":
			to, err := uuid.Parse(op.ToExerciseID)
			if err != nil || ei < 0 {
				return nil, fmt.Errorf("op %d: swap needs an exercise in the day and a valid to_exercise_id", i)
			}
			d.Exercises[ei].ExerciseID = to
			apply(&d.Exercises[ei])
		case "update":
			if ei < 0 {
				return nil, fmt.Errorf("op %d: exercise not in the day", i)
			}
			apply(&d.Exercises[ei])
		case "remove":
			if ei < 0 {
				return nil, fmt.Errorf("op %d: exercise not in the day", i)
			}
			d.Exercises = append(d.Exercises[:ei], d.Exercises[ei+1:]...)
		case "add":
			if ei >= 0 {
				return nil, fmt.Errorf("op %d: exercise already in the day", i)
			}
			pe := ProgramExercise{ExerciseID: exID, Sets: 3, RepsMin: 8, RepsMax: 12, RPE: 7.5, RestSeconds: 90}
			apply(&pe)
			d.Exercises = append(d.Exercises, pe)
		default:
			return nil, fmt.Errorf("op %d: unknown op %q", i, op.Op)
		}
	}
	return out, nil
}

func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "search_exercises", Label: "Searching exercises", Kind: agent.KindRead,
			Description: "Search the exercise library by description, muscle, category and available equipment. Returns cues and contraindications."},
			func(ctx context.Context, env agent.ToolEnv, in searchIn) (agent.ToolResult, error) {
				var out []map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					es, err := s.SearchExercises(ctx, tx, in.Query, in.Equipment, in.Muscle, in.Category, 8)
					for _, e := range es {
						out = append(out, exBrief(e))
					}
					return err
				})
				return agent.ToolResult{Content: map[string]any{"exercises": out}}, err
			}),
		agent.NewTool(agent.Spec{Name: "find_exercise_alternatives", Label: "Finding exercise alternatives", Kind: agent.KindRead,
			Description: "Find substitutes for an exercise that train the same muscles, filtered by available equipment and injuries."},
			func(ctx context.Context, env agent.ToolEnv, in altIn) (agent.ToolResult, error) {
				id, err := parseUUID(in.ExerciseID, "exercise_id")
				if err != nil {
					return agent.ToolResult{}, err
				}
				var out []map[string]any
				err = env.Tx(ctx, func(tx pgx.Tx) error {
					alts, err := s.Alternatives(ctx, tx, id, in.Equipment, in.Injuries, 6)
					for _, a := range alts {
						b := exBrief(a.Exercise)
						b["similarity"] = a.Similarity
						out = append(out, b)
					}
					return err
				})
				return agent.ToolResult{Content: map[string]any{"alternatives": out}}, err
			}),
		agent.NewTool(agent.Spec{Name: "get_workout_program", Label: "Checking your workout program", Kind: agent.KindRead,
			Description: "Get the user's active workout program: each training day with its exercises, sets, rep range, RPE and rest. Use it before suggesting what to train today or changing the program."},
			func(ctx context.Context, env agent.ToolEnv, _ struct{}) (agent.ToolResult, error) {
				var out map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					p, err := ActiveProgramTx(ctx, tx)
					if errors.Is(err, pgx.ErrNoRows) {
						out = map[string]any{"found": false}
						return nil
					}
					if err != nil {
						return err
					}
					out = map[string]any{"found": true, "program": p}
					return nil
				})
				return agent.ToolResult{Content: out}, err
			}),
		agent.NewTool(agent.Spec{Name: "get_workout_history", Label: "Checking your training history", Kind: agent.KindRead,
			Description: "Get finished workout sessions (volume, sets) and weekly volume, plus personal records."},
			func(ctx context.Context, env agent.ToolEnv, in historyIn) (agent.ToolResult, error) {
				days := in.Days
				if days <= 0 || days > 180 {
					days = 28
				}
				var out map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					h, err := HistoryRangeTx(ctx, tx, time.Now().AddDate(0, 0, -days), profile.Timezone(ctx, tx))
					if err != nil {
						return err
					}
					prs, err := PRsTx(ctx, tx)
					if len(prs) > 15 {
						prs = prs[:15]
					}
					out = map[string]any{"sessions": h.Sessions, "weekly": h.Weekly, "recent_prs": prs}
					return err
				})
				return agent.ToolResult{Content: out}, err
			}),
		agent.NewTool(agent.Spec{Name: "suggest_next_loads", Label: "Calculating your next loads", Kind: agent.KindCompute,
			Description: "Deterministic progressive-overload suggestions (double progression, deload after two missed sessions) for exercises in the active session or given exercise ids. Notes: first_session, increase_load, add_reps, repeat, deload."},
			func(ctx context.Context, env agent.ToolEnv, in loadsIn) (agent.ToolResult, error) {
				var out []map[string]any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					if len(in.ExerciseIDs) == 0 {
						id, err := ActiveSessionIDTx(ctx, tx)
						if err != nil {
							return err
						}
						if id == nil {
							return fmt.Errorf("%w: no active session; pass exercise_ids", agent.ErrInvalidInput)
						}
						sess, err := LoadSessionTx(ctx, tx, *id)
						if err != nil {
							return err
						}
						for _, e := range sess.Exercises {
							out = append(out, map[string]any{"exercise": e.Exercise.Name, "exercise_id": e.Exercise.ID, "target": e.Target, "suggestion": e.Suggestion})
						}
						return nil
					}
					var ids []uuid.UUID
					for _, s := range in.ExerciseIDs {
						id, err := parseUUID(s, "exercise_ids")
						if err != nil {
							return err
						}
						ids = append(ids, id)
					}
					lib, err := ExercisesByID(ctx, tx, ids)
					if err != nil {
						return err
					}
					for _, id := range ids {
						e, ok := lib[id]
						if !ok {
							continue
						}
						hist, err := HistoryTx(ctx, tx, id, nil, 3)
						if err != nil {
							return err
						}
						out = append(out, map[string]any{"exercise": e.Name, "exercise_id": id, "target": DefaultTarget,
							"suggestion": SuggestLoad(hist, DefaultTarget, IsLower(e.PrimaryMuscles), e.Bodyweight())})
					}
					return nil
				})
				return agent.ToolResult{Content: map[string]any{"suggestions": out}}, err
			}),
		agent.NewTool(agent.Spec{Name: "log_workout_set", Label: "Logging your set", Kind: agent.KindWrite, Approval: agent.ApprovalAuto,
			Description: "Log one set to the user's active workout session (starts a session if none is active). Detects personal records. The user can undo."},
			func(ctx context.Context, env agent.ToolEnv, in logSetIn) (agent.ToolResult, error) {
				exID, err := parseUUID(in.ExerciseID, "exercise_id")
				if err != nil {
					return agent.ToolResult{}, err
				}
				var res agent.ToolResult
				err = env.Tx(ctx, func(tx pgx.Tx) error {
					sid, _, err := StartSessionTx(ctx, tx, env.UserID, nil)
					if err != nil {
						return err
					}
					set, pr, err := LogSetTx(ctx, tx, env.UserID, sid, SetInput{ExerciseID: exID, Reps: in.Reps, WeightKG: in.WeightKG, RPE: in.RPE, IsWarmup: in.IsWarmup})
					if err != nil {
						return err
					}
					res = agent.ToolResult{Content: map[string]any{"logged": true, "session_id": sid, "set": set, "pr": pr},
						Undo: &agent.UndoRef{Kind: UndoWorkoutSet, TargetID: set.ID}}
					return nil
				})
				return res, err
			}),
		agent.NewTool(agent.Spec{Name: "propose_workout_change", Label: "Preparing a program change", Kind: agent.KindWrite, Approval: agent.ApprovalConfirm,
			Description: "Propose edits to the active workout program (swap, update sets/reps/RPE/rest, add or remove exercises, e.g. a deload). The app validates volume and safety; the user approves the card before anything changes."},
			func(ctx context.Context, env agent.ToolEnv, in WorkoutChange) (agent.ToolResult, error) {
				if len(in.Ops) == 0 || len(in.Ops) > 20 {
					return agent.ToolResult{}, fmt.Errorf("%w: 1-20 ops required", agent.ErrInvalidInput)
				}
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					p, err := ActiveProgramTx(ctx, tx)
					if err != nil {
						return fmt.Errorf("%w: no active program", agent.ErrInvalidInput)
					}
					days, err := ApplyChanges(p.raw, in.Ops)
					if err != nil {
						return fmt.Errorf("%w: %v", agent.ErrInvalidInput, err)
					}
					if err := ValidateActiveTx(ctx, tx, env.UserID, days, p.DaysPerWeek); err != nil {
						return fmt.Errorf("%w: %v", agent.ErrInvalidInput, err)
					}
					return nil
				})
				if err != nil {
					return agent.ToolResult{}, err
				}
				summary := fmt.Sprintf("Workout program: %d change(s). %s", len(in.Ops), kit.Truncate(in.Reason, 140))
				return agent.ToolResult{Content: map[string]any{"proposed": true, "awaiting_user_approval": true},
					Action: &agent.ProposedAction{Kind: ActionWorkoutChange, Summary: summary, Payload: in}}, nil
			}),
	}
}

// Register adds tools, the workout_set undo and the workout_change executor.
func (s *Service) Register(reg *agent.Registry) {
	reg.Register(s.Tools()...)
	reg.RegisterUndo(UndoWorkoutSet, func(ctx context.Context, env agent.ToolEnv, id uuid.UUID) error {
		return env.Tx(ctx, func(tx pgx.Tx) error { return DeleteSetTx(ctx, tx, id) })
	})
	reg.RegisterAction(ActionWorkoutChange, func(ctx context.Context, env agent.ToolEnv, payload json.RawMessage) (any, error) {
		var ch WorkoutChange
		if err := json.Unmarshal(payload, &ch); err != nil {
			return nil, err
		}
		var p Program
		err := env.Tx(ctx, func(tx pgx.Tx) error {
			cur, err := ActiveProgramTx(ctx, tx)
			if err != nil {
				return err
			}
			days, err := ApplyChanges(cur.raw, ch.Ops)
			if err != nil {
				return err
			}
			if err := ValidateActiveTx(ctx, tx, env.UserID, days, cur.DaysPerWeek); err != nil {
				return err
			}
			for _, d := range days {
				if err := saveDayTx(ctx, tx, d); err != nil {
					return err
				}
			}
			if s.OnProgramChanged != nil {
				if err := s.OnProgramChanged(ctx, tx, env.UserID); err != nil {
					return err
				}
			}
			p, err = ActiveProgramTx(ctx, tx)
			return err
		})
		return p, err
	})
}
