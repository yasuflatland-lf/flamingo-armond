package resolver

import (
	"context"
	"log/slog"

	"github.com/rotisserie/eris"

	"backend/graph/model"
	"backend/internal/domain"
	"backend/internal/domain/service"
	"backend/internal/usecase"
)

func toInputValidationError(v *usecase.InputValidationInfo) model.InputValidationError {
	return model.InputValidationError{Field: v.Field, Message: v.Message}
}

func toUserModel(user *domain.User) *model.User {
	if user == nil {
		return nil
	}
	return &model.User{
		ID:          string(user.ID),
		DisplayName: (*string)(user.DisplayName),
		Bio:         user.Bio.Ptr(),
		AvatarURL:   user.AvatarURL,
		Version:     int(user.Version),
	}
}

func toCardgroupModel(cg *domain.Cardgroup) *model.Cardgroup {
	if cg == nil {
		return nil
	}
	return &model.Cardgroup{
		ID:        string(cg.ID),
		Name:      cg.Name.String(),
		UpdatedAt: cg.UpdatedAt,
	}
}

// The status field must still serialize for unrecognized values.
func toMasterCardgroupModel(item *usecase.MasterCatalogItem) *model.MasterCardgroup {
	if item == nil || item.Cardgroup == nil {
		return nil
	}
	return toMasterCardgroupModelFromParts(item.Cardgroup, int(item.CardCount))
}

func toMasterCardgroupModelFromParts(m *domain.MasterCardgroup, cardCount int) *model.MasterCardgroup {
	if m == nil {
		return nil
	}
	return &model.MasterCardgroup{
		ID:               string(m.ID),
		Name:             m.Name.String(),
		Description:      m.Description.Ptr(),
		Version:          m.Version,
		Status:           toMasterCardgroupStatusModel(m.Status),
		IsDefaultStarter: m.IsDefaultStarter,
		SortOrder:        m.SortOrder,
		CardCount:        cardCount,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
	}
}

func toMasterCardgroupStatusModel(s domain.MasterCardgroupStatus) model.MasterCardgroupStatus {
	switch s {
	case domain.MasterStatusPublished:
		return model.MasterCardgroupStatusPublished
	case domain.MasterStatusDraft:
		return model.MasterCardgroupStatusDraft
	default:
		return ""
	}
}

func toCardModel(card *domain.Card) *model.Card {
	if card == nil {
		return nil
	}
	return &model.Card{
		ID:          string(card.ID),
		Front:       string(card.Front),
		Back:        string(card.Back),
		CardgroupID: string(card.CardgroupID),
		CreatedAt:   card.CreatedAt,
	}
}

func toMasterCardModel(card *domain.MasterCard) *model.MasterCard {
	if card == nil {
		return nil
	}
	return &model.MasterCard{
		ID:                string(card.ID),
		MasterCardgroupID: string(card.MasterCardgroupID),
		Front:             string(card.Front),
		Back:              string(card.Back),
		Position:          card.Position,
		CreatedAt:         card.CreatedAt,
		UpdatedAt:         card.UpdatedAt,
	}
}

func toUserCardStateModel(ucs *domain.UserCardFSRS) *model.UserCardState {
	if ucs == nil {
		return nil
	}
	return &model.UserCardState{
		Due:   ucs.State.Due,
		State: int(ucs.State.Phase),
	}
}

func toCEFRLevelModel(level domain.CEFRLevel) (model.CEFRLevel, bool) {
	switch level {
	case domain.CEFRA1:
		return model.CEFRLevelA1, true
	case domain.CEFRA2:
		return model.CEFRLevelA2, true
	case domain.CEFRB1:
		return model.CEFRLevelB1, true
	case domain.CEFRB2:
		return model.CEFRLevelB2, true
	case domain.CEFRC1:
		return model.CEFRLevelC1, true
	case domain.CEFRC2:
		return model.CEFRLevelC2, true
	default:
		return "", false
	}
}

func toLearnDisplayModeModel(m domain.LearnDisplayMode) model.LearnDisplayMode {
	switch m {
	case domain.LearnDisplayAlwaysVisible:
		return model.LearnDisplayModeAlwaysVisible
	case domain.LearnDisplayFlipToReveal:
		return model.LearnDisplayModeFlipToReveal
	default:
		// Keep reads working during rolling deployments or schema extensions.
		return model.LearnDisplayModeFlipToReveal
	}
}

func toNewCardRatioModel(r domain.NewCardRatio) *model.NewCardRatio {
	return &model.NewCardRatio{Numerator: r.Numerator(), Denominator: r.Denominator()}
}

func fromLearnDisplayModeModel(m model.LearnDisplayMode) (domain.LearnDisplayMode, error) {
	switch m {
	case model.LearnDisplayModeFlipToReveal:
		return domain.LearnDisplayFlipToReveal, nil
	case model.LearnDisplayModeAlwaysVisible:
		return domain.LearnDisplayAlwaysVisible, nil
	default:
		return "", eris.Errorf("resolver: unknown learn display mode %q", m)
	}
}

func toRoleModel(r *domain.Role) *model.Role {
	if r == nil {
		return nil
	}
	return &model.Role{ID: string(r.ID), Name: string(r.Name)}
}

func toRoleModels(ctx context.Context, roles []*domain.Role) []*model.Role {
	out := make([]*model.Role, 0, len(roles))
	for _, r := range roles {
		rm := toRoleModel(r)
		if rm == nil {
			slog.WarnContext(ctx, "toRoleModels: skipping nil entry")
			continue
		}
		out = append(out, rm)
	}
	return out
}

func toPerformanceMetricsModel(m service.PerformanceMetrics) *model.PerformanceMetrics {
	return &model.PerformanceMetrics{
		SuccessRate:      m.SuccessRate,
		AvgDifficulty:    m.AvgDifficulty,
		RetentionRate:    m.RetentionRate,
		ReviewCount:      m.ReviewCount,
		KnownReviewCount: m.KnownReviewCount,
	}
}
