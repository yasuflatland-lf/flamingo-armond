package resolver

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/graph-gophers/dataloader/v7"
	"github.com/stretchr/testify/require"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"backend/graph/model"
	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/gqlerr"
	"backend/internal/loader"
	"backend/internal/usecase"
	"backend/internal/usecase/ucerr"
)

func TestRootFields_TranslateUsecaseErrors(t *testing.T) {
	forbidden := probeResolver(ucerr.NewForbiddenError("probe"))
	empty := probeResolver(nil)
	for _, root := range []struct {
		name           string
		failing, empty any
	}{
		{"Query", forbidden.Query(), empty.Query()},
		{"Mutation", forbidden.Mutation(), empty.Mutation()},
	} {
		fields := reflect.ValueOf(root.failing)
		for i := 0; i < fields.NumMethod(); i++ {
			field := fields.Method(i)
			sig := field.Type()
			if sig.NumIn() == 0 || sig.In(0) != reflect.TypeFor[context.Context]() {
				continue
			}
			name := fields.Type().Method(i).Name
			if name == "Health" {
				continue
			}
			t.Run(root.name+"/"+name, func(t *testing.T) {
				args := []reflect.Value{reflect.ValueOf(t.Context())}
				for j := 1; j < sig.NumIn(); j++ {
					arg := reflect.Zero(sig.In(j))
					if arg.Type() == reflect.TypeFor[model.LearnDisplayMode]() {
						// The zero value is not a valid display mode.
						arg = reflect.ValueOf(model.LearnDisplayModeFlipToReveal)
					}
					args = append(args, arg)
				}
				err := requireTranslation(t, field.Call(args), gqlerr.CodeForbidden)
				require.Equal(t, "probe", err.Message)

				result := sig.Out(0)
				if result.Kind() != reflect.Interface || !strings.HasSuffix(result.Name(), "Result") {
					return
				}
				if name == "MergeMasterCardgroupPreview" { // Zero counts are a valid preview.
					return
				}
				requireTranslation(t, reflect.ValueOf(root.empty).MethodByName(name).Call(args), gqlerr.CodeInternal)
			})
		}
	}
}

func TestValidateCardImport_TranslateValidationError(t *testing.T) {
	for _, tc := range []struct{ field, message string }{
		{"target", "target is invalid"},
		{"payload", "payload must not be empty"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			r := probeResolver(ucerr.NewValidationError(tc.field, tc.message))
			_, err := r.Query().ValidateCardImport(t.Context(), model.ValidateCardImportInput{})
			var translated *gqlerror.Error
			require.ErrorAs(t, err, &translated)
			require.Equal(t, string(gqlerr.CodeBadUserInput), translated.Extensions["code"])
			require.Equal(t, tc.field, translated.Extensions["field"])
		})
	}
}

func requireTranslation(t *testing.T, results []reflect.Value, code gqlerr.Code) *gqlerror.Error {
	t.Helper()
	err, _ := results[1].Interface().(error)
	var gqlErr *gqlerror.Error
	require.ErrorAs(t, err, &gqlErr)
	require.Equal(t, string(code), gqlErr.Extensions["code"])
	return gqlErr
}

