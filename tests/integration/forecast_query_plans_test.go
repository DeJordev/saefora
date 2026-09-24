//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/reads"
)

const (
	// queryPlanDepth is the committed test's shallow depth D, in daily runs;
	// the test compares it with 2D. Below about 28 runs the newest run is a
	// large enough share of forecast_values that the planner's choice between
	// an index and a sequential scan follows ANALYZE's random sample, so the
	// measurement would not be repeatable with the query planner's random sample.
	queryPlanDepth = 56
	// queryPlanTargets and queryPlanHours model a representative workload:
	// 20-30 targets and four hourly forecast days per run.
	queryPlanTargets = 30
	queryPlanHours   = 96
	// queryPlanDepthEnv overrides D for the manual evidence run and makes the
	// test log each statement's text plan.
	queryPlanDepthEnv = "SAEFORA_QUERY_PLAN_DEPTH"
	// queryPlanRatio and queryPlanSlack bound one statement's shared buffers
	// at 2D by those at D: ratio × buffers(D) + slack. The ratio absorbs an
	// extra B-tree level in the large indexes; the slack absorbs the planner
	// picking another plan for a small table, which moved one statement by at
	// most 20 buffers across measurements. A statement that scans history
	// roughly doubles and exceeds both.
	queryPlanRatio = 1.10
	queryPlanSlack = 20
)

// TestForecastQueryPlans checks that the cost of a current read and of the
// first range page does not grow with archive depth. Cost is the number of
// shared buffers each statement the reader issues touches, which, unlike
// latency, does not depend on machine speed or cache warmth.
func TestForecastQueryPlans(t *testing.T) {
	depth, evidence := queryPlanDepthSetting(t)
	recorder := &statementRecorder{}
	pool := newVolumePool(t, recorder)
	p := planProbe{
		t:        t,
		f:        newVolumeFixture(t, pool, queryPlanTargets, queryPlanHours),
		reader:   forecastpostgres.NewSeriesReader(pool),
		recorder: recorder,
		evidence: evidence,
	}

	measures := []struct {
		read    string
		measure func() []statementCost
	}{
		{"current", p.current},
		{"range", p.rangePage},
	}
	p.f.deepen(depth)
	shallow := make([][]statementCost, len(measures))
	for i, m := range measures {
		shallow[i] = m.measure()
	}
	p.f.deepen(2 * depth)
	for i, m := range measures {
		assertBoundedGrowth(t, m.read, shallow[i], m.measure(), depth)
	}
}

func queryPlanDepthSetting(t *testing.T) (int, bool) {
	t.Helper()
	value := os.Getenv(queryPlanDepthEnv)
	if value == "" {
		return queryPlanDepth, false
	}
	depth, err := strconv.Atoi(value)
	if err != nil || depth < reads.MaxRunPageSize {
		t.Fatalf("%s must be an integer of at least %d", queryPlanDepthEnv, reads.MaxRunPageSize)
	}
	return depth, true
}

// planProbe runs a read over the volume fixture and measures the statements
// it issued. With evidence set, it also logs each statement's text plan.
type planProbe struct {
	t        *testing.T
	f        *volumeFixture
	reader   *forecastpostgres.SeriesReader
	recorder *statementRecorder
	evidence bool
}

// current reads every fixture revision at the promoted run, checks the
// result is complete and measures the statements the read issued.
func (p planProbe) current() []statementCost {
	t, f := p.t, p.f
	t.Helper()
	snapshot, err := p.reader.ReadCurrent(context.Background(), f.model, volumeGrid, f.revisionIDs())
	if err != nil {
		t.Fatalf("read current: %v", err)
	}
	if !snapshot.ModelRun.Equal(f.newest) || len(snapshot.Series) != queryPlanTargets {
		t.Fatalf("current read = run %s with %d series, want run %s with %d", snapshot.ModelRun, len(snapshot.Series), f.newest, queryPlanTargets)
	}
	for _, series := range snapshot.Series {
		assertVolumeSeries(t, f, series)
	}
	return p.explain("current")
}

// rangePage reads the first full page of one revision's runs, newest first,
// checks it is complete and measures the statements the read issued.
func (p planProbe) rangePage() []statementCost {
	t, f := p.t, p.f
	t.Helper()
	page, err := p.reader.ReadRange(context.Background(), reads.RunRange{
		Model:    f.model,
		Grid:     volumeGrid,
		Revision: forecast.TargetRevisionID(f.revisions[0]),
		From:     f.run(f.depth - 1),
		To:       f.newest,
		Limit:    reads.MaxRunPageSize,
	})
	if err != nil {
		t.Fatalf("read range: %v", err)
	}
	if len(page.Series) != reads.MaxRunPageSize {
		t.Fatalf("range page holds %d runs, want %d", len(page.Series), reads.MaxRunPageSize)
	}
	for i, series := range page.Series {
		if !series.ModelRun.Equal(f.run(i)) {
			t.Fatalf("range page run %d = %s, want %s", i, series.ModelRun, f.run(i))
		}
		assertVolumeSeries(t, f, series)
	}
	return p.explain("range")
}

