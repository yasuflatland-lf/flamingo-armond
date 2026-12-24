package usecase

import (
	"context"
	"strconv"

	"backend/internal/auth"
	"backend/internal/domain"
	"backend/internal/repository"
)

type MasterCatalogReadRepository interface {
	FindPublishedPage(
		ctx context.Context,
		after *repository.MasterCatalogCursor,
		first int,
		search *string,
	) ([]*repository.MasterCatalogItem, error)
	CountPublished(ctx context.Context, search *string) (int64, error)
	FindPublishedByID(ctx context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)
	CountCards(ctx context.Context, masterCardgroupID domain.MasterCardgroupID) (int64, error)
}

var masterCatalogOrdering = cursorOrderingOf(repository.MasterCatalogPageOrder)

type MasterCatalogConnectionInput struct {
	First  *int
	After  *PageCursor
	Search *string
}

type MasterCatalogItem struct {
	Cardgroup *domain.MasterCardgroup
	CardCount int64
}

type MasterCatalogUsecase interface {
	ListPublishedConnection(ctx context.Context, in MasterCatalogConnectionInput) (*Connection[*MasterCatalogItem], error)
	FindPublishedMaster(ctx context.Context, id string) (*MasterWithCount, error)
}

type masterCatalogUsecase struct {
	gate publishedMasterGate
	repo MasterCatalogReadRepository
}

func NewMasterCatalogUsecase(repo MasterCatalogReadRepository) MasterCatalogUsecase {
	if repo == nil {
		panic("usecase: master catalog: repo is required")
	}
	return &masterCatalogUsecase{gate: newPublishedMasterGate(repo), repo: repo}
}

type masterCatalogFindByID func(ctx context.Context, id domain.MasterCardgroupID) (*domain.MasterCardgroup, error)

type masterCatalogPageFetch func(
	ctx context.Context,
	after *repository.MasterCatalogCursor,
	first int,
	search *string,
) ([]*repository.MasterCatalogItem, error)

func (u *masterCatalogUsecase) ListPublishedConnection(
	ctx context.Context, in MasterCatalogConnectionInput,
) (*Connection[*MasterCatalogItem], error) {
	return listMasterCatalogConnection(ctx, in, "usecase: master catalog: find published page",
		func(ctx context.Context) error {
			return requireCallerSub(auth.UserFrom(ctx))
		},
		u.repo.FindPublishedByID, u.repo.FindPublishedPage, u.repo.CountPublished,
	)
}

func listMasterCatalogConnection(
	ctx context.Context,
	in MasterCatalogConnectionInput,
	opPrefix string,
	gate func(context.Context) error,
	find masterCatalogFindByID,
	fetch masterCatalogPageFetch,
	count func(context.Context, *string) (int64, error),
) (*Connection[*MasterCatalogItem], error) {
	if err := gate(ctx); err != nil {
		return nil, err
	}

	first, err := resolveRelayPage(in.First, in.After, resolveStandardPageSize)
	if err != nil {
		return nil, err
	}

	after, err := resolveMasterCatalogCursor(ctx, in.After, "after", find)
	if err != nil {
		return nil, err
	}

	search := normalizeSearch(in.Search)

	return buildConnection(first, after != nil, connectionSpec[*MasterCatalogItem]{
		ordering: masterCatalogOrdering,
		id:       func(it *MasterCatalogItem) string { return string(it.Cardgroup.ID) },
		orderKey: func(item *MasterCatalogItem) (id, key string, ok bool) {
			if item == nil || item.Cardgroup == nil {
				return "", "", false
			}
			return string(item.Cardgroup.ID), masterCatalogOrderKey(item.Cardgroup), true
		},
	}, func(want int) ([]*MasterCatalogItem, error) {
		rows, e := fetch(ctx, after, want, search)
		if e != nil {
			return nil, wrapInfraErr(e, opPrefix)
		}
		out := make([]*MasterCatalogItem, len(rows))
		for i, r := range rows {
			out[i] = &MasterCatalogItem{Cardgroup: r.Cardgroup, CardCount: r.CardCount}
		}
		return out, nil
	}, func(ctx context.Context) (int64, error) {
		total, err := count(ctx, search)
		if err != nil {
			return 0, wrapInfraErr(err, opPrefix+": count")
		}
		return total, nil
	})
}

func masterCatalogOrderKey(mcg *domain.MasterCardgroup) string {
	return strconv.Itoa(mcg.SortOrder)
}

func applyMasterCatalogOrderKey(c *repository.MasterCatalogCursor, key string) error {
	n, err := decodeIntOrderKey(key)
	if err != nil {
		return err
	}
	c.SortOrder = &n
	return nil
}

// Admin edits between requests must not move the v2 cursor bookmark.
// Even a self-contained cursor must pass the visibility check to avoid exposing hidden decks.
func resolveMasterCatalogCursor(
	ctx context.Context,
	after *PageCursor,
	field string,
	find masterCatalogFindByID,
) (*repository.MasterCatalogCursor, error) {
	return resolveHydratedCursor(ctx, after, field, cursorHydration[*domain.MasterCardgroup, repository.MasterCatalogCursor]{
		ordering: masterCatalogOrdering,
		find: func(ctx context.Context, id string) (*domain.MasterCardgroup, error) {
			return find(ctx, domain.MasterCardgroupID(id))
		},
		newCursor: func(id string) *repository.MasterCatalogCursor {
			return &repository.MasterCatalogCursor{ID: id}
		},
		applyKey: applyMasterCatalogOrderKey,
		fromRow: func(c *repository.MasterCatalogCursor, mcg *domain.MasterCardgroup) {
			value := mcg.SortOrder
			c.SortOrder = &value
		},
		infraWrap: "usecase: master catalog: hydrate cursor",
	})
}

func (u *masterCatalogUsecase) FindPublishedMaster(ctx context.Context, id string) (*MasterWithCount, error) {
	if err := requireCallerSub(auth.UserFrom(ctx)); err != nil {
		return nil, err
	}
	deck, notFound, err := u.gate.verify(ctx, id, "usecase: master catalog: find published master")
	if err != nil {
		return nil, err
	}
	if notFound {
		return nil, nil // Do not reveal whether a hidden deck exists.
	}
	count, err := u.repo.CountCards(ctx, domain.MasterCardgroupID(id))
	if err != nil {
		return nil, wrapInfraErr(err, "usecase: master catalog: find published master: count cards")
	}
	return &MasterWithCount{Master: deck, CardCount: count}, nil
}
