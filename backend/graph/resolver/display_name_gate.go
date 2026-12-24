package resolver

import (
	"context"

	"github.com/99designs/gqlgen/graphql"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"

	"backend/internal/gqlerr"
)

type DisplayNameRequirer interface {
	Require(ctx context.Context) error
}

var exemptQueries = map[string]bool{
	"me": true, "health": true, "__typename": true, "__schema": true, "__type": true,
}
var exemptMutations = map[string]bool{
	"updateProfile": true, "deleteMyAccount": true, "__typename": true,
}

func requiresDisplayName(op ast.Operation, rootFields []string) bool {
	var exempt map[string]bool
	switch op {
	case ast.Query:
		exempt = exemptQueries
	case ast.Mutation:
		exempt = exemptMutations
	default:
		return true
	}
	for _, name := range rootFields {
		if !exempt[name] {
			return true
		}
	}
	return false
}

func DisplayNameGateMiddleware(gate DisplayNameRequirer) graphql.OperationMiddleware {
	if gate == nil {
		panic("resolver: nil display name gate")
	}
	return func(ctx context.Context, next graphql.OperationHandler) graphql.ResponseHandler {
		opCtx := graphql.GetOperationContext(ctx)
		op := opCtx.Operation
		root := "Query"
		if op.Operation == ast.Mutation {
			root = "Mutation"
		}
		fields := graphql.CollectFields(opCtx, op.SelectionSet, []string{root})
		names := make([]string, len(fields))
		for i, field := range fields {
			names[i] = field.Name
		}
		if requiresDisplayName(op.Operation, names) {
			if err := gate.Require(ctx); err != nil {
				wireErr := gqlerr.FromUsecaseError(ctx, err).(*gqlerror.Error)
				return graphql.OneShot(&graphql.Response{Errors: gqlerror.List{wireErr}})
			}
		}
		return next(ctx)
	}
}
