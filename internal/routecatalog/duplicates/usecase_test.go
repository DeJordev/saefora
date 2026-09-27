package duplicates_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

type fakeFinder struct {
	candidates []duplicates.Candidate
	err        error
}

func (f *fakeFinder) FindCandidates(_ context.Context, _ uuid.UUID, _ int) ([]duplicates.Candidate, error) {
	return f.candidates, f.err
}

type fakeStore struct {
	result duplicates.ResolutionResult
	err    error
}

func (s *fakeStore) ResolveDuplicate(_ context.Context, _ duplicates.ResolutionInput) (duplicates.ResolutionResult, error) {
	return s.result, s.err
}

func TestDetect_InputValidation(t *testing.T) {
	validID := uuid.New()
	tests := []struct {
		name    string
		routeID uuid.UUID
		revNum  int
		wantErr error
	}{
		{
			name:    "nil route id",
			routeID: uuid.Nil,
			revNum:  1,
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name:    "zero revision number",
			routeID: validID,
			revNum:  0,
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name:    "negative revision number",
			routeID: validID,
			revNum:  -1,
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name:    "overflow revision number",
			routeID: validID,
			revNum:  math.MaxInt32 + 1,
			wantErr: duplicates.ErrInvalidInput,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := duplicates.NewUseCase(&fakeFinder{}, &fakeStore{})
			_, err := uc.Detect(context.Background(), tc.routeID, tc.revNum)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestDetect_SuccessAndCandidates(t *testing.T) {
	routeID := uuid.New()
	candID := uuid.New()
	title := "Ruta do Río Barosa"
	expectedCandidates := []duplicates.Candidate{
		{
			RouteID:                candID,
			MatchedRevisionIDs:     []int64{10},
			MatchedRevisionNumbers: []int{1},
			MatchKind:              duplicates.MatchKindExact,
			RouteTitle:             &title,
			IsPublished:            true,
		},
	}

	finder := &fakeFinder{candidates: expectedCandidates}
	uc := duplicates.NewUseCase(finder, &fakeStore{})

	report, err := uc.Detect(context.Background(), routeID, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if report.SubjectRouteID != routeID {
		t.Fatalf("expected subject route id %v, got %v", routeID, report.SubjectRouteID)
	}
	if report.SubjectRevisionNumber != 1 {
		t.Fatalf("expected revision number 1, got %d", report.SubjectRevisionNumber)
	}
	if len(report.Candidates) != 1 {
		t.Fatalf("expected 1 candidate, got %d", len(report.Candidates))
	}
	if report.Candidates[0].RouteID != candID {
		t.Fatalf("expected candidate id %v, got %v", candID, report.Candidates[0].RouteID)
	}
}

func TestResolve_InputValidation(t *testing.T) {
	srcID := uuid.New()
	candID := uuid.New()
	now := time.Now()
	reason := "Ruta variante con diferente trazado final"

	baseInput := func() duplicates.ResolutionInput {
		return duplicates.ResolutionInput{
			SourceRouteID:        srcID,
			SourceRevisionNumber: 1,
			DecisionKind:         duplicates.DecisionKindDistinctIdentity,
			Actor:                "editor@example.com",
			DecidedAt:            now,
			CandidateRouteIDs:    []uuid.UUID{candID},
			CandidateRevisionIDs: []int64{10},
			Reason:               &reason,
		}
	}

	tests := []struct {
		name    string
		mutate  func(*duplicates.ResolutionInput)
		wantErr error
	}{
		{
			name: "nil source route id",
			mutate: func(in *duplicates.ResolutionInput) {
				in.SourceRouteID = uuid.Nil
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "zero source revision number",
			mutate: func(in *duplicates.ResolutionInput) {
				in.SourceRevisionNumber = 0
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "overflow source revision number",
			mutate: func(in *duplicates.ResolutionInput) {
				in.SourceRevisionNumber = math.MaxInt32 + 1
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "blank actor",
			mutate: func(in *duplicates.ResolutionInput) {
				in.Actor = "   "
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "zero decided at",
			mutate: func(in *duplicates.ResolutionInput) {
				in.DecidedAt = time.Time{}
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "empty candidate route ids",
			mutate: func(in *duplicates.ResolutionInput) {
				in.CandidateRouteIDs = nil
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "empty candidate revision ids",
			mutate: func(in *duplicates.ResolutionInput) {
				in.CandidateRevisionIDs = nil
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "invalid decision kind",
			mutate: func(in *duplicates.ResolutionInput) {
				in.DecisionKind = "unknown"
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "distinct identity without reason",
			mutate: func(in *duplicates.ResolutionInput) {
				in.Reason = nil
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "distinct identity with whitespace reason",
			mutate: func(in *duplicates.ResolutionInput) {
				empty := "   \n\t  "
				in.Reason = &empty
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "existing route without target route id",
			mutate: func(in *duplicates.ResolutionInput) {
				in.DecisionKind = duplicates.DecisionKindExistingRoute
				in.TargetRouteID = nil
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "existing route with distinct reason",
			mutate: func(in *duplicates.ResolutionInput) {
				in.DecisionKind = duplicates.DecisionKindExistingRoute
				in.TargetRouteID = &candID
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "distinct identity with target route",
			mutate: func(in *duplicates.ResolutionInput) {
				in.TargetRouteID = &candID
			},
			wantErr: duplicates.ErrInvalidInput,
		},
		{
			name: "existing route with target not in candidates",
			mutate: func(in *duplicates.ResolutionInput) {
				otherID := uuid.New()
				in.DecisionKind = duplicates.DecisionKindExistingRoute
				in.Reason = nil
				in.TargetRouteID = &otherID
			},
			wantErr: duplicates.ErrInvalidTargetRoute,
		},
		{
			name: "existing route with target equal to source",
			mutate: func(in *duplicates.ResolutionInput) {
				in.DecisionKind = duplicates.DecisionKindExistingRoute
				in.Reason = nil
				in.TargetRouteID = &srcID
			},
			wantErr: duplicates.ErrInvalidTargetRoute,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := baseInput()
			tc.mutate(&input)

			uc := duplicates.NewUseCase(&fakeFinder{}, &fakeStore{})
			_, err := uc.Resolve(context.Background(), input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestResolve_Success(t *testing.T) {
	srcID := uuid.New()
	targetID := uuid.New()
	now := time.Now()
	newRevNum := 2
	newRevID := int64(102)

	expectedResult := duplicates.ResolutionResult{
		DecisionID:           42,
		DecisionKind:         duplicates.DecisionKindExistingRoute,
		SourceRouteID:        srcID,
		SourceRevisionNumber: 1,
		NewRouteID:           &targetID,
		NewRevisionNumber:    &newRevNum,
		NewRevisionID:        &newRevID,
	}

	store := &fakeStore{result: expectedResult}
	uc := duplicates.NewUseCase(&fakeFinder{}, store)

	input := duplicates.ResolutionInput{
		SourceRouteID:        srcID,
		SourceRevisionNumber: 1,
		DecisionKind:         duplicates.DecisionKindExistingRoute,
		Actor:                "editor@example.com",
		DecidedAt:            now,
		CandidateRouteIDs:    []uuid.UUID{targetID},
		CandidateRevisionIDs: []int64{10},
		TargetRouteID:        &targetID,
	}

	res, err := uc.Resolve(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.DecisionID != 42 {
		t.Fatalf("expected decision id 42, got %d", res.DecisionID)
	}
	if *res.NewRouteID != targetID {
		t.Fatalf("expected new route id %v, got %v", targetID, *res.NewRouteID)
	}
}
