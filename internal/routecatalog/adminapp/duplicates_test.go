package adminapp

import (
	"bytes"
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

type fakeDuplicates struct {
	detectCalls int
	report      duplicates.DetectionReport
	detectErr   error

	resolveCalls int
	resolution   duplicates.ResolutionInput
	result       duplicates.ResolutionResult
	resolveErr   error
}

func (f *fakeDuplicates) Detect(_ context.Context, routeID uuid.UUID, revision int) (duplicates.DetectionReport, error) {
	f.detectCalls++
	f.report.SubjectRouteID, f.report.SubjectRevisionNumber = routeID, revision
	return f.report, f.detectErr
}

func (f *fakeDuplicates) Resolve(_ context.Context, input duplicates.ResolutionInput) (duplicates.ResolutionResult, error) {
	f.resolveCalls++
	f.resolution = input
	return f.result, f.resolveErr
}

var (
	dupSubject = uuid.MustParse("e0000000-0000-0000-0000-000000000005")
	dupFirst   = uuid.MustParse("10000000-0000-0000-0000-000000000001")
	dupSecond  = uuid.MustParse("20000000-0000-0000-0000-000000000002")
)

func duplicatesArgs() []string {
	return []string{"duplicates", "--route-id", dupSubject.String(), "--revision", "1"}
}

func TestDuplicates_ReportsTheCompleteCandidateSetInDeterministicOrder(t *testing.T) {
	private := "PRIVATE-TITLE"
	fake := &fakeDuplicates{report: duplicates.DetectionReport{Candidates: []duplicates.Candidate{
		{RouteID: dupSecond, MatchedRevisionIDs: []int64{31, 12}, MatchedRevisionNumbers: []int{3, 1}, MatchKind: duplicates.MatchKindLikely, RouteTitle: &private},
		{RouteID: dupFirst, MatchedRevisionIDs: []int64{7}, MatchedRevisionNumbers: []int{2}, MatchKind: duplicates.MatchKindExact, IsPublished: true},
	}}}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), duplicatesArgs(), &stdout, &stderr, connectWith(services{duplicates: fake}))

	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	want := "route_id: e0000000-0000-0000-0000-000000000005\n" +
		"revision_number: 1\n" +
		"candidate: route_id=10000000-0000-0000-0000-000000000001 kind=exact published=true revision_ids=7 revision_numbers=2\n" +
		"candidate: route_id=20000000-0000-0000-0000-000000000002 kind=likely published=false revision_ids=12,31 revision_numbers=1,3\n"
	if stdout.String() != want {
		t.Fatalf("got %q\nwant %q", stdout.String(), want)
	}
}

func TestDuplicates_EmptyResultIsStatedExplicitly(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), duplicatesArgs(), &stdout, &stderr, connectWith(services{duplicates: &fakeDuplicates{}}))
	if status != 0 || !strings.HasSuffix(stdout.String(), "revision_number: 1\ncandidates: none\n") {
		t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
	}
}

func TestDuplicates_FailuresNeverLookLikeAnEmptySet(t *testing.T) {
	secret := "PRIVATE postgres://u:secretpw@db-host SELECT track"
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   string
	}{
		{"not found", duplicates.ErrNotFound, 2, "route revision not found"},
		{"incomplete", duplicates.ErrSearchIncomplete, 1, "duplicate search is incomplete; no candidate list is available"},
		{"corrupt", fmt.Errorf("%w: %s", duplicates.ErrCorruptData, secret), 1, "stored route track data is corrupt"},
		{"storage", fmt.Errorf("%w: %s", duplicates.ErrStorageFailure, secret), 1, "duplicate search failed"},
		{"unknown", fmt.Errorf("unexpected %s", secret), 1, "duplicate search failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeDuplicates{detectErr: tc.err}
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), duplicatesArgs(), &stdout, &stderr, connectWith(services{duplicates: fake}))
			if status != tc.status || stderr.String() != "error: "+tc.want+"\n" || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func resolveArgs(decisionPath string) []string {
	return []string{"resolve-duplicate", "--route-id", dupSubject.String(), "--revision", "1",
		"--actor", "editora", "--decision", decisionPath}
}

func existingRouteDecision() string {
	return fmt.Sprintf(`{"kind":"existing_route","candidate_route_ids":[%q,%q],"candidate_revision_ids":[7,12,31],"target_route_id":%q}`,
		dupFirst, dupSecond, dupFirst)
}

