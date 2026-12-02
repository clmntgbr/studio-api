# Analyse de code studio-api : bugs et risques relevés en lisant le code

Date : 2026-12-02. Complément de `review_02122026.md` (qui reste architecture + infra).

Chaque point indique le fichier, la ligne, ce qui a été vérifié (lecture de code, grep, ou test temporaire) et un **Prompt de correction** pour une autre IA.

## Avertissement sur l'état du code

Le working tree a changé depuis la revue initiale : beaucoup de fichiers modifiés et de nouveaux fichiers (`clock`, `split.go`, `validate.go`, `results_retry.go`, etc.). Les constats ci-dessous portent sur l'état actuel.

Vérifications rapides de l'état courant :
- `go vet ./...` : OK.
- `go test ./internal/interfaces/http/handler/test/user_webhook/` : OK (P1.1 corrigé).
- `internal/infrastructure/centrifugo/token.go` : claim `channels` ajouté (P1.2 partiellement traité, à valider runtime).
- `cmd/api/main.go` : `ProxyHeader` présent (P1.3 partiellement traité).
- `centrifugo/config.json` : `allow_subscribe_for_client` encore présent.

Je n'ai pas re-vérifié tous les points de `review_02122026.md`.

## C1. P0 : aucune isolation par utilisateur sur les données

- Fichiers : `migrations/00018_drop_project.sql` ; `internal/interfaces/http/handler/media_handler.go:216-231` (et tous les handlers) ; `internal/application/query/*/get*.go`.
- Vérifié :
  - La migration 00018 supprime la table `project` et toutes les colonnes `project_id`.
  - Aucune table n'a de `user_id` ou `owner` (grep sur `migrations/` et `internal/infrastructure/persistence/`).
  - Les handlers appellent `httpctx.GetUser(c)` pour vérifier que l'utilisateur est connecté, puis ignorent le résultat.
  - Les query handlers (`GetMediaQuery`, `GetQuery` render, `GetQuery` clip, `GetTimelineQuery`, etc.) n'ont aucun paramètre d'utilisateur.
  - Les repos read filtrent seulement par `id` ou `media_file_id`.
- Conséquence : tout utilisateur authentifié peut lire, modifier, supprimer ou rendre n'importe quel média, rendu, clip, timeline ou style, s'il connaît l'UUID. Les UUID ne sont pas secrets (ils apparaissent dans les URL, les events temps réel et les réponses).
- Ce point est le plus grave du projet. Il n'apparaît pas dans la revue architecture parce que la structure ne le montre pas.
- À confirmer avec l'équipe : l'application est-elle voulue mono-tenant (un seul studio) ? Si oui, il faut le dire explicitement et restreindre l'inscription. Si non, c'est une faille d'autorisation.

**Prompt de correction :**
> Ajoute l'isolation par utilisateur. (1) Nouvelle migration Goose (ne modifie pas les anciennes) : ajoute `owner_user_id UUID NOT NULL` (FK vers `users(id)`, index) sur `media_file`, puis propage à `clip`, `render`, `render_batch`, `timeline`, `subtitle_style`, `overlay`, `llm_artifact` via la media (ou directement). Pour les données existantes, prévois un backfill ou un choix explicite (les rattacher à un user admin). (2) Dans chaque query et command qui reçoit un id de ressource, passe `UserID` et filtre en SQL (`WHERE id = ? AND owner_user_id = ?`). Si la ressource n'appartient pas à l'utilisateur, renvoie `ErrNotFound` (404, pas 403, pour ne pas révéler l'existence). (3) Dans les handlers HTTP, récupère l'utilisateur avec `httpctx.GetUser(c)` et passe son id aux handlers, au lieu d'ignorer le résultat. (4) Ajoute un test HTTP pour chaque type de ressource : user A ne peut pas lire/modifier/supprimer la ressource de user B (404). Commence par `media` et `render`. Ne change pas le contrat JSON des réponses.

