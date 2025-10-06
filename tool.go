package agonts

import (
	"context"
)

type Tool[TDeps any] interface {
	Run(ctx context.Context, deps TDeps) (string, error)
}
