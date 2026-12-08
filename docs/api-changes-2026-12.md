# Changements de l'API HTTP (décembre 2026)

Note pour le front, après l'audit du 7 décembre 2026 (`docs/reviews/audit_07122026.md`).
Aucune route n'est ajoutée, supprimée ou renommée. Les formats des réponses en succès
ne changent pas. Seules les réponses d'erreur changent : leur statut, leur message ou leur format.

## Format des erreurs

Toutes les erreurs répondent en JSON, y compris les 404 et 405 du routeur et les erreurs non
gérées, qui répondaient avant en `text/plain`.

```json
{ "message": "Media not found" }
```

Erreur de validation (corps JSON ou query string) :

```json
{ "message": "Validation failed", "errors": { "sourceEndMs": "is required" } }
```

Corps JSON ou query string illisible : `{ "message": "Invalid request body" }` ou
`{ "message": "Invalid query parameters" }`, sans `errors`.

Une 500 ne contient jamais le texte interne de l'erreur, seulement un message générique
(`Failed to create render`, `Internal error`, …). Avant, `POST /media/:id/renders` renvoyait le
texte brut. Pour rapprocher une 500 des logs serveur, utiliser l'en-tête `X-Request-ID` de la
réponse.

Il n'y a pas de champ `code`. Le front ne doit pas se fier au texte de `message` pour
choisir un comportement : seul le statut est stable. Si le front a besoin de distinguer deux
erreurs de même statut, il faut définir ensemble des codes (par exemple `media_not_ready`).

## « Pas prêt » : toujours 409

Une action demandée sur un média, ou un fichier dérivé, qui n'est pas encore prêt répond
désormais `409 Conflict`. Le front peut afficher « réessayez quand le traitement est terminé »
pour tout 409 sur ces routes.

| Route | Message | Avant | Après |
|---|---|---|---|
| `POST /api/media/:id/renders` | `media source not ready`, `proxy not ready for reframe` | 404 | 409 |
| `POST /api/media/:id/renders` | `media is not ready` | 409 | 409 |
| `POST /api/clips/:id/render` | `media is not ready` | 404 | 409 |
| `POST /api/media/:id/clips/analyze` | `words not ready` | 409 | 409 |
| `POST /api/media/:id/reanalyze` | `analysis audio not ready`, `words not ready`, `proxy not ready` | 400 | 409 |
| `GET /api/media/:id/playback` | `proxy not ready`, `source not ready`, `playback not ready` | 400 | 409 |
| `GET /api/media/:id/stream` | `proxy not ready`, `source not ready`, `playback not ready` | 400 | 409 |
| `GET /api/renders/:id/download`, `GET /api/render-batches/:id/download` | `render is not ready` | 409 | 409 |

## Autres changements de statut

| Route | Cas | Avant | Après |
|---|---|---|---|
| `POST /api/media/:id/renders`, `POST /api/clips/:id/render` | preset de sortie inconnu (`output preset not found`) | 500 | 404 |
| `GET /api/media/:id/timeline/subtitles.ass`, `.srt` | pas de transcript (`transcript not found`) ; clip hors de la timeline (`clip has no overlapping timeline segments`) | 500 | 404 |
| `POST`, `PATCH /api/subtitle-styles…` | police inconnue (`fontFamily is invalid`) | 500 | 400 |
| `POST /api/media/uploads`, `POST /api/media/:id/uploads/complete` | champ manquant (`filename is required`, `uploadId and parts are required`) | 500 | 400 |
| `GET /api/media` | `sortBy` inconnu (`Invalid sortBy`) | non filtré, la valeur partait en SQL | 400 |
| Toutes | ressource introuvable dans une erreur interne (ex. média supprimé pendant le traitement) | 500 | 404 |

Les messages 404 sont maintenant les mêmes partout, avec une majuscule : `Media not found`,
`Clip not found`, `Render not found`, `Timeline not found`, `Subtitle style not found`,
`Override not found`. Avant, certaines routes renvoyaient le texte brut en minuscules.

## À vérifier côté front

1. Les écrans qui testent `404` pour « média pas encore prêt » (création de rendu, rendu de clip)
   doivent tester `409`.
2. Les écrans qui testent `400` sur reanalyze et sur la lecture vidéo pour « pas prêt » doivent
   tester `409`.
3. Le code qui lit le corps d'une erreur en texte doit le lire en JSON (`message`).
4. `sortBy` sur `GET /api/media` accepte `createdAt`, `updatedAt`, `title`, `originalFilename`,
   `position`, `status`, `durationMs`, `sizeBytes` (ou leur forme `snake_case`). Toute autre
   valeur répond 400.
5. L'en-tête `X-Request-ID` est maintenant lisible depuis le navigateur (exposé en CORS) :
   l'afficher ou le logguer avec les erreurs 500 aide à retrouver la requête côté serveur.
