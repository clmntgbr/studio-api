# Worker package inventory

Date: 2026-12-02  
Sources: `docs/superpowers/plans/2026-11-24-fetch-media-split.md`, `docs/superpowers/specs/2026-11-24-fetch-media-split-design.md`, `compose.yaml`, `cmd/*/main.go`, `go list`/import graph.

This document classifies each package under `internal/{pipeline,workerstub,studio,llm,silence,renderworker,media,fetch,transcribe,textdetect}`. **No code deletion** — implementation follows product validation.

## Summary

| Package | Status | `cmd/*` entrypoint | Compose | Notes |
| --- | --- | --- | --- | --- |
| `pipeline` | **Active (library)** | — (used by fetch, media, silence, studiojobs, HTTP command) | n/a | FFmpeg/SSRF/yt-dlp helpers |
| `studio` | **Active (library)** | — (all studio pipeline workers + studiojobs) | n/a | `envelope`, `topology` |
| `fetch` | **Active** | `worker-fetch` | default stack | Replaces ingest fetch stage |
| `media` | **Active** | `worker-media` | default stack | probe / audio / proxy / waveform |
| `silence` | **Active** | `worker-silence` | default stack | |
| `transcribe` | **Active** | `worker-transcribe` | default stack | |
| `textdetect` | **Active** | `worker-text` | default stack | |
| `llm` | **Active** | `worker-llm` | default stack | |
| `renderworker` | **Active** | `worker-render` | default stack | Serial encode |
| `workerstub` | **Active (stub)** | `worker-detect`, `worker-denoise`, `worker-analyze`, `worker-translate` | detect: `legacy`; denoise: `denoise`; analyze/translate: default | Scaffold consumers only |

### Related (not in table scope)

- **Python** `workers/scenes` → compose `worker-scenes` (`q.scenes`); Go `cmd/worker-scenes` is a deprecation stub.
- **Python** `workers/reframe` → compose `worker-reframe` (`q.reframe`).

## Per-package detail

### `internal/pipeline`

- **Importers:** `internal/fetch`, `internal/media`, `internal/silence`, `internal/infrastructure/messaging/studiojobs`, `internal/application/command/media`, `internal/interfaces/http/handler` (from-URL SSRF).
- **Verdict:** Active shared library; central to fetch/media split plan.

### `internal/studio`

- **Importers:** All Go pipeline workers, `studiojobs`, `workerstub`.
- **Verdict:** Active; target topology per fetch/media design doc.

### `internal/fetch` → `cmd/worker-fetch`

- Compose: always on (pipeline worker).
- Queue: `q.fetch`.

### `internal/media` → `cmd/worker-media`

- Compose: always on.
- Queues: `q.probe`, `q.audio`, `q.proxy`, `q.waveform` (single process).

### `internal/silence` → `cmd/worker-silence`

- Queue: `q.silence`.

### `internal/transcribe` → `cmd/worker-transcribe`

- Queue: `q.transcribe`.

### `internal/textdetect` → `cmd/worker-text`

- Queue: `q.text`.

### `internal/llm` → `cmd/worker-llm`

- Queue: `q.llm`.

### `internal/renderworker` → `cmd/worker-render`

- Queue: `q.render`; prefetch 1 by design.

### `internal/workerstub` → `cmd/worker-{detect,denoise,analyze,translate}`

- **detect:** compose profile `legacy` — off by default.
- **denoise:** compose profile `denoise` — off by default.
- **analyze / translate:** default compose services; stub only (log + ack).

## Files >400 lines — proposed split (one PR per package)

### `internal/renderworker/worker.go` (~726 lines)

| PR | New files (suggested) | Responsibility |
| --- | --- | --- |
| renderworker-1 | `consumer.go` | AMQP connect, consume loop, ack/nack |
| renderworker-2 | `handle_job.go` | Job routing, progress, result publish |
| renderworker-3 | `encode.go` | FFmpeg invocation, caption burn, split |

### `internal/media/worker.go` (~452 lines)

| PR | New files (suggested) | Responsibility |
| --- | --- | --- |
| media-1 | `consumer.go` | Multi-queue setup, prefetch |
| media-2 | `probe.go`, `audio.go`, `proxy.go`, `waveform.go` | One handler file per job type |
| media-3 | `upload.go` | Shared S3 upload helpers |

No other listed packages exceed 400 lines at time of inventory.

## Domain `time.Now()` remaining

P2.13 complete: **0** `time.Now()` under `internal/domain/**`. Constructors/mutators take `port.Clock`; DI wires `infrastructure/clock.RealClock` (tests use `FixedClock`).

## Next steps (post-validation)

1. Split `renderworker` then `media` per tables above.
2. Replace or implement real logic for `workerstub` services (analyze/translate/detect/denoise) per product roadmap.