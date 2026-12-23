package repository

import (
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

func TestClassifyCardWriteErr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		frontIndex string
		first      []error
		want       error
		wantCalls  int
	}{
		{
			name:       "first match skips later classifiers",
			err:        &pgconn.PgError{Code: "23505", ConstraintName: cardsFrontIndex},
			frontIndex: cardsFrontIndex,
			first:      []error{ErrCardDuplicateFront, ErrCardCardgroupNotFound},
			want:       ErrCardDuplicateFront,
			wantCalls:  1,
		},
		{
			name:       "second classifier matches",
			err:        &pgconn.PgError{Code: "23503", ConstraintName: "cards_cardgroup_id_fkey"},
			frontIndex: cardsFrontIndex,
			first:      []error{nil, ErrCardCardgroupNotFound},
			want:       ErrCardCardgroupNotFound,
			wantCalls:  2,
		},
		{
			name:       "text length fallback",
			err:        &pgconn.PgError{Code: "23514", TableName: "cards", ConstraintName: "cards_back_length"},
			frontIndex: cardsFrontIndex,
			first:      []error{nil, nil},
			want:       &TextLengthViolationError{Constraint: "cards_back_length", Field: "back"},
			wantCalls:  2,
		},
		{
			name:       "front index fallback",
			err:        &pgconn.PgError{Code: "54000", ConstraintName: masterCardsFrontIndex},
			frontIndex: masterCardsFrontIndex,
			first:      []error{nil, nil},
			want:       &TextLengthViolationError{Constraint: masterCardsFrontIndex, Field: "front"},
			wantCalls:  2,
		},
		{
			name:       "no matching classifier",
			err:        &pgconn.PgError{Code: "23505", ConstraintName: "cards_pkey"},
			frontIndex: cardsFrontIndex,
			first:      []error{nil, nil},
			wantCalls:  2,
		},
		{
			name:       "text length without first classifiers",
			err:        &pgconn.PgError{Code: "23514", TableName: "master_cards", ConstraintName: "master_cards_front_length"},
			frontIndex: masterCardsFrontIndex,
			want:       &TextLengthViolationError{Constraint: "master_cards_front_length", Field: "front"},
		},
		{
			name:       "front index without first classifiers",
			err:        &pgconn.PgError{Code: "54000", ConstraintName: cardsFrontIndex},
			frontIndex: cardsFrontIndex,
			want:       &TextLengthViolationError{Constraint: cardsFrontIndex, Field: "front"},
		},
		{
			name:       "duplicate without first classifiers",
			err:        &pgconn.PgError{Code: "23505", ConstraintName: cardsFrontIndex},
			frontIndex: cardsFrontIndex,
		},
		{
			name:       "first match takes priority over text length",
			err:        &pgconn.PgError{Code: "23514", TableName: "cards", ConstraintName: "cards_front_length"},
			frontIndex: cardsFrontIndex,
			first:      []error{ErrCardDuplicateFront},
			want:       ErrCardDuplicateFront,
			wantCalls:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			var first []func(error) error
			for _, result := range tt.first {
				first = append(first, func(err error) error {
					require.Same(t, tt.err, err)
					calls++
					return result
				})
			}
			got := classifyCardWriteErr(tt.err, tt.frontIndex, first...)
			require.Equal(t, tt.wantCalls, calls)
			if _, ok := tt.want.(*TextLengthViolationError); ok {
				require.Equal(t, tt.want, got)
			} else {
				require.ErrorIs(t, got, tt.want)
			}
		})
	}
}
