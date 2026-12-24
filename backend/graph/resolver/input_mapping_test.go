package resolver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"backend/graph/model"
	"backend/internal/cursor"
	"backend/internal/domain"
	"backend/internal/usecase"
	"backend/internal/usecase/ucerr"
)

type recordingAdminUserUC struct {
	probeAdminUserUsecase
	editID    string
	editInput usecase.AdminEditUserInput
	first     *int
	after     *usecase.PageCursor
	search    *string
}

func (uc *recordingAdminUserUC) EditUser(_ context.Context, id string, input usecase.AdminEditUserInput) (usecase.AdminEditUserOutcome, error) {
	uc.editID = id
	uc.editInput = input
	return usecase.AdminEditUserOutcome{}, ucerr.ErrUnauthenticated
}

func (uc *recordingAdminUserUC) List(_ context.Context, first *int, after *usecase.PageCursor, search *string) (*usecase.Connection[*domain.User], error) {
	uc.first = first
	uc.after = after
	uc.search = search
	return nil, ucerr.ErrUnauthenticated
}

type recordingCardUC struct {
	probeCardUsecase
	updateID    string
	updateInput usecase.UpdateCardInput
}

func (uc *recordingCardUC) Update(_ context.Context, id string, input usecase.UpdateCardInput) (usecase.UpdateCardOutcome, error) {
	uc.updateID = id
	uc.updateInput = input
	return usecase.UpdateCardOutcome{}, ucerr.ErrUnauthenticated
}

type recordingLearnUC struct {
	probeLearnUsecase
	cardgroupID string
	limit       *int
}

func (uc *recordingLearnUC) PracticeTodaysCards(_ context.Context, cardgroupID string, limit *int) ([]domain.DueCard, error) {
	uc.cardgroupID = cardgroupID
	uc.limit = limit
	return nil, ucerr.ErrUnauthenticated
}

type recordingCardgroupUC struct {
	probeCardgroupUsecase
	input usecase.CardgroupConnectionInput
}

func (uc *recordingCardgroupUC) ListCardgroupsByOwnerConnection(_ context.Context, input usecase.CardgroupConnectionInput) (*usecase.Connection[*domain.Cardgroup], error) {
	uc.input = input
	return nil, ucerr.ErrUnauthenticated
}

type recordingMasterCardUC struct {
	probeMasterCardUsecase
	input usecase.MasterCardConnectionInput
}

func (uc *recordingMasterCardUC) ListPublicMasterCards(_ context.Context, input usecase.MasterCardConnectionInput) (*usecase.Connection[*domain.MasterCard], error) {
	uc.input = input
	return nil, ucerr.ErrUnauthenticated
}

type recordingMasterCatalogUC struct {
	probeMasterCatalogUsecase
	createInput usecase.CreateMasterInput
	updateID    string
	updateInput usecase.UpdateMasterInput
}

func (uc *recordingMasterCatalogUC) CreateMaster(_ context.Context, input usecase.CreateMasterInput) (usecase.CreateMasterOutcome, error) {
	uc.createInput = input
	return usecase.CreateMasterOutcome{}, ucerr.ErrUnauthenticated
}

func (uc *recordingMasterCatalogUC) UpdateMaster(_ context.Context, id string, input usecase.UpdateMasterInput) (usecase.UpdateMasterOutcome, error) {
	uc.updateID = id
	uc.updateInput = input
	return usecase.UpdateMasterOutcome{}, ucerr.ErrUnauthenticated
}

func TestAdminEditUser_PassesInputToUsecase(t *testing.T) {
	t.Parallel()

	uc := &recordingAdminUserUC{}
	r := &mutationResolver{&Resolver{AdminUserUC: uc}}
	_, _ = r.AdminEditUser(context.Background(), "u-1", model.AdminEditUserInput{
		DisplayName:     new("Ada"),
		Bio:             new("Math tutor"),
		RoleIds:         []string{"r-2", "r-3"},
		ExpectedVersion: 5,
	})

	assert.Equal(t, "u-1", uc.editID)
	assert.Equal(t, usecase.AdminEditUserInput{
		DisplayName:     new("Ada"),
		Bio:             new("Math tutor"),
		RoleIDs:         []string{"r-2", "r-3"},
		ExpectedVersion: 5,
	}, uc.editInput)
}

func TestUsers_PassesPagingArgsToUsecase(t *testing.T) {
	t.Parallel()

	uc := &recordingAdminUserUC{}
	r := &queryResolver{&Resolver{AdminUserUC: uc}}
	first, after, search := 11, cursor.Encode("u-7"), "Grace"
	_, _ = r.Users(context.Background(), &first, &after, &search)

	assert.Equal(t, new(11), uc.first)
	assert.Equal(t, &usecase.PageCursor{ID: "u-7"}, uc.after)
	assert.Equal(t, new("Grace"), uc.search)
}

