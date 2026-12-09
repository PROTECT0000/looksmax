// Package kit holds small helpers shared by the domain modules (dates, validation, rounding, text checks).
// It must not import any domain package.
package kit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"looksmax/internal/ai/safety"
	"looksmax/internal/httpx"
	"looksmax/internal/llm"
)

// DateLayout is the API date format.
const DateLayout = "2006-01-02"

// Errs collects field validation errors and converts them to an httpx validation error.
type Errs map[string]string

func (e Errs) Add(field, msg string) {
	if _, ok := e[field]; !ok {
		e[field] = msg
	}
}

// Check adds msg for field when cond is false.
func (e Errs) Check(cond bool, field, msg string) {
	if !cond {
		e.Add(field, msg)
	}
}

// Err returns nil when there are no errors.
func (e Errs) Err() error {
	if len(e) == 0 {
		return nil
	}
	return httpx.Validation(map[string]string(e))
}

// PathUUID parses a chi URL parameter as a UUID (404 when malformed).
func PathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, httpx.ErrNotFound
	}
	return id, nil
}

// QueryInt reads an integer query parameter with a default and bounds.
func QueryInt(r *http.Request, name string, def, min, max int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	return max0(min, minInt(v, max))
}

func max0(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// NotFound maps pgx.ErrNoRows to a 404 API error.
func NotFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	return err
}

// LLMError maps LLM failures to API errors (quota → 429, refusal → 422).
func LLMError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, llm.ErrQuotaExceeded):
		return httpx.ErrQuota
	case errors.Is(err, llm.ErrRefusal):
		return httpx.NewError(http.StatusUnprocessableEntity, "ai_refused", "the AI declined this request")
	case errors.Is(err, llm.ErrInvalidStructuredOutput):
		return httpx.NewError(http.StatusBadGateway, "ai_invalid_output", "the AI returned an invalid answer, please try again")
	case errors.Is(err, context.DeadlineExceeded):
		return httpx.NewError(http.StatusGatewayTimeout, "ai_timeout", "the AI took too long, please try again")
	}
	return err
}

// Location loads a time zone, defaulting to Asia/Jakarta.
func Location(tz string) *time.Location {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc
		}
	}
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}

// LocalToday returns today's date (midnight UTC-normalized date value) in tz.
func LocalToday(now time.Time, tz string) time.Time {
	l := now.In(Location(tz))
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

// ParseDate parses YYYY-MM-DD into a UTC midnight date.
func ParseDate(s string) (time.Time, error) {
	return time.Parse(DateLayout, s)
}

// DateOr parses s or returns def when s is empty. Invalid dates produce a validation error.
func DateOr(s string, def time.Time) (time.Time, error) {
	if s == "" {
		return def, nil
	}
	d, err := ParseDate(s)
	if err != nil {
		return def, httpx.Validation(map[string]string{"date": "must be YYYY-MM-DD"})
	}
	return d, nil
}

// Date is a calendar date that marshals as YYYY-MM-DD.
type Date time.Time

func (d Date) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Time(d).Format(DateLayout))
}

func (d *Date) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	t, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = Date(t)
	return nil
}

func (d Date) Time() time.Time { return time.Time(d) }
func (d Date) String() string  { return time.Time(d).Format(DateLayout) }

// ISOWeekday returns 1 (Monday) .. 7 (Sunday).
func ISOWeekday(t time.Time) int {
	wd := int(t.Weekday())
	if wd == 0 {
		return 7
	}
	return wd
}

// WeekStart returns the Monday of t's ISO week (date only).
func WeekStart(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return d.AddDate(0, 0, -(ISOWeekday(d) - 1))
}

// Round1 rounds to one decimal.
func Round1(v float64) float64 { return math.Round(v*10) / 10 }

// Round2 rounds to two decimals.
func Round2(v float64) float64 { return math.Round(v*100) / 100 }

// Clamp limits v to [lo, hi].
func Clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// Truncate cuts s to at most n runes, adding an ellipsis when cut.
func Truncate(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// NormalizeText lowercases, strips punctuation and collapses whitespace (used for dedupe keys).
func NormalizeText(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space && b.Len() > 0 {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// Contains reports whether list contains v.
func Contains[T comparable](list []T, v T) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// OneOf reports whether v is one of the allowed values.
func OneOf(v string, allowed ...string) bool { return Contains(allowed, v) }

// Ptr returns a pointer to v.
func Ptr[T any](v T) *T { return &v }

// JSONB marshals v for a jsonb column (nil slices become []).
func JSONB(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("kit.JSONB: %v", err))
	}
	return b
}

// demeaningSlang is looks-rating slang that must never appear in user-facing AI output (tone rule).
var demeaningSlang = regexp.MustCompile(`(?i)\b(subhuman|psl|mogg?(ing|ed)|it'?s over|incel|looksmatch|truecel|ugly\s+as)\b`)

// ContainsBannedAdvice reports banned advice (safety.ContainsBannedAdvice categories) or demeaning slang in s.
func ContainsBannedAdvice(s string) (string, bool) {
	if cats := safety.ContainsBannedAdvice(s); len(cats) > 0 {
		return strings.Join(cats, ","), true
	}
	m := demeaningSlang.FindString(s)
	return m, m != ""
}

// ContainsBannedJSON checks every string in a JSON-encodable value.
func ContainsBannedJSON(v any) (string, bool) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", false
	}
	return ContainsBannedAdvice(string(b))
}

// Age returns full years between birth and now.
func Age(birth, now time.Time) int {
	y := now.Year() - birth.Year()
	if now.Month() < birth.Month() || (now.Month() == birth.Month() && now.Day() < birth.Day()) {
		y--
	}
	return y
}

// Clone copies a slice.
func Clone[T any](s []T) []T { return append([]T(nil), s...) }
