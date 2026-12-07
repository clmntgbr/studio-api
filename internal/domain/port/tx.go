package port

import "context"

// TxManager runs fn in a database transaction. Repositories called with the
// context passed to fn take part in that transaction. It replaces the
// WithTransaction method of the repositories, which wrongly suggests a
// transaction belongs to one aggregate (most of them also write the outbox).
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
