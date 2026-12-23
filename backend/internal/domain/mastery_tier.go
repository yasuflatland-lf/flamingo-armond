package domain

// The 21-day cutoff mirrors Anki's mature-card interval threshold. At RequestRetention 0.9,
// the raw FSRS interval equals stability before scheduler adjustments. Revisit if retention becomes configurable.
const MatureStabilityDays = 21.0

// Mastery and known-review populations agree only in long-term mode, since short-term
// learning phases can reach this stability without reaching Review. Revisit if scheduler mode changes.
const LearnedStabilityDays = 7.0

func IsLearned(stability float64) bool {
	return stability >= LearnedStabilityDays
}

type MasteryTier int

const (
	TierInProgress MasteryTier = iota
	TierLearned
	TierMature
)

var MasteryTierBounds = [...]float64{LearnedStabilityDays, MatureStabilityDays}

type MasteryTally struct {
	CardgroupID CardgroupID
	Tier        MasteryTier
	Count       int
}
