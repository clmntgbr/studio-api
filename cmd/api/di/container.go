package di

import (
	"fmt"

	"go-api/internal/application/auth"
	clipcmd "go-api/internal/application/command/clip"
	mediacmd "go-api/internal/application/command/media"
	overridecmd "go-api/internal/application/command/override"
	rendercmd "go-api/internal/application/command/render"
	subtitlestylecmd "go-api/internal/application/command/subtitlestyle"
	timelinecmd "go-api/internal/application/command/timeline"
	usercmd "go-api/internal/application/command/user"
	clipquery "go-api/internal/application/query/clip"
	detectionquery "go-api/internal/application/query/detection"
	identityquery "go-api/internal/application/query/identity"
	llmartifactquery "go-api/internal/application/query/llmartifact"
	mediaquery "go-api/internal/application/query/media"
	outputpresetquery "go-api/internal/application/query/outputpreset"
	renderquery "go-api/internal/application/query/render"
	subtitlestylequery "go-api/internal/application/query/subtitlestyle"
	timelinequery "go-api/internal/application/query/timeline"
	transcriptquery "go-api/internal/application/query/transcript"
	userquery "go-api/internal/application/query/user"
	"go-api/internal/infrastructure/centrifugo"
	clerkinfra "go-api/internal/infrastructure/clerk"
	appclock "go-api/internal/infrastructure/clock"
	"go-api/internal/infrastructure/config"
	"go-api/internal/infrastructure/messaging/studiojobs"
	"go-api/internal/infrastructure/netguard"
	"go-api/internal/infrastructure/persistence/outbox"
	"go-api/internal/infrastructure/persistence/read"
	"go-api/internal/infrastructure/persistence/write"
	s3store "go-api/internal/infrastructure/storage/s3"
	httphandler "go-api/internal/transport/http/handler"
	"go-api/internal/transport/http/middleware"

	"gorm.io/gorm"
)

type Container struct {
	AuthenticateMiddleware *middleware.AuthenticateMiddleware
	UserWebhookMiddleware  *middleware.UserWebhookMiddleware
	UserWebhookHandler     *httphandler.UserWebhookHandler
	MinioWebhookMiddleware *middleware.MinioWebhookMiddleware
	MinioWebhookHandler    *httphandler.MinioWebhookHandler
	UserHandler            *httphandler.UserHandler
	RealtimeHandler        *httphandler.RealtimeHandler
	MediaHandler           *httphandler.MediaHandler
	PlaybackHandler        *httphandler.PlaybackHandler
	DetectionHandler       *httphandler.DetectionHandler
	OverrideHandler        *httphandler.OverrideHandler
	SubtitleStyleHandler   *httphandler.SubtitleStyleHandler
	TranscriptHandler      *httphandler.TranscriptHandler
	TimelineHandler        *httphandler.TimelineHandler
	OutputPresetHandler    *httphandler.OutputPresetHandler
	RenderHandler          *httphandler.RenderHandler
	ClipHandler            *httphandler.ClipHandler
	LLMArtifactHandler     *httphandler.LLMArtifactHandler
}

