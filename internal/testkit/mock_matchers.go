package testkit

import (
	"context"

	"github.com/stretchr/testify/mock"

	"umix/internal/repository"
)

var MatchedByTXContext = mock.MatchedBy(
	func(ctx context.Context) bool {
		_, ok := repository.TxFromContext(ctx)
		return ok
	},
)
