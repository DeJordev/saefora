package adminapp

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

func TestLiftSyncBlock_ReportsRecordedLift(t *testing.T) {
	at := time.Date(2026, 11, 24, 13, 0, 0, 500_000_000, time.FixedZone("CET", 3600))
	svc := &fakePublisher{liftResult: publication.LiftSyncBlockResult{
		RouteID: reviewRouteID, RevisionNumber: 3, Actor: "original editor", LiftedAt: at, ThroughRevision: 5,
	}}
	args := decisionArgs("lift-sync-block", "--reason", "private rationale")
	var out, errOut bytes.Buffer
	status := run(context.Background(), args, &out, &errOut, connectWith(services{publication: svc}))
	want := "route_id: " + reviewRouteID.String() + "\nrevision_number: 3\nsync_block: lifted\nlifted_at: 2026-11-24T12:00:00.5Z\nlifted_through_revision: 5\n"
	if status != 0 || out.String() != want || errOut.Len() != 0 {
		t.Fatalf("status %d, stdout %q, stderr %q", status, &out, &errOut)
	}
	if want := (publication.LiftSyncBlockInput{RouteID: reviewRouteID, RevisionNumber: 3, Actor: "editora", Reason: "private rationale"}); svc.liftInput != want {
		t.Fatalf("input = %+v, want %+v", svc.liftInput, want)
	}
}

func TestLiftSyncBlock_SafeFailures(t *testing.T) {
	for _, tc := range []struct {
		category error
		status   int
		message  string
	}{
		{publication.ErrNoSyncBlock, 2, "route revision has no manual republication block"},
		{publication.ErrNotFound, 2, "route revision not found"},
		{publication.ErrInvalidInput, 2, "invalid republication block lift input"},
		{publication.ErrCorruptData, 1, "stored route publication data is corrupt"},
		{errors.New("unexpected"), 1, "could not lift republication block; repeat the command to confirm or retry"},
	} {
		t.Run(tc.message, func(t *testing.T) {
			failure := publication.Failure(tc.category, errors.New("private database detail"))
			var out, errOut bytes.Buffer
			svc := &fakePublisher{liftErr: failure}
			status := run(context.Background(), decisionArgs("lift-sync-block", "--reason", "private reason"), &out, &errOut, connectWith(services{publication: svc}))
			if status != tc.status || out.Len() != 0 || errOut.String() != "error: "+tc.message+"\n" {
				t.Fatalf("status %d, stdout %q, stderr %q", status, &out, &errOut)
			}
		})
	}
}

func TestLiftSyncBlock_ValidatesArgumentsAndShowsHelpOffline(t *testing.T) {
	route := reviewRouteID.String()
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"route help", []string{"--help"}, 0, "lift-sync-block"},
		{"command help", []string{"lift-sync-block", "--help"}, 0, "Usage: admin route lift-sync-block"},
		{"missing reason", decisionArgs("lift-sync-block"), 2, "--reason is required"},
		{"blank reason", decisionArgs("lift-sync-block", "--reason", "  "), 2, "--reason must not be blank"},
		{"missing actor", []string{"lift-sync-block", "--route-id", route, "--revision", "3", "--reason", "x"}, 2, "--actor is required"},
		{"invalid revision", []string{"lift-sync-block", "--route-id", route, "--revision", "0", "--actor", "editora", "--reason", "x"}, 2, "revision"},
		{"invalid route", []string{"lift-sync-block", "--route-id", "invalid", "--revision", "3", "--actor", "editora", "--reason", "x"}, 2, "UUID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			connect := func(context.Context) (services, func(), error) {
				t.Fatal("unexpected database connection")
				return services{}, nil, nil
			}
			status := run(context.Background(), tc.args, &out, &errOut, connect)
			if status != tc.code || !strings.Contains(out.String()+errOut.String(), tc.want) ||
				(tc.code == 0 && errOut.Len() != 0) || (tc.code != 0 && out.Len() != 0) {
				t.Fatalf("status %d, stdout %q, stderr %q", status, &out, &errOut)
			}
		})
	}
}