func TestUpdateCard_PassesInputToUsecase(t *testing.T) {
	t.Parallel()

	uc := &recordingCardUC{}
	r := &mutationResolver{&Resolver{CardUC: uc}}
	_, _ = r.UpdateCard(context.Background(), "c-1", model.UpdateCardInput{
		Front: new("Capital of Peru"),
		Back:  new("Lima"),
	})

	assert.Equal(t, "c-1", uc.updateID)
	assert.Equal(t, usecase.UpdateCardInput{
		Front: new("Capital of Peru"),
		Back:  new("Lima"),
	}, uc.updateInput)
}

func TestPracticeTodaysCards_PassesCardgroupAndLimitToUsecase(t *testing.T) {
	t.Parallel()

	uc := &recordingLearnUC{}
	r := &queryResolver{&Resolver{LearnUC: uc}}
	limit := 13
	_, _ = r.PracticeTodaysCards(context.Background(), "cg-1", &limit)

	assert.Equal(t, "cg-1", uc.cardgroupID)
	assert.Equal(t, new(13), uc.limit)
}

func TestMyCardgroupsConnection_PassesPagingArgsToUsecase(t *testing.T) {
	t.Parallel()

	uc := &recordingCardgroupUC{}
	r := &queryResolver{&Resolver{CardgroupUC: uc}}
	first, search := 17, "Geography"
	after := cursor.EncodeV2(cursor.Payload{
		ID: "cg-4", OrderBy: "updated_at", Direction: "DESC", OrderKey: "2026-06-13T01:02:03Z",
	})
	_, _ = r.MyCardgroupsConnection(context.Background(), &first, &after, &search)

	assert.Equal(t, usecase.CardgroupConnectionInput{
		First: new(17),
		After: &usecase.PageCursor{
			ID:          "cg-4",
			HasOrdering: true,
			Ordering:    usecase.PageOrdering{OrderBy: "updated_at", Direction: "DESC"},
			OrderKey:    "2026-06-13T01:02:03Z",
		},
		Search: new("Geography"),
	}, uc.input)
}

func TestMasterCardsConnection_PassesPagingArgsToUsecase(t *testing.T) {
	t.Parallel()

	uc := &recordingMasterCardUC{}
	r := &queryResolver{&Resolver{MasterCardUC: uc}}
	first, search := 19, "Rivers"
	after := cursor.EncodeV2(cursor.Payload{
		ID: "mc-8", OrderBy: "position", Direction: "ASC", OrderKey: "6",
	})
	_, _ = r.MasterCardsConnection(context.Background(), "m-1", &first, &after, &search)

	assert.Equal(t, usecase.MasterCardConnectionInput{
		MasterCardgroupID: "m-1",
		First:             new(19),
		After: &usecase.PageCursor{
			ID:          "mc-8",
			HasOrdering: true,
			Ordering:    usecase.PageOrdering{OrderBy: "position", Direction: "ASC"},
			OrderKey:    "6",
		},
		Search: new("Rivers"),
	}, uc.input)
}

func TestAdminCreateMasterCardgroup_PassesInputToUsecase(t *testing.T) {
	t.Parallel()

	uc := &recordingMasterCatalogUC{}
	r := &mutationResolver{&Resolver{MasterCatalogAdminUC: uc}}
	_, _ = r.AdminCreateMasterCardgroup(context.Background(), model.CreateMasterCardgroupInput{
		Name:             "Solar System",
		Description:      new("Planets and moons"),
		IsDefaultStarter: new(true),
		SortOrder:        new(23),
	})

	assert.Equal(t, usecase.CreateMasterInput{
		Name:             "Solar System",
		Description:      new("Planets and moons"),
		IsDefaultStarter: new(true),
		SortOrder:        new(23),
	}, uc.createInput)
}

func TestAdminUpdateMasterCardgroup_PassesInputToUsecase(t *testing.T) {
	t.Parallel()

	uc := &recordingMasterCatalogUC{}
	r := &mutationResolver{&Resolver{MasterCatalogAdminUC: uc}}
	_, _ = r.AdminUpdateMasterCardgroup(context.Background(), "m-1", model.UpdateMasterCardgroupInput{
		Name:             new("Ocean Life"),
		Description:      new("Fish and mammals"),
		IsDefaultStarter: new(true),
		SortOrder:        new(29),
	})

	assert.Equal(t, "m-1", uc.updateID)
	assert.Equal(t, usecase.UpdateMasterInput{
		Name:             new("Ocean Life"),
		Description:      new("Fish and mammals"),
		IsDefaultStarter: new(true),
		SortOrder:        new(29),
	}, uc.updateInput)
}