// assertVolumeSeries guards against a broken fixture passing as cheap: every
// series must hold the full width the generator wrote.
func assertVolumeSeries(t *testing.T, f *volumeFixture, series reads.Series) {
	t.Helper()
	absences := f.absences(series.TargetRevision)
	values := queryPlanHours*volumeVariableCount - absences
	solarDays := queryPlanHours / 24
	if len(series.Values) != values || len(series.Absences) != absences || len(series.SkyConditions) != queryPlanHours ||
		len(series.SolarDays) != solarDays || series.Coverage != reads.CoverageAttempted {
		t.Fatalf("series rev %d run %s = %d values, %d absences, %d sky, %d solar, coverage %s; want %d, %d, %d, %d, %s",
			series.TargetRevision, series.ModelRun, len(series.Values), len(series.Absences), len(series.SkyConditions),
			len(series.SolarDays), series.Coverage, values, absences, queryPlanHours, solarDays, reads.CoverageAttempted)
	}
}

// statementCost is the shared buffers one reader statement touched.
type statementCost struct {
	name    string
	buffers int64
}

// explain re-runs each statement recorded since the last call under EXPLAIN
// (ANALYZE, BUFFERS) with its original arguments, in a read-only transaction
// like the reader's own.
func (p planProbe) explain(read string) []statementCost {
	t := p.t
	t.Helper()
	ctx := context.Background()
	statements := p.recorder.take()
	tx, err := p.f.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin explain transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	costs := make([]statementCost, 0, len(statements))
	for _, statement := range statements {
		var plan string
		if err := tx.QueryRow(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)\n"+statement.sql, statement.args...).Scan(&plan); err != nil {
			t.Fatalf("explain %s: %v", statement.name, err)
		}
		costs = append(costs, statementCost{name: statement.name, buffers: planBuffers(t, plan)})
		if p.evidence {
			logTextPlan(t, tx, read, statement)
		}
	}
	return costs
}

// planBuffers returns the shared blocks the top plan node touched, which
// include those of every node below it. Planning buffers are excluded.
func planBuffers(t *testing.T, plan string) int64 {
	t.Helper()
	var explained []struct {
		Plan struct {
			SharedHit  int64 `json:"Shared Hit Blocks"`
			SharedRead int64 `json:"Shared Read Blocks"`
		} `json:"Plan"`
	}
	if err := json.Unmarshal([]byte(plan), &explained); err != nil || len(explained) != 1 {
		t.Fatalf("decode plan %q: %v", plan, err)
	}
	return explained[0].Plan.SharedHit + explained[0].Plan.SharedRead
}

func logTextPlan(t *testing.T, tx pgx.Tx, read string, statement recordedStatement) {
	t.Helper()
	rows, err := tx.Query(context.Background(), "EXPLAIN (ANALYZE, BUFFERS)\n"+statement.sql, statement.args...)
	if err != nil {
		t.Fatalf("explain %s as text: %v", statement.name, err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("read text plan of %s: %v", statement.name, err)
	}
	t.Logf("%s read, plan of %s:\n%s", read, statement.name, strings.Join(lines, "\n"))
}

// assertBoundedGrowth fails when a statement touches more buffers at 2D than
// the margin allows over D. Both reads must issue the same statements.
func assertBoundedGrowth(t *testing.T, read string, shallow, deep []statementCost, depth int) {
	t.Helper()
	if len(shallow) != len(deep) {
		t.Fatalf("%s read issued %d statements at %d runs and %d at %d", read, len(shallow), depth, len(deep), 2*depth)
	}
	for i := range shallow {
		if shallow[i].name != deep[i].name {
			t.Fatalf("%s read statement %d is %s at %d runs and %s at %d", read, i, shallow[i].name, depth, deep[i].name, 2*depth)
		}
		t.Logf("%s read, %s: %d shared buffers at %d runs, %d at %d", read, shallow[i].name, shallow[i].buffers, depth, deep[i].buffers, 2*depth)
		limit := int64(queryPlanRatio*float64(shallow[i].buffers)) + queryPlanSlack
		if deep[i].buffers > limit {
			t.Errorf("%s read, %s: %d shared buffers at %d runs exceed the limit of %d", read, deep[i].name, deep[i].buffers, 2*depth, limit)
		}
	}
}

// recordedStatement is one sqlc query a traced connection ran.
type recordedStatement struct {
	name string
	sql  string
	args []any
}

// statementRecorder is a pgx tracer that keeps the sqlc queries its
// connections run, identified by their "-- name:" header, until take
// returns them. Transaction control, fixture SQL and the EXPLAIN replays
// carry no such header and are skipped.
type statementRecorder struct {
	mu         sync.Mutex
	statements []recordedStatement
}

func (r *statementRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	header, _, _ := strings.Cut(data.SQL, "\n")
	name, ok := strings.CutPrefix(header, "-- name: ")
	if !ok {
		return ctx
	}
	name, _, _ = strings.Cut(name, " ")
	r.mu.Lock()
	defer r.mu.Unlock()
	r.statements = append(r.statements, recordedStatement{name: name, sql: data.SQL, args: data.Args})
	return ctx
}

func (r *statementRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (r *statementRecorder) take() []recordedStatement {
	r.mu.Lock()
	defer r.mu.Unlock()
	statements := r.statements
	r.statements = nil
	return statements
}