func TestLoaderFields_TranslateLoaderErrors(t *testing.T) {
	r := &Resolver{}
	ctx := auth.ContextWithUser(t.Context(), &auth.AuthUser{Sub: "user"})
	for _, parent := range []struct {
		name        string
		fields, obj any
	}{
		{"User", r.User(), &model.User{ID: "user"}},
		{"Card", r.Card(), &model.Card{ID: "card", CardgroupID: "group"}},
	} {
		fields := reflect.ValueOf(parent.fields)
		for i := 0; i < fields.NumMethod(); i++ {
			field := fields.Method(i)
			sig := field.Type()
			if sig.NumIn() < 2 || sig.In(0) != reflect.TypeFor[context.Context]() || sig.In(1) != reflect.TypeOf(parent.obj) {
				continue
			}
			name := fields.Type().Method(i).Name
			if name == "CefrLevel" {
				continue
			}
			for _, tc := range []struct {
				name string
				err  error
				code gqlerr.Code
			}{
				{"missing", nil, gqlerr.CodeInternal},
				{"repository", errors.New("repository failed"), gqlerr.CodeInternal},
				{"cancelled", context.Canceled, gqlerr.CodeCancelled},
			} {
				t.Run(parent.name+"/"+name+"/"+tc.name, func(t *testing.T) {
					callCtx := ctx
					if tc.err != nil {
						callCtx = loader.WithContext(ctx, &loader.Loaders{
							RoleByUserID:       failingLoader[[]*domain.Role](tc.err),
							LastSignInByUserID: failingLoader[*time.Time](tc.err),
							UserPreference:     failingLoader[*domain.UserPreference](tc.err),
							Cardgroup:          failingLoader[*domain.Cardgroup](tc.err),
							UserCardFSRS:       failingLoader[*domain.UserCardFSRS](tc.err),
						})
					}
					args := []reflect.Value{reflect.ValueOf(callCtx), reflect.ValueOf(parent.obj)}
					for j := 2; j < sig.NumIn(); j++ {
						args = append(args, reflect.Zero(sig.In(j)))
					}
					requireTranslation(t, field.Call(args), tc.code)
				})
			}
		}
	}
}

func failingLoader[T any](err error) *dataloader.Loader[string, T] {
	return dataloader.NewBatchedLoader(func(_ context.Context, keys []string) []*dataloader.Result[T] {
		results := make([]*dataloader.Result[T], len(keys))
		for i := range keys {
			results[i] = &dataloader.Result[T]{Error: err}
		}
		return results
	})
}

func probeResolver(err error) *Resolver {
	return &Resolver{
		UserUC:                   probeUserUsecase{err},
		CardgroupUC:              probeCardgroupUsecase{err},
		CardUC:                   probeCardUsecase{err},
		LearnUC:                  probeLearnUsecase{err},
		SwipeUC:                  probeSwipeUsecase{err},
		CardImportUC:             probeCardImportUsecase{err},
		AdminUserUC:              probeAdminUserUsecase{err},
		AdminRoleUC:              probeAdminRoleUsecase{err},
		LastViewedCardgroupUC:    probeLastViewedCardgroupUsecase{err},
		UpdateLearnDisplayModeUC: probeUpdateLearnDisplayModeUsecase{err},
		UpdateNewCardRatioUC:     probeUpdateNewCardRatioUsecase{err},
		MasterCatalogUC:          probeMasterCatalogUsecase{err},
		MasterCatalogImportUC:    probeMasterCatalogUsecase{err},
		MasterCatalogAdminUC:     probeMasterCatalogUsecase{err},
		MasterCardUC:             probeMasterCardUsecase{err},
		StatsUC:                  probeStatsUsecase{err},
	}
}

type probeUserUsecase struct{ err error }

func (p probeUserUsecase) Me(context.Context) (*domain.User, error) {
	return nil, p.err
}

func (p probeUserUsecase) UpdateUser(context.Context, usecase.UpdateUserInput) (usecase.UpdateProfileOutcome, error) {
	return usecase.UpdateProfileOutcome{}, p.err
}

func (p probeUserUsecase) DeleteMyAccount(context.Context) error {
	return p.err
}

type probeCardgroupUsecase struct{ err error }

func (p probeCardgroupUsecase) Cardgroup(context.Context, string) (*domain.Cardgroup, error) {
	return nil, p.err
}

func (p probeCardgroupUsecase) Create(context.Context, usecase.CreateCardgroupInput) (usecase.CreateCardgroupOutcome, error) {
	return usecase.CreateCardgroupOutcome{}, p.err
}

func (p probeCardgroupUsecase) Update(context.Context, string, usecase.UpdateCardgroupInput) (usecase.UpdateCardgroupOutcome, error) {
	return usecase.UpdateCardgroupOutcome{}, p.err
}

func (p probeCardgroupUsecase) Delete(context.Context, string) error {
	return p.err
}

func (p probeCardgroupUsecase) ListCardgroupsByOwnerConnection(context.Context, usecase.CardgroupConnectionInput) (*usecase.Connection[*domain.Cardgroup], error) {
	return nil, p.err
}

