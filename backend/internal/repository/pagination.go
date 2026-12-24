package repository

import "strings"

// Even the maximum page needs one extra row. See .claude/rules/pagination.md.
const PageCap = 101

func ClampPageSize(want int) int {
	if want < 0 {
		return 0
	}
	if want > PageCap {
		return PageCap
	}
	return want
}

// Expanding the tuple comparison keeps the SQL portable across dialects.
func cursorTupleWhere(alias, field, fieldOp, idOp string, fieldVal, idVal any) (string, []any) {
	idCol := "id"
	if alias != "" {
		idCol = alias + ".id"
	}
	return "(" + field + " " + fieldOp + " ? OR (" + field + " = ? AND " + idCol + " " + idOp + " ?))",
		[]any{fieldVal, fieldVal, idVal}
}

type cursorSpec struct {
	alias      string
	orderCol   string
	tieCol     string
	tieDir     SortOrder
	tieValue   func() (any, error)
	idDir      SortOrder
	isIDOrder  bool
	fieldValue func() (any, error)
}

func (s cursorSpec) idColumn() string {
	if s.alias == "" {
		return "id"
	}
	return s.alias + ".id"
}

func buildOrderClause(spec cursorSpec, dir SortOrder) string {
	d := string(dir)
	idCol := spec.idColumn()
	if spec.isIDOrder {
		return idCol + " " + d
	}
	idDir := d
	if spec.idDir != "" {
		idDir = string(spec.idDir)
	}
	order := spec.orderCol + " " + d
	if spec.tieCol != "" {
		order += ", " + spec.tieCol + " " + string(spec.tieDir)
	}
	return order + ", " + idCol + " " + idDir
}

func cursorOp(dir SortOrder) string {
	if dir == SortDesc {
		return "<"
	}
	return ">"
}

func buildCursorWhere(spec cursorSpec, dir SortOrder, idVal any) (string, []any, error) {
	fieldOp := cursorOp(dir)
	if spec.isIDOrder {
		return spec.idColumn() + " " + fieldOp + " ?", []any{idVal}, nil
	}
	idOp := fieldOp
	if spec.idDir != "" {
		idOp = cursorOp(spec.idDir)
	}
	val, err := spec.fieldValue()
	if err != nil {
		return "", nil, err
	}
	if spec.tieCol != "" {
		tie, err := spec.tieValue()
		if err != nil {
			return "", nil, err
		}
		// The inclusive bound lets the index skip batches before the cursor.
		field := spec.orderCol + " " + fieldOp
		clause := "(" + field + "= ? AND (" + field + " ? OR " +
			spec.tieCol + " " + cursorOp(spec.tieDir) + " ? OR (" +
			spec.tieCol + " = ? AND " + spec.idColumn() + " " + idOp + " ?)))"
		return clause, []any{val, val, tie, tie, idVal}, nil
	}
	clause, args := cursorTupleWhere(spec.alias, spec.orderCol, fieldOp, idOp, val, idVal)
	return clause, args, nil
}

func searchLikePattern(search *string) (string, bool) {
	if search == nil {
		return "", false
	}
	trimmed := strings.TrimSpace(*search)
	if trimmed == "" {
		return "", false
	}
	return "%" + escapeLikePattern(trimmed) + "%", true
}
