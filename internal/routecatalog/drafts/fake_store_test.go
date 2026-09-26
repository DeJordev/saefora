package drafts_test

import (
	"context"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

type fakeStore struct {
	createdParams drafts.CreateParams
	createResult drafts.ImportResult
	createErr    error

	getDraft    drafts.Draft
	getErr      error
	getCalls    int
	lastRouteID uuid.UUID
	lastRevNum  int
}

func (f *fakeStore) CreateDraft(ctx context.Context, params drafts.CreateParams) (drafts.ImportResult, error) {
	if err := ctx.Err(); err != nil {
		return drafts.ImportResult{}, err
	}
	f.createdParams = params
	if f.createErr != nil {
		return drafts.ImportResult{}, f.createErr
	}
	return f.createResult, nil
}

func (f *fakeStore) GetDraft(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.Draft, error) {
	f.getCalls++
	f.lastRouteID = routeID
	f.lastRevNum = revisionNumber
	if err := ctx.Err(); err != nil {
		return drafts.Draft{}, err
	}
	if f.getErr != nil {
		return drafts.Draft{}, f.getErr
	}
	return f.getDraft, nil
}
