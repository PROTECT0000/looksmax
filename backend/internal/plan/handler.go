package plan

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/agent"
	"looksmax/internal/analytics"
	"looksmax/internal/app/kit"
	"looksmax/internal/httpx"
	"looksmax/internal/onboarding/profile"
)

const ActionPlanChange = "plan_change"

func (s *Service) Routes(r chi.Router) {
	r.Get("/plans/active", httpx.Handler(s.active))
	r.Post("/plans/regenerate", httpx.Handler(s.regenerate))
	r.Get("/tasks/today", httpx.Handler(s.today))
	r.Post("/tasks/{id}/complete", httpx.Handler(s.complete))
	r.Delete("/tasks/{id}/complete", httpx.Handler(s.uncomplete))
}

func (s *Service) active(w http.ResponseWriter, r *http.Request) error {
	var p Plan
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		var err error
		p, err = ActivePlanTx(r.Context(), tx)
		return err
	})
	if err != nil {
		return kit.NotFound(err)
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

func (s *Service) regenerate(w http.ResponseWriter, r *http.Request) error {
	id, err := s.Jobs.Enqueue(r.Context(), httpx.UserID(r.Context()), JobPlan, map[string]any{})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusAccepted, map[string]uuid.UUID{"job_id": id})
	return nil
}

func (s *Service) today(w http.ResponseWriter, r *http.Request) error {
	var v TodayView
	err := s.DB.WithUserTx(r.Context(), httpx.UserID(r.Context()), func(tx pgx.Tx) error {
		today := kit.LocalToday(s.now(), profile.Timezone(r.Context(), tx))
		date, err := kit.DateOr(r.URL.Query().Get("date"), today)
		if err != nil {
			return err
		}
		v, err = TodayTx(r.Context(), tx, date, today)
		return err
	})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, v)
	return nil
}

