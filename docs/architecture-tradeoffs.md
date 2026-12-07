# Architecture trade-offs

Measured 2026-12-07 (audit point A15). This page records what the current
HTTP structure costs; it does not change it.

## One port per use case

Each HTTP handler struct depends on one small interface per use case, declared
in `<resource>_ports.go` and satisfied by the application handlers.

| Resource | Interfaces in `*_ports.go` | Constructor parameters | HTTP methods |
|---|---|---|---|
| `clip` | 6 | 6 | 6 |
| `detection` | 1 | 1 | 1 |
| `llmartifact` | 1 | 1 | 1 |
| `media` | 11 | 11 | 11 |
| `minio_webhook` | 1 | 2 | 1 |
| `outputpreset` | 1 | 1 | 1 |
| `override` | 2 | 2 | 2 |
| `realtime` | 1 | 1 | 1 |
| `render` | 6 | 6 | 5 |
| `subtitlestyle` | 5 | 5 | 5 |
| `timeline` | 6 | 6 | 10 |
| `transcript` | 2 | 2 | 2 |
| `user` | 1 | 1 | 1 |
| `user_webhook` | 4 | 4 | 1 |

Adding one endpoint to an existing resource touches 6 places:

1. the application command/query (`internal/application/...`);
2. a new interface in `<resource>_ports.go`;
3. a new field and constructor parameter in `<resource>_handler.go`, plus the method;
4. the wiring in `cmd/api/di/container.go`;
5. the route in `cmd/api/routes.go`;
6. a mock and scenarios in `handler/test/<resource>/`.

What it buys: every handler test substitutes exactly one use case, and the
handler package never imports a concrete application type.

## Alternative for large resources

For `media` (11 parameters), one interface per resource would cut steps 2 and 3
to a method signature:

```go
// media_ports.go
type mediaUseCases interface {
	InitiateUpload(ctx context.Context, cmd mediacmd.InitiateUploadCommand) (*mediacmd.InitiateUploadResult, error)
	PresignParts(ctx context.Context, cmd mediacmd.PresignPartsCommand) ([]port.UploadPartURL, error)
	// ... one method per use case
}

func NewMediaHandler(uc mediaUseCases) *MediaHandler
```

`cmd/api/di` would provide a small adapter struct that forwards each method to
the existing `*Handler.Handle`. Estimated diff: about 120 lines added (adapter),
60 removed (fields, parameters, interfaces); the test mocks of `media` would
become one struct with optional function fields.

Cost: the adapter is boilerplate of its own, and a test that only exercises one
endpoint must still provide a value for the whole interface.

Recommendation: keep the current pattern. Revisit a resource when its
constructor goes past ~12 parameters.

## Read and write repositories

`persistence/read` and `persistence/write` hit the same tables. Since A10 both
use the shared GORM models in `persistence/model`, so the split is about which
interface a use case depends on (views vs aggregates), not about storage. Keep
it; do not add a read database or read-side models unless a query needs them.
