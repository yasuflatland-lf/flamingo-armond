package usecase

const (
	cursorIDA       = "00000000-0000-4000-8000-00000000000a"
	cursorIDB       = "00000000-0000-4000-8000-00000000000b"
	cursorIDC       = "00000000-0000-4000-8000-00000000000c"
	cursorIDD       = "00000000-0000-4000-8000-00000000000d"
	cursorIDE       = "00000000-0000-4000-8000-00000000000e"
	cursorForeignID = "00000000-0000-4000-8000-00000000000f"
)

func idCursor(id string) *PageCursor {
	return &PageCursor{ID: id}
}

func orderedCursor(id string, ord PageOrdering, key string) *PageCursor {
	return &PageCursor{ID: id, HasOrdering: true, Ordering: ord, OrderKey: key}
}
