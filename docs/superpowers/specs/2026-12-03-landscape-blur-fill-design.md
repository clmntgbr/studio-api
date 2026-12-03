# Landscape blur fill (fond flouté)

**Date:** 2026-12-03  
**Status:** approved  
**Scope:** studio-api + studio-app

## Goal

When the selected output format is **landscape**, offer a toggle **Fond flouté** that:

1. Shows a live preview of the video with a **blurred fill** instead of black letterbox bars.
2. Encodes the same look in the final master/clips via ffmpeg (`crop_mode` effective = `fit_blur`).

## Decisions (locked)

| Topic | Choice |
|-------|--------|
| UX | Toggle under FormatPicker, visible only when selected preset family is landscape |
| Preview + export | Both (A) |
| Bar orientation | Prefer **top/bottom** when the source letterboxes vertically; same algorithm fills left/right when the source is taller than 16:9 (contain + cover-blur). Forced “always top/bottom only” is geometrically impossible for portrait→16:9 without cropping the sharp layer to full frame. |
| Persistence | Bool on `media_configuration` |
| Presets | No new chips; landscape presets keep `crop_mode = none`; toggle overrides at plan time |

## Current state

- Enum `crop_mode` already includes `fit_blur` (`migrations/00003_studio_core.sql`).
- `videoGeometry()` only handles fill-crop (`center`/`left`/`right`/…) and letterbox black (`none` / default). **`fit_blur` is unimplemented.**
- Landscape presets (Master / YouTube / Podcast / Vlog) share 1920×1080, `crop_mode = none`.
- Preview uses `object-fit: contain` → black bars.

## Design

### 1. Persistence

New column on `media_configuration`:

- `blur_fill BOOLEAN NOT NULL DEFAULT false`
- JSON API: `blurFill` (mirror `renderMaster`)

Migration: `00023_blur_fill.sql`.

Wire through: domain entity → write/read models → update configuration command → media handler DTO/presenter → app types/hooks.

### 2. Effective crop mode at render

When building the queued plan / create render:

```
effectiveCrop = preset.CropMode
if cfg.BlurFill && preset is landscape (aspect 16:9 or width > height) && preset.CropMode == "none":
  effectiveCrop = "fit_blur"
```

- Include `effectiveCrop` (or `blurFill`) in the render **fingerprint** so toggling does not reuse a black-letterbox encode.
- Persist `Crop.Mode = effectiveCrop` on `renderplan.Plan` (worker does not need to know about `blurFill`).
- Non-landscape presets: ignore `blurFill` (toggle hidden; if somehow set, do not override face_track / center / etc.).

### 3. FFmpeg `fit_blur`

Replace the single scale chain for `fit_blur` with a per-segment split:

1. **Background:** scale to **cover** `W×H`, center crop, strong blur (`gblur` or `boxblur`), `setsar=1`.
2. **Foreground:** scale to **contain** `W×H` (decrease), `setsar=1`.
3. **Overlay:** center FG on BG → labeled `[vN]`.

Keep existing audio trim/fade and concat unchanged.

Unit-test `videoGeometry` / filter builder for `fit_blur` (string contains `split`, `gblur`/`boxblur`, `overlay`).

Blur strength: fixed default (e.g. `gblur=sigma=20`) — not user-configurable in v1.

### 4. UI (studio-app)

**Timeline editor** (`FormatPicker` block):

- After format chips, if `formatFamily(selectedPreset) === "landscape"`:
  - checkbox / switch **Fond flouté**
  - helper: « Bandes remplies avec un flou de la vidéo (export inclus). »
- Bound to `config.blurFill`; `PATCH` via existing `updateConfiguration`.
- Hide when audio / portrait / square selected.
- Switching away from landscape does not clear the stored flag (reappears when returning to landscape).

**Preview** (watch page + editor preview):

- When `blurFill && landscape`:
  - Outer frame = preset aspect (16:9).
  - Background layer: same video `object-fit: cover` + CSS `filter: blur(…) scale(1.05)` (avoid edge bleed).
  - Foreground: `object-fit: contain`.
- When off: keep current black letterbox / contain.

### 5. API surface

| Method | Change |
|--------|--------|
| `GET …/configuration` | `blurFill: boolean` |
| `PATCH …/configuration` | optional `blurFill` |
| Render create / batch | no new body field — read from configuration when building plan |

Handler tests: update configuration success + present field on get (follow existing `renderMaster` patterns).

### 6. Out of scope (v1)

- Blur intensity / color controls
- New output preset rows
- Applying blur fill to portrait/square formats
- Changing seed `settings.profile` metadata

## Testing

- API: configuration PATCH/GET for `blurFill`; render plan / fingerprint changes when flag flips.
- Worker: geometry/filter unit tests for `fit_blur`.
- App: toggle visibility by family; preview class/structure when on (component test if cheap, else manual).

## Success criteria

1. Landscape + toggle on → preview shows blur fill, not black bars.
2. Same setting → exported MP4 matches (blur fill, not black pad).
3. Toggle off → previous letterbox black behavior.
4. Portrait / vertical chips: toggle hidden; encode unchanged.
