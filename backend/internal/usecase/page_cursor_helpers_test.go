package usecase

func idCursor(id string) *PageCursor {
	return &PageCursor{ID: id}
}

func orderedCursor(id string, ord PageOrdering, key string) *PageCursor {
	return &PageCursor{ID: id, HasOrdering: true, Ordering: ord, OrderKey: key}
}
