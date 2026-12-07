# Glossary

One line per domain term. Use these words in code, API paths, logs and docs.

| Term | Meaning | Code |
|---|---|---|
| **media** | A source video owned by a user (uploaded or fetched from a URL) and everything derived from it. | `domain/media.MediaFile` |
| **step** | One stage of the media pipeline (fetch, probe, audio, proxy, waveform, silence, transcribe, text, llm, scenes, reframe, render) and its current status. | `domain/media.ProcessingStep` |
| **step run** | One attempt of a step (a step can run several times: retries, reanalyze). | `domain/media.ProcessingStepRun` |
| **detection** | A time interval a detector flagged (silence, filler, repetition, false start, sponsor, ad). | `domain/detection.Detection` |
| **override** | A user decision that forces a detection interval to be kept or removed. | `domain/detection.Override`, `application/command/override` |
| **timeline** | The versioned cut list built from the detections, overrides and configuration of a media. | `domain/timeline`, `domain/timeline/engine` |
| **clip** | A selected sub-range of the timeline (manual or proposed by the LLM) that can be rendered alone. | `domain/clip` |
| **render** | One output file to produce from a timeline (master, clip or custom) with an output preset. | `domain/render.Render` |
| **render batch** | The renders created by one "Render" action; downloaded together. | `domain/render.Batch` |
| **encode** | Older word for a **render** (one member of a batch). Still used in comments and in the `/renders/:id/download` route, which accepts a render id for compatibility. Do not use it in new code: say render. | — |
| **output preset** | Target format of a render: size, aspect ratio, crop mode, codecs, bitrates. | `domain/outputpreset.Preset` |
| **subtitle style** | A user's caption styling (font, position, words per line) burnt into renders or exported. | `domain/subtitlestyle.Style` |
| **LLM artifact** | Raw output of the LLM analysis of a media (chapters, sponsors, viral clip candidates). | `domain/llmartifact.Artifact` |
| **job** | A message on `studio.jobs` asking a pipeline worker to run a step. Its result comes back on the results exchange. | `studio/envelope`, `worker/runner` |
| **event** | A domain event stored in the outbox and dispatched by `cmd/event-worker`. Not the same as a job. | `domain/event`, `application/event` |
