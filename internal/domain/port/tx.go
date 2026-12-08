package port

import "context"

// TxManager runs fn in a database transaction. Repositories called with the
// context passed to fn take part in that transaction.
// Nested calls join the outer transaction.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