// NewContainer wires the dependencies. It fails instead of exiting so main
// decides how to report startup errors.
func NewContainer(db *gorm.DB, env *config.Config) (*Container, error) {
	jwksProvider, err := clerkinfra.NewJWKSProvider(env.ClerkFrontendAPI)
	if err != nil {
		return nil, fmt.Errorf("create JWKS provider: %w", err)
	}

	txManager := write.NewTxManager(db)
	userWriteRepo := write.NewUserWriteRepository(db)
	userReadRepo := read.NewUserReadRepository(db)
	outboxRepo := outbox.NewRepository(db)
	mediaWriteRepo := write.NewMediaWriteRepository(db)
	mediaReadRepo := read.NewMediaReadRepository(db)
	detectionWriteRepo := write.NewDetectionWriteRepository(db)
	detectionReadRepo := read.NewDetectionReadRepository(db)
	transcriptReadRepo := read.NewTranscriptReadRepository(db)
	timelineWriteRepo := write.NewTimelineWriteRepository(db)
	timelineReadRepo := read.NewTimelineReadRepository(db)
	subtitleStyleWriteRepo := write.NewSubtitleStyleWriteRepository(db)
	subtitleStyleReadRepo := read.NewSubtitleStyleReadRepository(db)

	storage, err := s3store.New(s3store.Config{
		Endpoint:  env.S3Endpoint,
		Region:    env.S3Region,
		AccessKey: env.S3AccessKey,
		SecretKey: env.S3SecretKey,
	})
	if err != nil {
		return nil, fmt.Errorf("create s3 client: %w", err)
	}

	jobPublisher, err := studiojobs.NewPublisher(env.RabbitMQURL)
	if err != nil {
		return nil, fmt.Errorf("create job publisher: %w", err)
	}

	sysClock := appclock.RealClock{}
	createUserHandler := usercmd.NewCreateUserHandler(txManager, userWriteRepo, outboxRepo, sysClock)
	updateUserHandler := usercmd.NewUpdateUserHandler(txManager, userWriteRepo, outboxRepo, sysClock)
	getUserByExternalIDHandler := usercmd.NewGetUserByExternalIDHandler(userWriteRepo)
	deleteUserByExternalIDHandler := usercmd.NewDeleteUserByExternalIDHandler(txManager, userWriteRepo, outboxRepo, sysClock)
	validateTokenHandler := auth.NewValidateTokenHandler(jwksProvider, userWriteRepo)
	fetchUserHandler := identityquery.NewFetchUserHandler(clerkinfra.NewUserGateway(env.ClerkSecretKey))
	getUserByIDHandler := userquery.NewGetUserByIDHandler(userReadRepo)

	initiateUploadHandler := mediacmd.NewInitiateUploadHandler(
		txManager, mediaWriteRepo, outboxRepo, storage, env.S3BucketMedia, env.S3PublicEndpoint, sysClock,
	)
	presignPartsHandler := mediacmd.NewPresignPartsHandler(mediaWriteRepo, storage, env.S3BucketMedia, env.S3PublicEndpoint)
	markSourceReadyHandler := mediacmd.NewMarkSourceReadyHandler(txManager, mediaWriteRepo, outboxRepo, sysClock)
	completeUploadHandler := mediacmd.NewCompleteUploadHandler(mediaWriteRepo, storage, env.S3BucketMedia, markSourceReadyHandler)
	fromURLHandler := mediacmd.NewFromURLHandler(txManager, mediaWriteRepo, outboxRepo, jobPublisher, netguard.NewValidator(), sysClock)
	deleteMediaHandler := mediacmd.NewDeleteMediaHandler(mediaWriteRepo)
	getMediaHandler := mediaquery.NewGetMediaHandler(mediaReadRepo)
	listMediaHandler := mediaquery.NewListMediaHandler(mediaReadRepo)
	updateConfigHandler := mediacmd.NewUpdateConfigurationHandler(mediaWriteRepo, sysClock)
	getConfigHandler := mediaquery.NewGetConfigurationHandler(mediaReadRepo)
	reanalyzeHandler := mediacmd.NewReanalyzeHandler(txManager, mediaWriteRepo, detectionWriteRepo, outboxRepo, jobPublisher, sysClock)
	listStepRunsHandler := mediaquery.NewListStepRunsHandler(mediaReadRepo)
	getPlaybackHandler := mediaquery.NewGetPlaybackHandler(mediaWriteRepo, storage, env.S3BucketMedia, env.S3PublicEndpoint)
	getStreamHandler := mediaquery.NewGetStreamHandler(mediaWriteRepo, storage, env.S3BucketMedia)
	listDetectionsHandler := detectionquery.NewListDetectionsHandler(detectionReadRepo)
	createOverrideHandler := overridecmd.NewCreateHandler(txManager, mediaWriteRepo, detectionWriteRepo, outboxRepo, sysClock)
	deleteOverrideHandler := overridecmd.NewDeleteHandler(txManager, mediaWriteRepo, detectionWriteRepo, detectionReadRepo, outboxRepo, sysClock)
	getTranscriptHandler := transcriptquery.NewGetTranscriptHandler(transcriptReadRepo)
	getTranscriptSRTHandler := transcriptquery.NewGetSRTHandler(transcriptReadRepo)

	previewTimeline := timelinecmd.NewPreviewHandler(mediaWriteRepo, mediaReadRepo, detectionReadRepo, transcriptReadRepo, sysClock)
	validateTimeline := timelinecmd.NewValidateHandler(timelineWriteRepo, timelineReadRepo, mediaWriteRepo, sysClock)
	getTimeline := timelinequery.NewGetTimelineHandler(timelineReadRepo, mediaWriteRepo)
	listTimelineVersions := timelinequery.NewListVersionsHandler(timelineReadRepo, mediaWriteRepo)
	getSubtitles := timelinequery.NewGetSubtitlesHandler(timelineReadRepo, subtitleStyleWriteRepo, transcriptReadRepo, mediaWriteRepo)
	getExport := timelinequery.NewGetExportHandler(timelineReadRepo, mediaWriteRepo)

	createSubtitleStyle := subtitlestylecmd.NewCreateHandler(subtitleStyleWriteRepo, sysClock)
	updateSubtitleStyle := subtitlestylecmd.NewUpdateHandler(subtitleStyleWriteRepo)
	deleteSubtitleStyle := subtitlestylecmd.NewDeleteHandler(subtitleStyleWriteRepo)
	getSubtitleStyle := subtitlestylequery.NewGetHandler(subtitleStyleReadRepo)
	listSubtitleStyles := subtitlestylequery.NewListHandler(subtitleStyleReadRepo)

	outputPresetReadRepo := read.NewOutputPresetReadRepository(db)
	renderWriteRepo := write.NewRenderWriteRepository(db)
	renderReadRepo := read.NewRenderReadRepository(db)
	listOutputPresets := outputpresetquery.NewListHandler(outputPresetReadRepo)
	clipWriteRepo := write.NewClipWriteRepository(db)
	clipReadRepo := read.NewClipReadRepository(db)
	createRender := rendercmd.NewCreateHandler(
		renderWriteRepo,
		timelineReadRepo,
		outputPresetReadRepo,
		mediaWriteRepo,
		clipReadRepo,
		jobPublisher,
		storage,
		getSubtitles,
		env.S3BucketRenders,
		sysClock,
	)
	createRenderBatch := rendercmd.NewCreateBatchHandler(createRender)
	cancelRender := rendercmd.NewCancelHandler(renderWriteRepo, renderReadRepo, mediaWriteRepo, sysClock)
	getRender := renderquery.NewGetHandler(renderReadRepo, mediaWriteRepo)
	listRenders := renderquery.NewListHandler(renderReadRepo, mediaWriteRepo)
	downloadRender := renderquery.NewDownloadHandler(renderReadRepo, mediaWriteRepo, storage, env.S3BucketRenders)

	llmArtifactReadRepo := read.NewLLMArtifactReadRepository(db)
	listClips := clipquery.NewListHandler(clipReadRepo, mediaWriteRepo)
	getClip := clipquery.NewGetHandler(clipReadRepo, mediaWriteRepo)
	createClip := clipcmd.NewCreateHandler(clipWriteRepo, mediaWriteRepo, sysClock)
	updateClip := clipcmd.NewUpdateHandler(clipWriteRepo, clipReadRepo, mediaWriteRepo)
	analyzeClips := clipcmd.NewAnalyzeHandler(mediaWriteRepo, jobPublisher, sysClock)
	listLLMArtifacts := llmartifactquery.NewListHandler(llmArtifactReadRepo, mediaWriteRepo)

	userWebhookMiddleware, err := middleware.NewUserWebhookMiddleware(env.ClerkWebhookSecret)
	if err != nil {
		return nil, fmt.Errorf("invalid CLERK_WEBHOOK_SECRET: %w", err)
	}

	return &Container{
		AuthenticateMiddleware: middleware.NewAuthenticateMiddleware(
			validateTokenHandler,
			fetchUserHandler,
			createUserHandler,
			getUserByExternalIDHandler,
		),
		UserWebhookMiddleware: userWebhookMiddleware,
		UserWebhookHandler: httphandler.NewUserWebhookHandler(
			getUserByExternalIDHandler,
			createUserHandler,
			updateUserHandler,
			deleteUserByExternalIDHandler,
		),
		MinioWebhookMiddleware: middleware.NewMinioWebhookMiddleware(env.MinioWebhookSecret),
		MinioWebhookHandler:    httphandler.NewMinioWebhookHandler(markSourceReadyHandler, env.S3BucketMedia),
		UserHandler:            httphandler.NewUserHandler(getUserByIDHandler),
		RealtimeHandler:        httphandler.NewRealtimeHandler(centrifugo.NewConnectionInfoCreator(centrifugoOptions(env), mediaReadRepo)),
		MediaHandler: httphandler.NewMediaHandler(
			initiateUploadHandler,
			presignPartsHandler,
			completeUploadHandler,
			fromURLHandler,
			deleteMediaHandler,
			getMediaHandler,
			listMediaHandler,
			updateConfigHandler,
			getConfigHandler,
			reanalyzeHandler,
			listStepRunsHandler,
		),
		PlaybackHandler:  httphandler.NewPlaybackHandler(getPlaybackHandler, getStreamHandler),
		DetectionHandler: httphandler.NewDetectionHandler(listDetectionsHandler),
		OverrideHandler:  httphandler.NewOverrideHandler(createOverrideHandler, deleteOverrideHandler, detectionReadRepo),
		SubtitleStyleHandler: httphandler.NewSubtitleStyleHandler(
			createSubtitleStyle,
			updateSubtitleStyle,
			deleteSubtitleStyle,
			getSubtitleStyle,
			listSubtitleStyles,
		),
		TranscriptHandler: httphandler.NewTranscriptHandler(getTranscriptHandler, getTranscriptSRTHandler),
		TimelineHandler: httphandler.NewTimelineHandler(
			previewTimeline,
			validateTimeline,
			getTimeline,
			listTimelineVersions,
			getSubtitles,
			getExport,
		),
		OutputPresetHandler: httphandler.NewOutputPresetHandler(listOutputPresets),
		RenderHandler: httphandler.NewRenderHandler(
			createRender,
			createRenderBatch,
			cancelRender,
			getRender,
			listRenders,
			downloadRender,
		),
		LLMArtifactHandler: httphandler.NewLLMArtifactHandler(listLLMArtifacts),
		ClipHandler: httphandler.NewClipHandler(
			listClips,
			createClip,
			updateClip,
			analyzeClips,
			getClip,
			createRender,
		),
	}, nil
}

func centrifugoOptions(env *config.Config) centrifugo.Options {
	return centrifugo.Options{
		APIURL:      env.CentrifugoURL,
		APIKey:      env.CentrifugoAPIKey,
		TokenSecret: env.CentrifugoTokenSecret,
		PublicWSURL: env.CentrifugoPublicWSURL,
	}
}