func TestResolveDuplicate_ExistingRouteReportsTheNewPrivateRevision(t *testing.T) {
	now := time.Date(2026, 9, 28, 14, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
	newRoute, newNumber, newID := dupFirst, 4, int64(88)
	fake := &fakeDuplicates{result: duplicates.ResolutionResult{
		DecisionID: 5, DecisionKind: duplicates.DecisionKindExistingRoute,
		SourceRouteID: dupSubject, SourceRevisionNumber: 1,
		NewRouteID: &newRoute, NewRevisionNumber: &newNumber, NewRevisionID: &newID,
	}}
	svc := services{duplicates: fake, now: func() time.Time { return now }}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), resolveArgs(writeJSONFile(t, existingRouteDecision())), &stdout, &stderr, connectWith(svc))

	if status != 0 || stderr.Len() != 0 {
		t.Fatalf("status=%d stderr=%q", status, stderr.String())
	}
	target := dupFirst
	want := duplicates.ResolutionInput{
		SourceRouteID: dupSubject, SourceRevisionNumber: 1,
		DecisionKind: duplicates.DecisionKindExistingRoute, Actor: "editora", DecidedAt: now.UTC(),
		CandidateRouteIDs: []uuid.UUID{dupFirst, dupSecond}, CandidateRevisionIDs: []int64{7, 12, 31},
		TargetRouteID: &target,
	}
	if !reflect.DeepEqual(fake.resolution, want) || fake.resolution.DecidedAt.Location() != time.UTC {
		t.Fatalf("got %+v\nwant %+v", fake.resolution, want)
	}
	wantOut := "decision_id: 5\ndecision: existing_route\n" +
		"route_id: 10000000-0000-0000-0000-000000000001\nrevision_id: 88\nrevision_number: 4\n" +
		"source_route_id: e0000000-0000-0000-0000-000000000005\nsource_revision_number: 1\n"
	if stdout.String() != wantOut {
		t.Fatalf("got %q\nwant %q", stdout.String(), wantOut)
	}
}

func TestResolveDuplicate_DistinctIdentityKeepsTheSourceAndHidesTheReason(t *testing.T) {
	body := fmt.Sprintf(`{"kind":"distinct_identity","candidate_route_ids":[%q],"candidate_revision_ids":[7],"reason":"PRIVATE-RATIONALE"}`, dupFirst)
	fake := &fakeDuplicates{result: duplicates.ResolutionResult{
		DecisionID: 6, DecisionKind: duplicates.DecisionKindDistinctIdentity, SourceRouteID: dupSubject, SourceRevisionNumber: 1,
	}}
	var stdout, stderr bytes.Buffer

	status := run(context.Background(), resolveArgs(writeJSONFile(t, body)), &stdout, &stderr, connectWith(services{duplicates: fake, now: time.Now}))

	if status != 0 || fake.resolution.Reason == nil || *fake.resolution.Reason != "PRIVATE-RATIONALE" || fake.resolution.TargetRouteID != nil {
		t.Fatalf("status=%d stderr=%q input=%+v", status, stderr.String(), fake.resolution)
	}
	want := "decision_id: 6\ndecision: distinct_identity\nroute_id: e0000000-0000-0000-0000-000000000005\nrevision_number: 1\n"
	if stdout.String() != want {
		t.Fatalf("got %q\nwant %q", stdout.String(), want)
	}
}

