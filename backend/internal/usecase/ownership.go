package usecase

import (
	"context"
	"errors"

	"backend/internal/domain"
	"backend/internal/repository"
	"backend/internal/usecase/ucerr"
)

type CardgroupOwnershipFinder interface {
	FindByID(ctx context.Context, id domain.CardgroupID) (*domain.Cardgroup, error)
}

// The same error for a missing and a foreign cardgroup keeps existence private.
func findOwnedCardgroup(
	ctx context.Context,
	repo CardgroupOwnershipFinder,
	id domain.CardgroupID,
	userID domain.UserID,
	notFound error,
) (*domain.Cardgroup, error) {
	cg, err := repo.FindByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, notFound
		}
		return nil, wrapInfraErr(err, "usecase: authorize cardgroup: find by id")
	}
	if !cg.IsOwnedBy(userID) {
		return nil, notFound
	}
	return cg, nil
}

func authorizeOwnedCardgroup(
	ctx context.Context,
	repo CardgroupOwnershipFinder,
	id domain.CardgroupID,
	userID domain.UserID,
	notFound error,
) error {
	_, err := findOwnedCardgroup(ctx, repo, id, userID, notFound)
	return err
}

func authorizeCardgroupInput(ctx context.Context, repo CardgroupOwnershipFinder, rawID string, userID domain.UserID) (domain.CardgroupID, error) {
	id, ok := domain.ParseID[domain.CardgroupID](rawID)
	if !ok {
		return "", cardgroupNotFoundInput()
	}
	if err := authorizeOwnedCardgroup(ctx, repo, id, userID, cardgroupNotFoundInput()); err != nil {
		return "", err
	}
	return id, nil
}

func cardgroupNotFoundInput() error {
	return cardgroupNotFound("cardgroupId")
}

func cardgroupNotFound(field string) error {
	return ucerr.NewValidationError(field, "cardgroup not found")
}

func cardNotFound(field string) error {
	return ucerr.NewValidationError(field, "card not found")
}
