package agonts

import (
	"context"
	"fmt"
)

func (a *Agent[TDeps, TOutput]) RunStream(ctx context.Context, deps TDeps, prompt string) (*TOutput, error) {
	return nil, fmt.Errorf("not implemented")
}
