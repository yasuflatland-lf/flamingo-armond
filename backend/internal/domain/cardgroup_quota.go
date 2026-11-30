package domain

import "math"

// GeneralUserCardgroupLimit is the maximum number of cardgroups an owner
// subject to the quota may hold. The usecase decides who is exempt.
const GeneralUserCardgroupLimit = 5

// CardgroupQuota represents an owner's cardgroup count and exemption.
type CardgroupQuota struct {
	current int
	exempt  bool
}

// NewCardgroupQuota constructs a quota from the owner's count and exemption.
func NewCardgroupQuota(current int64, exempt bool) CardgroupQuota {
	return CardgroupQuota{current: int(current), exempt: exempt}
}

// Current returns the number of cardgroups the owner holds.
func (q CardgroupQuota) Current() int { return q.current }

// Reached reports whether the quota prevents another cardgroup.
func (q CardgroupQuota) Reached() bool {
	return !q.exempt && q.current >= GeneralUserCardgroupLimit
}

// Remaining returns the number of cardgroups the owner can add.
// Exempt owners have math.MaxInt remaining.
func (q CardgroupQuota) Remaining() int {
	if q.exempt {
		return math.MaxInt
	}
	return max(0, GeneralUserCardgroupLimit-q.current)
}
