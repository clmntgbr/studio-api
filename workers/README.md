# Python pipeline workers

Go workers live under `cmd/worker-*` and `internal/*`. This directory holds **Python** consumers for vision-heavy steps that are not worth porting to Go yet.

## `workers/scenes` → `worker-scenes`

| Item | Value |
| --- | --- |
| **Role** | Scene / ad-boundary detection on proxy video (PySceneDetect-style analysis) |
| **Compose service** | `worker-scenes` (`workers/scenes/Dockerfile`) |
| **Queue** | `q.scenes` (`job.scenes` on `studio.jobs`) |
| **Results** | `studio.results` (`result.scenes.succeeded` / failed) |
| **Progress** | `studio.progress` |
| **Env** | `RABBITMQ_URL`, `S3_*`, `WORK_DIR`, `SCENES_CONTENT_THRESHOLD` (default `27`) |
| **Artifacts** | `media/{id}/analysis/scenes.json` (+ related keys from worker) |

The Go binary `cmd/worker-scenes` is intentionally a stub; production uses the Python image.

## `workers/reframe` → `worker-reframe`

| Item | Value |
| --- | --- |
| **Role** | Face / speaker tracking for reframing / crop path hints |
| **Compose service** | `worker-reframe` (`workers/reframe/Dockerfile`) |
| **Queue** | `q.reframe` (`job.reframe` on `studio.jobs`) |
| **Results** | `studio.results` (`result.reframe.succeeded` / failed) |
| **Progress** | `studio.progress` |
| **Env** | `RABBITMQ_URL`, `S3_*`, `WORK_DIR`, `REFRAME_SAMPLE_FPS` (default `5`) |

Both workers use the same RabbitMQ envelope conventions as Go (`studio.jobs` / `studio.results` / `studio.progress`) and MinIO for inputs/outputs.

## Local run

```bash
# From repo root, with stack up (RabbitMQ + MinIO healthy)
docker compose up -d worker-scenes worker-reframe
```

Build contexts are declared in `compose.yaml` with `dockerfile: workers/{scenes,reframe}/Dockerfile`.