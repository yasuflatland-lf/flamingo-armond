package domain

import "github.com/rotisserie/eris"

// Values are stored in swipe_records.rating and sent by the swipe UI.
type Rating int

const (
	RatingAgain Rating = 1
	RatingHard  Rating = 2
	RatingGood  Rating = 3
	RatingEasy  Rating = 4
)

func (r Rating) IsValid() bool {
	return r >= RatingAgain && r <= RatingEasy
}

// Include Good so success remains correct if the swipe UI starts emitting it.
func (r Rating) IsSuccess() bool { return r >= RatingGood }

func RatingFromSwipe(rating int) (Rating, error) {
	switch rating {
	case 1:
		return RatingAgain, nil
	case 2:
		return RatingHard, nil
	case 4:
		return RatingEasy, nil
	default:
		return 0, eris.Errorf("rating: unknown swipe rating %d", rating)
	}
}