type probeCardUsecase struct{ err error }

func (p probeCardUsecase) Create(context.Context, usecase.CreateCardInput) (usecase.CreateCardOutcome, error) {
	return usecase.CreateCardOutcome{}, p.err
}

func (p probeCardUsecase) Update(context.Context, string, usecase.UpdateCardInput) (usecase.UpdateCardOutcome, error) {
	return usecase.UpdateCardOutcome{}, p.err
}

func (p probeCardUsecase) Delete(context.Context, string) error {
	return p.err
}

func (p probeCardUsecase) ListCardsByCardgroupConnection(context.Context, usecase.CardConnectionInput) (*usecase.Connection[*domain.Card], error) {
	return nil, p.err
}

func (p probeCardUsecase) BulkDelete(context.Context, []string) (int64, error) {
	return 0, p.err
}

type probeLearnUsecase struct{ err error }

func (p probeLearnUsecase) NextDueCards(context.Context, string, *int) ([]domain.DueCard, error) {
	return nil, p.err
}

func (p probeLearnUsecase) PracticeTodaysCards(context.Context, string, *int) ([]domain.DueCard, error) {
	return nil, p.err
}

type probeSwipeUsecase struct{ err error }

func (p probeSwipeUsecase) HandleSwipe(context.Context, usecase.HandleSwipeInput) (usecase.HandleSwipeOutcome, error) {
	return usecase.HandleSwipeOutcome{}, p.err
}

type probeCardImportUsecase struct{ err error }

func (p probeCardImportUsecase) Import(context.Context, usecase.ImportCardsInput) (usecase.ImportCardsOutput, error) {
	return usecase.ImportCardsOutput{}, p.err
}

func (p probeCardImportUsecase) Validate(context.Context, usecase.ValidateCardImportInput) (usecase.ValidateCardImportOutcome, error) {
	return usecase.ValidateCardImportOutcome{}, p.err
}

type probeAdminUserUsecase struct{ err error }

func (p probeAdminUserUsecase) List(context.Context, *int, *usecase.PageCursor, *string) (*usecase.Connection[*domain.User], error) {
	return nil, p.err
}

func (p probeAdminUserUsecase) Get(context.Context, string) (*domain.User, error) {
	return nil, p.err
}

func (p probeAdminUserUsecase) EditUser(context.Context, string, usecase.AdminEditUserInput) (usecase.AdminEditUserOutcome, error) {
	return usecase.AdminEditUserOutcome{}, p.err
}

func (p probeAdminUserUsecase) DeleteUser(context.Context, string) error {
	return p.err
}

type probeAdminRoleUsecase struct{ err error }

func (p probeAdminRoleUsecase) List(context.Context) ([]*domain.Role, error) {
	return nil, p.err
}

func (p probeAdminRoleUsecase) Get(context.Context, string) (*domain.Role, error) {
	return nil, p.err
}

func (p probeAdminRoleUsecase) Create(context.Context, string) (usecase.CreateRoleOutcome, error) {
	return usecase.CreateRoleOutcome{}, p.err
}

func (p probeAdminRoleUsecase) Update(context.Context, string, string) (usecase.UpdateRoleOutcome, error) {
	return usecase.UpdateRoleOutcome{}, p.err
}

func (p probeAdminRoleUsecase) Delete(context.Context, string) error {
	return p.err
}

type probeLastViewedCardgroupUsecase struct{ err error }

func (p probeLastViewedCardgroupUsecase) Set(context.Context, string) (usecase.SetLastViewedCardgroupOutcome, error) {
	return usecase.SetLastViewedCardgroupOutcome{}, p.err
}

type probeUpdateLearnDisplayModeUsecase struct{ err error }

func (p probeUpdateLearnDisplayModeUsecase) Set(context.Context, domain.LearnDisplayMode) (*domain.User, error) {
	return nil, p.err
}

type probeUpdateNewCardRatioUsecase struct{ err error }

func (p probeUpdateNewCardRatioUsecase) Set(context.Context, int, int) (*domain.User, error) {
	return nil, p.err
}

