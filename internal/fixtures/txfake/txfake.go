// Package txfake provides a port.TxManager for unit tests.
package txfake

import "context"

// Passthrough runs fn directly with the given context, without a transaction.
type Passthrough struct{}

func (Passthrough) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}
