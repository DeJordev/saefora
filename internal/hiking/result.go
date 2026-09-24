package hiking

import "time"

// Category is a hiking-v1 condition classification.
type Category string

const (
	// CategoryFavorable means the condition satisfies the favourable range.
	CategoryFavorable Category = "favorable"
	// CategoryMixed means the condition falls in a mixed range.
	CategoryMixed Category = "mixed"
	// CategoryUnfavorable means the condition falls in an unfavourable range.
	CategoryUnfavorable Category = "unfavorable"
)

// EmptyReason explains a result with no candidate window.
type EmptyReason string

const (
	// EmptyNoHorizon means the forecast has no instant at or after the
	// first candidate start.
	EmptyNoHorizon EmptyReason = "no_horizon"
	// EmptyHorizonShorterThanDuration means the horizon ends before the
	// first candidate window would.
	EmptyHorizonShorterThanDuration EmptyReason = "horizon_shorter_than_duration"
)

// PointResult describes one evaluation point in caller order.
type PointResult struct {
	Order           int // 0-based caller position
	Reference       PointReference
	Altitude        *float64
	EffectivePoints []EffectivePoint
}

// Window is one candidate window [Start, End] on whole UTC hours.
type Window struct {
	Start time.Time
	End   time.Time
}

// Result is the evaluation of every candidate window in the horizon.
// Windows is non-nil and empty exactly when EmptyReason is set.
type Result struct {
	Model       string
	Grid        string
	ModelRun    time.Time
	Points      []PointResult
	Windows     []Window
	EmptyReason EmptyReason
}
