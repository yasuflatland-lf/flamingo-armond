package domain

// UserPreference holds a user's UI and learn settings. A nil preference means
// there is no stored row. A zero NewCardRatio or LearnDisplayMode is unset.
type UserPreference struct {
	UserID                UserID
	LastViewedCardgroupID *string
	LearnDisplayMode      LearnDisplayMode
	NewCardRatio          NewCardRatio
}

// EffectiveNewCardRatio returns the ratio to apply. A nil preference (no
// row) and an unset ratio both resolve to DefaultNewCardRatio.
func (p *UserPreference) EffectiveNewCardRatio() NewCardRatio {
	if p == nil || p.NewCardRatio.IsZero() {
		return DefaultNewCardRatio
	}
	return p.NewCardRatio
}

// EffectiveLearnDisplayMode returns the mode to apply. A nil preference (no
// row) and an unset mode both resolve to DefaultLearnDisplayMode.
func (p *UserPreference) EffectiveLearnDisplayMode() LearnDisplayMode {
	if p == nil || p.LearnDisplayMode == "" {
		return DefaultLearnDisplayMode
	}
	return p.LearnDisplayMode
}
