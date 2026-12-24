package domain

import "time"

type StudyStreak struct {
	Days               int
	ThroughPreviousDay bool
}

func StudyStreakFromTallies(tallies []ReviewTally, now time.Time) StudyStreak {
	reviewed := make(map[string]bool)
	for _, tally := range tallies {
		reviewed[tally.LearnDay] = true
	}

	day := StartOfLearnDay(now)
	today := reviewed[LearnDayKey(day)]
	if !today {
		day = day.AddDate(0, 0, -1)
	}
	days := 0
	for reviewed[LearnDayKey(day)] {
		days++
		day = day.AddDate(0, 0, -1)
	}
	return StudyStreak{Days: days, ThroughPreviousDay: !today && days > 0}
}

func (s StudyStreak) CappedAt(maxDays int) StudyStreak {
	s.Days = min(s.Days, maxDays)
	return s
}
