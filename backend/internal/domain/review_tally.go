package domain

import "time"

type ReviewTally struct {
	LearnDay string
	InLast30 bool
	InLast7  bool
	Rating   Rating
	Known    bool
	// Counting elapsed UTC dates could mark a review on its JST due day late.
	OnTime bool
	Count  int
	// Dividing by 10 keeps the easiest difficulty (1.0) from appearing hardest.
	DifficultySum float64
}

type ReviewTallyWindow struct{ Since, Since30, Since7 time.Time }