func (s *Service) setCompleted(w http.ResponseWriter, r *http.Request, done bool) error {
	id, err := kit.PathUUID(r, "id")
	if err != nil {
		return err
	}
	dateStr := r.URL.Query().Get("date")
	if done && r.ContentLength != 0 {
		var in struct {
			Date string `json:"date"`
		}
		if err := httpx.Decode(r, &in); err != nil {
			return err
		}
		dateStr = in.Date
	}
	uid := httpx.UserID(r.Context())
	var p Progress
	var module string
	err = s.DB.WithUserTx(r.Context(), uid, func(tx pgx.Tx) error {
		today := kit.LocalToday(s.now(), profile.Timezone(r.Context(), tx))
		date, err := kit.DateOr(dateStr, today)
		if err != nil {
			return err
		}
		p, module, err = s.SetCompletedTx(r.Context(), tx, uid, id, date, today, done)
		return err
	})
	if err != nil {
		return err
	}
	if module != "" {
		s.Tracker.Track(r.Context(), &uid, analytics.EventTaskCompleted, map[string]any{"module": module, "streak": p.Streak})
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

func (s *Service) complete(w http.ResponseWriter, r *http.Request) error {
	return s.setCompleted(w, r, true)
}
func (s *Service) uncomplete(w http.ResponseWriter, r *http.Request) error {
	return s.setCompleted(w, r, false)
}

// ---------------------------------------------------------------------------
// plan_change action + tools
// ---------------------------------------------------------------------------

type PlanChangeOp struct {
	Op     string    `json:"op" jsonschema:"enum=add,enum=remove,enum=edit"`
	TaskID string    `json:"task_id,omitempty" jsonschema:"description=Existing task id for remove/edit"`
	Task   *TaskSpec `json:"task,omitempty" jsonschema:"description=Full task for add/edit"`
}

type PlanChange struct {
	Changes []PlanChangeOp `json:"changes"`
	Reason  string         `json:"reason" jsonschema:"description=Why\\, one sentence in the user's language"`
}

// ValidateChange checks a plan_change payload against the active plan's task ids.
func ValidateChange(ch PlanChange, taskIDs map[uuid.UUID]bool) error {
	if len(ch.Changes) == 0 || len(ch.Changes) > 10 {
		return fmt.Errorf("1-10 changes required")
	}
	for i, c := range ch.Changes {
		switch c.Op {
		case "add":
			if c.Task == nil {
				return fmt.Errorf("change %d: task required", i)
			}
		case "edit", "remove":
			id, err := uuid.Parse(c.TaskID)
			if err != nil || !taskIDs[id] {
				return fmt.Errorf("change %d: task_id must be an active task of the plan", i)
			}
			if c.Op == "edit" && c.Task == nil {
				return fmt.Errorf("change %d: task required", i)
			}
		default:
			return fmt.Errorf("change %d: unknown op %q", i, c.Op)
		}
		if c.Task != nil {
			if err := ValidateTask(*c.Task); err != nil {
				return fmt.Errorf("change %d: %v", i, err)
			}
		}
	}
	return nil
}

func activeTaskIDs(ctx context.Context, tx pgx.Tx) (Plan, map[uuid.UUID]bool, error) {
	p, err := ActivePlanTx(ctx, tx)
	if err != nil {
		return p, nil, err
	}
	ids := map[uuid.UUID]bool{}
	for _, t := range p.Tasks {
		ids[t.ID] = true
	}
	return p, ids, nil
}

// ApplyChangeTx applies a validated plan_change.
func ApplyChangeTx(ctx context.Context, tx pgx.Tx, uid uuid.UUID, ch PlanChange) error {
	p, ids, err := activeTaskIDs(ctx, tx)
	if err != nil {
		return err
	}
	if err := ValidateChange(ch, ids); err != nil {
		return err
	}
	for i, c := range ch.Changes {
		switch c.Op {
		case "add":
			if _, err := insertTaskTx(ctx, tx, uid, p.ID, *c.Task, 50+i, map[string]any{"type": "coach"}); err != nil {
				return err
			}
		case "remove":
			if _, err := tx.Exec(ctx, `UPDATE plan_tasks SET active = false WHERE id = $1`, uuid.MustParse(c.TaskID)); err != nil {
				return err
			}
		case "edit":
			t := c.Task
			if _, err := tx.Exec(ctx, `UPDATE plan_tasks SET module = $2, title = $3, description = $4, slot = $5, schedule = $6, xp = $7 WHERE id = $1`,
				uuid.MustParse(c.TaskID), t.Module, strings.TrimSpace(t.Title), t.Description, t.Slot, kit.JSONB(t.Schedule), t.XP); err != nil {
				return err
			}
		}
	}
	return nil
}

type noInput struct{}

type todayIn struct {
	Date string `json:"date,omitempty" jsonschema:"description=YYYY-MM-DD; omit for today"`
}

func (s *Service) Tools() []agent.Tool {
	return []agent.Tool{
		agent.NewTool(agent.Spec{Name: "get_active_plan", Label: "Reading your plan", Kind: agent.KindRead,
			Description: "Get the user's active plan: headline, focus areas and all tasks with ids, modules, slots and schedules."},
			func(ctx context.Context, env agent.ToolEnv, _ noInput) (agent.ToolResult, error) {
				var out any
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					p, err := ActivePlanTx(ctx, tx)
					if err == pgx.ErrNoRows {
						out = map[string]any{"found": false}
						return nil
					}
					out = p
					return err
				})
				return agent.ToolResult{Content: out}, err
			}),
		agent.NewTool(agent.Spec{Name: "get_today_tasks", Label: "Checking today's tasks", Kind: agent.KindRead,
			Description: "Get the tasks due today (or a given date) with completion status, plus streak, XP and level."},
			func(ctx context.Context, env agent.ToolEnv, in todayIn) (agent.ToolResult, error) {
				var v TodayView
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					today := kit.LocalToday(s.now(), profile.Timezone(ctx, tx))
					date, err := kit.DateOr(in.Date, today)
					if err != nil {
						return fmt.Errorf("%w: date must be YYYY-MM-DD", agent.ErrInvalidInput)
					}
					v, err = TodayTx(ctx, tx, date, today)
					return err
				})
				return agent.ToolResult{Content: v}, err
			}),
		agent.NewTool(agent.Spec{Name: "propose_plan_change", Label: "Preparing a plan change", Kind: agent.KindWrite, Approval: agent.ApprovalConfirm,
			Description: "Propose adding, removing or editing tasks in the user's active plan (use task ids from get_active_plan). The user approves the card before anything changes. Do not add workout session tasks; those come from the workout program."},
			func(ctx context.Context, env agent.ToolEnv, in PlanChange) (agent.ToolResult, error) {
				err := env.Tx(ctx, func(tx pgx.Tx) error {
					_, ids, err := activeTaskIDs(ctx, tx)
					if err == pgx.ErrNoRows {
						return fmt.Errorf("%w: the user has no active plan", agent.ErrInvalidInput)
					}
					if err != nil {
						return err
					}
					if err := ValidateChange(in, ids); err != nil {
						return fmt.Errorf("%w: %v", agent.ErrInvalidInput, err)
					}
					return nil
				})
				if err != nil {
					return agent.ToolResult{}, err
				}
				var parts []string
				for _, c := range in.Changes {
					title := ""
					if c.Task != nil {
						title = " " + c.Task.Title
					}
					parts = append(parts, c.Op+title)
				}
				summary := "Plan: " + kit.Truncate(strings.Join(parts, "; "), 160)
				return agent.ToolResult{Content: map[string]any{"proposed": true, "awaiting_user_approval": true},
					Action: &agent.ProposedAction{Kind: ActionPlanChange, Summary: summary, Payload: in}}, nil
			}),
	}
}

// Register adds the tools and the plan_change executor.
func (s *Service) Register(reg *agent.Registry) {
	reg.Register(s.Tools()...)
	reg.RegisterAction(ActionPlanChange, func(ctx context.Context, env agent.ToolEnv, payload json.RawMessage) (any, error) {
		var ch PlanChange
		if err := json.Unmarshal(payload, &ch); err != nil {
			return nil, err
		}
		var p Plan
		err := env.Tx(ctx, func(tx pgx.Tx) error {
			if err := ApplyChangeTx(ctx, tx, env.UserID, ch); err != nil {
				return err
			}
			var err error
			p, err = ActivePlanTx(ctx, tx)
			return err
		})
		return p, err
	})
}

var _ = time.Now
