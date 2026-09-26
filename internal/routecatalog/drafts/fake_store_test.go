package drafts_test

import (
	"context"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

type fakeStore struct {
	createdParams drafts.CreateParams
	createResult  drafts.ImportResult
	createErr     error

	getDraft drafts.Draft
	getErr   error
	getCalls int

	storedRevision drafts.StoredRevisionForUpdate
	getUpdateErr   error

	updateParams drafts.UpdateEditorialParams
	updateErr    error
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

func (f *fakeStore) GetDraft(ctx context.Context, _ uuid.UUID, _ int) (drafts.Draft, error) {
	f.getCalls++
	if err := ctx.Err(); err != nil {
		return drafts.Draft{}, err
	}
	if f.getErr != nil {
		return drafts.Draft{}, f.getErr
	}
	return f.getDraft, nil
}

func (f *fakeStore) GetDraftForUpdate(ctx context.Context, _ uuid.UUID, _ int) (drafts.StoredRevisionForUpdate, error) {
	if err := ctx.Err(); err != nil {
		return drafts.StoredRevisionForUpdate{}, err
	}
	if f.getUpdateErr != nil {
		return drafts.StoredRevisionForUpdate{}, f.getUpdateErr
	}
	return f.storedRevision, nil
}

func (f *fakeStore) UpdateEditorial(ctx context.Context, params drafts.UpdateEditorialParams) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.updateParams = params
	return f.updateErr
}