## C2. P1 : écrasement concurrent (lost update) de `media_file`

- Fichiers : `internal/application/command/media/apply_waveform_result.go:28-55` (même schéma dans `apply_probe_result.go`, `apply_proxy_result.go`, `apply_silence_result.go`, `apply_audio_result.go`, `transcript/apply_result.go`, `detection/apply_*`) ; `internal/infrastructure/persistence/write/media_repository.go:34-36`.
- Vérifié :
  - Le handler charge `m` avec `GetByID` hors transaction, puis appelle `h.media.Update(txCtx, m)` dans la transaction.
  - `Update` fait `DBWithContext(ctx, r.db).Save(mediaFileModelFromDomain(m))` : GORM réécrit toute la ligne depuis la copie en mémoire.
  - Aucun `FOR UPDATE` ni colonne `version` (grep de `FOR UPDATE` / `clause.Locking` dans `persistence/` : seulement l'outbox).
  - Le check `GetStep ... StepStatusCompleted` est fait hors transaction et sans verrou : TOCTOU.
- Conséquence : les résultats de plusieurs workers (probe, waveform, silence, transcript, detection) pour le même média arrivent en parallèle (`worker` replicas: 2, prefetch). Le dernier `Save` écrase les colonnes modifiées par les autres (statut, durée, codecs, etc.) avec des valeurs périmées.
- Ce n'est pas un problème théorique : le pipeline lance plusieurs étapes en parallèle par média.

**Prompt de correction :**
> Corrige les écritures concurrentes sur `media_file`. (1) Dans `internal/infrastructure/persistence/write/media_repository.go`, remplace `Update` (qui fait `Save`, donc réécrit toute la ligne) par des updates ciblés : `Model(&MediaFileModel{}).Where("id = ?", m.ID).Updates(map[string]any{...})` avec uniquement les champs modifiés, ou ajoute une colonne `version INT` (migration Goose) et `UPDATE ... WHERE id = ? AND version = ?`, avec erreur `ErrConcurrentUpdate` si 0 ligne. (2) Dans chaque `apply_*_result.go`, déplace `GetByID` et `GetStep` à l'intérieur de `WithTransaction`, et prends un verrou `SELECT ... FOR UPDATE` sur la ligne `media_file` (ajoute `FindForUpdate` au repo). (3) Ajoute un test d'intégration (tag `integration`) qui lance deux `ApplyXResult` concurrents sur le même média et vérifie qu'aucune colonne d'un résultat n'est perdue. Commence par `apply_probe_result.go` et `apply_waveform_result.go`.

## C3. P1 : la déduplication fait perdre les retries

- Fichiers : `internal/application/event/dedup/with_dedup.go:24-49` ; `internal/infrastructure/messaging/rabbitmq/consumer.go:95-118`.
- Vérifié par test temporaire (fichier créé puis supprimé, aucun changement dans le repo) :
  - Un handler renvoie une erreur simple (`errors.New`), non classée.
  - Le consumer traite toute erreur non `NonRetryableError` comme retryable : envoi en retry queue.
  - `With` ne libère la marque `processed_events` que si l'erreur est un `*messaging.RetryableError`.
  - Résultat : à la redélivrance, `MarkProcessed` renvoie `inserted=false`, le handler n'est pas rappelé, `err == nil`, le message est acquitté. Le test échoue avec `handler not re-run on redelivery: calls=1`.
- Second problème, même fonction : la marque est posée avant `next`. Si le process crashe entre la marque et les effets de bord (qui ne sont pas dans la même transaction que la marque), l'événement est perdu définitivement (at-most-once).

**Prompt de correction :**
> Corrige `internal/application/event/dedup/with_dedup.go`. (1) Libère la marque pour toute erreur qui sera retentée par le consumer, c.-à-d. toute erreur qui n'est pas `*messaging.NonRetryableError`. Remplace `errors.As(err, &retryable)` par `var nonRetryable *messaging.NonRetryableError; if !errors.As(err, &nonRetryable) { unmark }`. Ajoute un test dans `with_dedup_test.go` reprenant le scénario : erreur simple au 1er passage, handler rappelé au 2e. (2) Vérifie que le consumer RabbitMQ (`internal/infrastructure/messaging/rabbitmq/consumer.go`) applique bien la même règle, et documente-la dans un commentaire en tête de `With`. (3) Pour l'at-most-once : idéalement, la marque et les effets de bord partagent une transaction. Si ce n'est pas faisable maintenant, note-le dans le résumé et ne le corrige pas dans ce changement. Lance `go test ./internal/application/event/dedup/... -count=1`.

## C4. P2 : batch de rendu qui avale les erreurs et n'a pas de borne

- Fichier : `internal/application/command/render/create_batch.go` (boucle `for i := range cmd.ClipIDs`, `continue` sur erreur) ; `internal/interfaces/http/handler/render_handler.go:46-54` (`ClipIDs []string validate:"omitempty,dive,uuid"`, pas de `max`).
- Vérifié :
  - Une erreur d'enqueue sur un clip est ignorée sans log : `if err := enqueue(...); err != nil { continue }`.
  - Le client reçoit un batch « réussi » avec moins d'outputs que demandé, sans savoir lesquels ont échoué.
  - Aucune limite sur le nombre de `ClipIDs` (seulement la taille du body, 10 Mo, ce qui permet des milliers d'entrées). Chaque clip crée un job `q.render` (serial, un par un) : charge facile à produire.
- Bonne nouvelle, vérifiée : chaque clip est bien contrôlé pour appartenir au média (`render/create.go:154`, `clip.MediaFileID != cmd.MediaID`), car la boucle passe par `CreateHandler.Handle`.

**Prompt de correction :**
> Dans `internal/application/command/render/create_batch.go` : (1) Ajoute une constante `MaxBatchClips = 50` (dans le domaine render ou ce package) et renvoie une erreur de validation si `len(cmd.ClipIDs) > MaxBatchClips`. Ajoute `max=50` sur `ClipIDs` dans le DTO `createRenderBody` (`render_handler.go`). (2) Remplace le `continue` silencieux par la collecte des erreurs : `failed := []string{}`, puis, si `failed` n'est pas vide, renvoie-les dans la réponse (champ `failedClipIds` ou similaire, sans casser le contrat existant : ajoute le champ, ne le renomme pas). Log chaque échec avec `slog.Warn` (`clip_id`, `media_id`, erreur). (3) Ajoute un test : un clip d'un autre média est refusé, un échec d'enqueue apparaît dans `failedClipIds`, plus de 50 clips renvoie 400.

## C5. P2 : mapping d'erreurs HTTP par chaîne de caractères

- Fichiers : 48 occurrences de `strings.Contains(err.Error(), "not found")` dans `internal/interfaces/http/handler/` (ex. `media_handler.go:226`, `timeline_handler.go` autour de la ligne 60, `render_handler.go`).
- Vérifié : grep. Aucune erreur sentinelle n'est testée avec `errors.Is` dans ces handlers.
- Conséquences :
  - Un message d'erreur reformulé change le code HTTP (404 devient 500).
  - Une erreur qui contient « not found » par hasard (ex. « media file not found in S3 ») renvoie 404 à tort.
  - Les messages sont dupliqués dans chaque handler (déjà signalé comme « mappers dupliqués » dans uptime-api).

**Prompt de correction :**
> Remplace les `strings.Contains(err.Error(), "not found")` par des erreurs sentinelles. (1) Dans chaque package domaine concerné (`domain/media`, `domain/render`, `domain/timeline`, `domain/clip`, `domain/subtitlestyle`, `domain/detection`), déclare `var ErrNotFound = errors.New("not found")` s'il n'existe pas, et fais que les repos et les handlers l'enveloppent (`fmt.Errorf("...: %w", ErrNotFound)`). (2) Dans les handlers, remplace le test par `errors.Is(err, domainx.ErrNotFound)`. (3) Crée `internal/interfaces/http/httperr` avec une fonction `NotFoundOr500(c, err, msg)` (ou équivalent) pour éviter la duplication. Commence par `media_handler.go` et `timeline_handler.go`. Vérifie que les tests HTTP existants passent sans changer les codes attendus.

## C6. P2 : pas de middleware de récupération de panic

- Fichier : `cmd/api/main.go` (liste des `app.Use`).
- Vérifié : grep de `recover` dans `cmd/` et `internal/` : aucun résultat. Les middlewares en place sont helmet, cors, logger, limiter, Server-Timing.
- Conséquence : un panic dans un handler (ex. un index hors bornes, un déréférencement nil) ne renvoie pas de 500 JSON. La connexion est coupée, aucune trace structurée n'est produite (seul le message de `net/http` sur stderr).
- Le `ErrorHandler` Fiber ne couvre que les erreurs retournées, pas les panics.

**Prompt de correction :**
> Dans `cmd/api/main.go`, ajoute `recover.New(recover.Config{EnableStackTrace: true})` de `github.com/gofiber/fiber/v3/middleware/recover` juste après `helmet` (vérifie le nom exact du package dans la version Fiber de `go.mod`). Le middleware doit logguer avec `slog` (`error`, `path`, `method`) et renvoyer 500 `{"message":"Internal error"}`. Ajoute un test HTTP minimal : un handler de test qui panique renvoie 500 JSON et le serveur répond encore à la requête suivante.

## C7. P2 : la clé S3 de l'événement MinIO n'est pas comparée à celle du média

- Fichiers : `internal/application/command/media/mark_source_ready.go` (`key := cmd.SourceKey` ; si `cmd.SourceKey` est non vide, elle remplace `m.StorageKey`) ; `internal/interfaces/http/handler/minio_webhook_handler.go:44-84`.
- Vérifié : le handler de webhook dérive `mediaID` depuis le chemin de la clé (`media/<uuid>/source/...`), puis passe `SourceKey` tel quel. Le `MarkSourceReady` ne vérifie pas que cette clé est celle que l'API a générée à l'`initiate_upload` (`m.StorageKey`).
- Atténuation : le webhook est protégé par un secret (`ConstantTimeCompare`). Le risque vient d'un événement mal formé ou d'un futur émetteur, pas d'un utilisateur externe.

**Prompt de correction :**
> Dans `internal/application/command/media/mark_source_ready.go`, quand `m.StorageKey != nil` et `cmd.SourceKey != ""` et qu'ils diffèrent, renvoie une erreur `NonRetryable` (`source key mismatch`) et logue-la. Ne fais plus confiance à `cmd.SourceKey` seul. Pour le fetch (`result.fetch.succeeded`), la clé vient de l'API donc le même contrôle s'applique. Ajoute un test table-driven : clé identique (OK), clé différente (rejet), `m.StorageKey` nil (comportement actuel conservé).

## C8. P3 : extension de fichier non nettoyée dans la clé S3

- Fichier : `internal/application/command/media/initiate_upload.go:65,78` : `ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(cmd.Filename)), ".")`, puis `key := fmt.Sprintf("media/%s/source/original.%s", ...)`.
- Vérifié : l'extension vient du nom fourni par le client, sans whitelist ni limite de longueur. Elle entre dans la clé S3 et dans la réponse.
- Risque faible : l'UUID préfixe la clé, donc pas de traversée de chemin. Mais des caractères arbitraires ou une extension très longue peuvent casser les outils aval (ffmpeg, yt-dlp) ou le presign.

**Prompt de correction :**
> Dans `initiate_upload.go`, valide l'extension : garde seulement `[a-z0-9]{1,8}`, sinon utilise `bin`. Ou mieux, whitelist (`mp4, mov, mkv, webm, mp3, wav, m4a`) et renvoie 400 sinon, ce qui est cohérent avec les formats réellement traités. Ajoute un test pour `"a.mp4/../x"`, `"a.<script>"`, une extension de 200 caractères.

## C9. P3 : limites absentes sur les bodies JSON

- Fichiers : `internal/interfaces/http/handler/subtitlestyle_handler.go:41-53` (`Settings json.RawMessage` sans limite) ; `render_handler.go` (`ClipIDs`, voir C4) ; `timeline_handler.go` (corps libre).
- Vérifié : `json.RawMessage` est stocké tel quel en JSONB. Seule la limite globale de 10 Mo s'applique.
- Conséquence : un style avec un JSON de 9 Mo est accepté et stocké, et renvoyé à chaque liste.

**Prompt de correction :**
> Dans `subtitlestyle_handler.go`, contrôle la taille de `Settings` (ex. `len(body.Settings) <= 16*1024`) avant insertion et renvoie 400 sinon. Valide aussi que c'est un objet JSON (`json.Valid` + premier caractère `{`). Ajoute le test correspondant.

## C10. P3 : événements temps réel perdus sans resynchronisation

- Fichiers : `internal/application/realtime/publisher.go:72-80` (`ToUser`, et symétrique `ToMedia`).
- Vérifié : une erreur de publication Centrifugo est loguée puis ignorée (`return nil`). C'est un choix délibéré (commentaire « Best-effort »).
- Conséquence : si Centrifugo est indisponible un instant, le front reste sur un état périmé (statut, progression) jusqu'au rechargement. Aucun mécanisme de rattrapage n'est visible côté API (pas de `GET` de resynchro déclenché par le client).

**Prompt de correction :**
> Ce point est un choix de conception à documenter avant de coder. Ajoute dans `docs/realtime.md` une section « Pertes d'événements » : les événements sont best-effort, le front doit recharger l'état au reconnect Centrifugo (ou sur `history`). Si le front ne le fait pas, ouvre une tâche côté front. Côté API, ajoute un test qui vérifie que l'échec de publication ne fait pas échouer le handler domaine (comportement actuel).

## Vérifié OK (lecture de code)

- Téléchargement de rendu : le nom du fichier est dérivé d'un UUID (`render-<uuid>`), donc pas d'injection dans `Content-Disposition` (`internal/application/query/render/download.go:83-121`).
- Génération des clés S3 d'upload : la clé est construite côté serveur à partir de l'UUID du média ; le client ne choisit pas le chemin complet (`initiate_upload.go:78`).
- Clips d'un rendu batch : chaque clip est vérifié comme appartenant au média (`render/create.go:154`).
- Presign : la durée est bornée (1 h par défaut, `s3/multipart.go:45`).
- Webhook MinIO : comparaison en temps constant (`middleware/minio_webhook_middleware.go:33`).
- Parsing de la clé MinIO : vérifie la longueur et le préfixe avant d'accéder aux index (`minio_webhook_handler.go:100-110`).
- Consumer RabbitMQ : `Nack(false,false)` ne requeue pas en boucle infinie (`studio/topology/topology.go:141`).
- Transitions de statut média : `UpdateFromStatuses` fait un `UPDATE ... WHERE status IN (...)`, donc transition conditionnelle (`write/media_repository.go:38-50`). Le problème de C2 est sur les autres écritures.

## Ordre de traitement recommandé

1. **Immédiat** : C1 (isolation utilisateur) après confirmation du modèle mono ou multi-tenant.
2. **Cette semaine** : C2 (lost update), C3 (dedup).
3. **Ensuite** : C4 (batch), C5 (erreurs), C6 (recover), C7 (clé MinIO).
4. **Lot de nettoyage** : C8, C9, C10.