func TestResolveDuplicate_RejectsInvalidDecisionFiles(t *testing.T) {
	first, second := dupFirst.String(), dupSecond.String()
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"unknown key", `{"kind":"distinct_identity","source_route_id":"x"}`, `unknown field "source_route_id"`},
		{"missing kind", `{"candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1],"reason":"r"}`, `field "kind" must be "existing_route" or "distinct_identity"`},
		{"invalid kind", `{"kind":"merge","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1]}`, `field "kind" must be "existing_route" or "distinct_identity"`},
		{"no candidates", `{"kind":"distinct_identity","candidate_route_ids":[],"candidate_revision_ids":[1],"reason":"r"}`, `field "candidate_route_ids" must list the reported candidate routes`},
		{"no revisions", `{"kind":"distinct_identity","candidate_route_ids":["` + first + `"],"reason":"r"}`, `field "candidate_revision_ids" must list the reported candidate revisions`},
		{"bad uuid", `{"kind":"distinct_identity","candidate_route_ids":["PRIVATE-VALUE"],"candidate_revision_ids":[1],"reason":"r"}`, `field "candidate_route_ids" must contain route UUIDs`},
		{"revision type", `{"kind":"distinct_identity","candidate_route_ids":["` + first + `"],"candidate_revision_ids":["PRIVATE-VALUE"],"reason":"r"}`, `field "candidate_revision_ids" has the wrong type`},
		{"existing without target", `{"kind":"existing_route","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1]}`, `field "target_route_id" is required for existing_route`},
		{"existing with reason", `{"kind":"existing_route","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1],"target_route_id":"` + first + `","reason":"PRIVATE-VALUE"}`, `field "reason" must be omitted for existing_route`},
		{"existing with null reason", `{"kind":"existing_route","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1],"target_route_id":"` + first + `","reason":null}`, `field "reason" must be omitted for existing_route`},
		{"bad target", `{"kind":"existing_route","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1],"target_route_id":"PRIVATE-VALUE"}`, `field "target_route_id" must be a route UUID`},
		{"target wrong type", `{"kind":"existing_route","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1],"target_route_id":42}`, `field "target_route_id" has the wrong type`},
		{"distinct without reason", `{"kind":"distinct_identity","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1]}`, `field "reason" is required for distinct_identity`},
		{"distinct blank reason", `{"kind":"distinct_identity","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1],"reason":" \t"}`, `field "reason" is required for distinct_identity`},
		{"reason wrong type", `{"kind":"distinct_identity","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1],"reason":42}`, `field "reason" has the wrong type`},
		{"distinct with target", `{"kind":"distinct_identity","candidate_route_ids":["` + first + `","` + second + `"],"candidate_revision_ids":[1],"reason":"r","target_route_id":"` + first + `"}`, `field "target_route_id" must be omitted for distinct_identity`},
		{"distinct with null target", `{"kind":"distinct_identity","candidate_route_ids":["` + first + `"],"candidate_revision_ids":[1],"reason":"r","target_route_id":null}`, `field "target_route_id" must be omitted for distinct_identity`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), resolveArgs(writeJSONFile(t, tc.body)), &stdout, &stderr, refuseConnect(t))
			if status != 2 || stderr.String() != "error: --decision: "+tc.want+"\n" || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}

func TestResolveDuplicate_UseCaseErrorsAreClassified(t *testing.T) {
	secret := "PRIVATE-RATIONALE postgres://u:secretpw@db-host INSERT INTO route_duplicate_resolutions"
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   string
	}{
		{"invalid", duplicates.ErrInvalidInput, 2, "invalid duplicate resolution"},
		{"not found", duplicates.ErrNotFound, 2, "route revision not found"},
		{"published", duplicates.ErrSourceAlreadyPublished, 2, "source revision is already published"},
		{"consumed", duplicates.ErrSourceAlreadyConsumed, 2, "source revision was already resolved into an existing route"},
		{"target", duplicates.ErrInvalidTargetRoute, 2, "chosen target route is not among the matching candidates"},
		{"stale", duplicates.ErrStaleCandidates, 2, "candidate set is stale; rerun 'admin route duplicates' and submit the complete current set"},
		{"conflict", duplicates.ErrConflict, 2, "a conflicting duplicate resolution is already recorded"},
		{"corrupt", fmt.Errorf("%w: %s", duplicates.ErrCorruptData, secret), 1, "stored route track data is corrupt"},
		{"storage", fmt.Errorf("%w: %s", duplicates.ErrStorageFailure, secret), 1, "could not record duplicate resolution"},
		{"unknown", fmt.Errorf("unexpected %s", secret), 1, "could not record duplicate resolution"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeDuplicates{resolveErr: tc.err}
			var stdout, stderr bytes.Buffer
			status := run(context.Background(), resolveArgs(writeJSONFile(t, existingRouteDecision())), &stdout, &stderr,
				connectWith(services{duplicates: fake, now: time.Now}))
			if status != tc.status || stderr.String() != "error: "+tc.want+"\n" || stdout.Len() != 0 {
				t.Fatalf("status=%d stdout=%q stderr=%q", status, stdout.String(), stderr.String())
			}
		})
	}
}
