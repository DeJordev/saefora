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

	getDraft  drafts.Draft
	getErr    error
	getCalls  int
	getNumber int

	storedRevision    drafts.StoredRevisionForUpdate
	getUpdateErr      error
	afterGetForUpdate func()

	updateParams  drafts.UpdateEditorialParams
	updateErr     error
	derivedNumber int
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

func (f *fakeStore) GetDraft(ctx context.Context, _ uuid.UUID, revisionNumber int) (drafts.Draft, error) {
	f.getCalls++
	f.getNumber = revisionNumber
	if err := ctx.Err(); err != nil {
		return drafts.Draft{}, err
	}
	if f.getErr != nil {
		return drafts.Draft{}, f.getErr
	}
	return f.getDraft, nil
}

func (f *fakeStore) EditDraft(ctx context.Context, _ uuid.UUID, _ int, resolve func(drafts.StoredRevisionForUpdate) (drafts.UpdateEditorialParams, error)) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if f.getUpdateErr != nil {
		return 0, f.getUpdateErr
	}
	if f.afterGetForUpdate != nil {
		f.afterGetForUpdate()
	}
	params, err := resolve(f.storedRevision)
	if err != nil {
		return 0, err
	}
	f.updateParams = params
	if params.DeriveRevision {
		return f.derivedNumber, f.updateErr
	}
	return f.storedRevision.RevisionNumber, f.updateErr
}
