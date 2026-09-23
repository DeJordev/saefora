package operations

import (
	"context"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// RunPointer identifies the run a current-run pointer references.
type RunPointer struct {
	ID       forecast.RunID
	ModelRun time.Time
}

// RunState is the observed and promoted run of one model and grid. Either
// pointer is nil until that state has been recorded.
type RunState struct {
	Model    string
	Grid     string
	Observed *RunPointer
	Promoted *RunPointer
}

// CompletedSyncJob is a sync job whose terminal summary was recorded.
type CompletedSyncJob struct {
	ID      SyncJobID
	Summary SyncJobSummary
}

// CompletedPruneJob is one finished retention-cleanup summary.
type CompletedPruneJob struct {
	ID      PruneJobID
	Summary PruneJobSummary
}

// PruneJobID identifies one durable prune invocation.
type PruneJobID int64

// PruneOutcome is a terminal prune result.
type PruneOutcome string

// PruneFailureCategory is a safe classification of a failed prune.
type PruneFailureCategory string

// Supported prune outcomes and safe failure categories.
const (
	PruneOutcomeComplete    PruneOutcome         = "complete"
	PruneOutcomeFailed      PruneOutcome         = "failed"
	PruneOutcomeCanceled    PruneOutcome         = "canceled"
	PruneFailurePersistence PruneFailureCategory = "persistence"
	PruneFailureCanceled    PruneFailureCategory = "canceled"
	PruneFailureUnknown     PruneFailureCategory = "unknown"
)

// PruneJobSummary is the safe, durable result of one prune invocation.
type PruneJobSummary struct {
	StartedAt        time.Time
	FinishedAt       time.Time
	Outcome          PruneOutcome
	FailureCategory  *PruneFailureCategory
	RawResponses     int64
	PointGenerations int64
}

// UnfinishedSyncJob is a sync job without a recorded outcome. It is either
// still running or was interrupted before its summary was written; the
// archive cannot tell the two apart.
type UnfinishedSyncJob struct {
	ID        SyncJobID
	StartedAt time.Time
	RunID     *forecast.RunID
}

// ArchiveGap is one recorded interval without an observed run.
type ArchiveGap struct {
	Model    string
	Grid     string
	StartsAt time.Time
	EndsAt   time.Time
}

// OperationalStatus is one coherent, privacy-safe snapshot of monitored
// ingestion state. LastCompleted is the most recently finished job of any
// outcome; LastSuccessful is the most recently finished complete or partial
// job, the outcomes that promote a run. Unfinished is set only when the most
// recent job without an outcome started after LastCompleted, so a row left by
// an interrupted worker never masks a later completed sync.
type OperationalStatus struct {
	Runs                []RunState
	LastCompleted       *CompletedSyncJob
	LastSuccessful      *CompletedSyncJob
	Unfinished          *UnfinishedSyncJob
	GapCount            int
	LatestGap           *ArchiveGap
	LastPrune           *CompletedPruneJob
	LastSuccessfulPrune *CompletedPruneJob
}

// Empty reports whether no run, job or gap has been recorded yet.
func (status OperationalStatus) Empty() bool {
	return len(status.Runs) == 0 && status.LastCompleted == nil && status.Unfinished == nil && status.GapCount == 0 && status.LastPrune == nil
}

// StatusReader reads the operational status for human operators.
type StatusReader interface {
	ReadStatus(ctx context.Context) (OperationalStatus, error)
}
