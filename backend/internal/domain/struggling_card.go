package domain

const StrugglingMinLapses = 1

type StrugglingCard struct {
	CardID CardID
	Lapses int
}

func (s FSRSState) IsStruggling() bool {
	return s.Lapses >= StrugglingMinLapses && !IsLearned(s.Stability)
}