type probeMasterCatalogUsecase struct{ err error }

func (p probeMasterCatalogUsecase) ListPublishedConnection(context.Context, usecase.MasterCatalogConnectionInput) (*usecase.Connection[*usecase.MasterCatalogItem], error) {
	return nil, p.err
}

func (p probeMasterCatalogUsecase) FindPublishedMaster(context.Context, string) (*usecase.MasterWithCount, error) {
	return nil, p.err
}

func (p probeMasterCatalogUsecase) ImportMaster(context.Context, string) (usecase.ImportMasterOutcome, error) {
	return usecase.ImportMasterOutcome{}, p.err
}

func (p probeMasterCatalogUsecase) MergeMaster(context.Context, string, domain.CardgroupID) (usecase.MergeMasterOutcome, error) {
	return usecase.MergeMasterOutcome{}, p.err
}

func (p probeMasterCatalogUsecase) PreviewMergeMaster(context.Context, string, domain.CardgroupID) (usecase.PreviewMergeOutcome, error) {
	return usecase.PreviewMergeOutcome{}, p.err
}

func (p probeMasterCatalogUsecase) SeedDefaultStarters(context.Context) ([]*domain.Cardgroup, error) {
	return nil, p.err
}

func (p probeMasterCatalogUsecase) AdminMaster(context.Context, string) (*usecase.MasterWithCount, error) {
	return nil, p.err
}

func (p probeMasterCatalogUsecase) ListAdminConnection(context.Context, usecase.MasterCatalogConnectionInput) (*usecase.Connection[*usecase.MasterCatalogItem], error) {
	return nil, p.err
}

func (p probeMasterCatalogUsecase) CreateMaster(context.Context, usecase.CreateMasterInput) (usecase.CreateMasterOutcome, error) {
	return usecase.CreateMasterOutcome{}, p.err
}

func (p probeMasterCatalogUsecase) UpdateMaster(context.Context, string, usecase.UpdateMasterInput) (usecase.UpdateMasterOutcome, error) {
	return usecase.UpdateMasterOutcome{}, p.err
}

func (p probeMasterCatalogUsecase) PublishMaster(context.Context, string) (usecase.PublishMasterOutcome, error) {
	return usecase.PublishMasterOutcome{}, p.err
}

func (p probeMasterCatalogUsecase) UnpublishMaster(context.Context, string) (*usecase.MasterWithCount, error) {
	return nil, p.err
}

func (p probeMasterCatalogUsecase) DeleteMaster(context.Context, string) error {
	return p.err
}

type probeMasterCardUsecase struct{ err error }

func (p probeMasterCardUsecase) ListMasterCards(context.Context, usecase.MasterCardConnectionInput) (*usecase.Connection[*domain.MasterCard], error) {
	return nil, p.err
}

func (p probeMasterCardUsecase) ListPublicMasterCards(context.Context, usecase.MasterCardConnectionInput) (*usecase.Connection[*domain.MasterCard], error) {
	return nil, p.err
}

func (p probeMasterCardUsecase) CreateMasterCard(context.Context, usecase.CreateMasterCardInput) (usecase.CreateMasterCardOutcome, error) {
	return usecase.CreateMasterCardOutcome{}, p.err
}

func (p probeMasterCardUsecase) UpdateMasterCard(context.Context, string, usecase.UpdateMasterCardInput) (usecase.UpdateMasterCardOutcome, error) {
	return usecase.UpdateMasterCardOutcome{}, p.err
}

func (p probeMasterCardUsecase) DeleteMasterCard(context.Context, string) error {
	return p.err
}

func (p probeMasterCardUsecase) DeleteMasterCards(context.Context, []string) (int64, error) {
	return 0, p.err
}

func (p probeMasterCardUsecase) ImportMasterCards(context.Context, usecase.ImportMasterCardsInput) (usecase.ImportMasterCardsOutput, error) {
	return usecase.ImportMasterCardsOutput{}, p.err
}

type probeStatsUsecase struct{ err error }

func (p probeStatsUsecase) MyLearningStats(context.Context) (*usecase.LearningStatsResult, error) {
	return nil, p.err
}
