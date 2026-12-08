package di

import (
	"fmt"

	detectioncmd "go-api/internal/application/command/detection"
	mediacmd "go-api/internal/application/command/media"
	rendercmd "go-api/internal/application/command/render"
	timelinecmd "go-api/internal/application/command/timeline"
	transcriptcmd "go-api/internal/application/command/transcript"
	"go-api/internal/application/event/dedup"
	mediaevent "go-api/internal/application/event/media"
	userevent "go-api/internal/application/event/user"
	"go-api/internal/application/registry"
	domainmedia "go-api/internal/domain/media"
	domainuser "go-api/internal/domain/user"
	"go-api/internal/infrastructure/centrifugo"
	appclock "go-api/internal/infrastructure/clock"
	"go-api/internal/infrastructure/config"
	"go-api/internal/infrastructure/messaging/rabbitmq"
	"go-api/internal/infrastructure/messaging/studiojobs"
	"go-api/internal/infrastructure/notification"
	"go-api/internal/infrastructure/persistence/outbox"
	"go-api/internal/infrastructure/persistence/processed"
	"go-api/internal/infrastructure/persistence/read"
	"go-api/internal/infrastructure/persistence/write"

	"gorm.io/gorm"
)

type Container struct {
	Relay            *outbox.Relay
	Consumer         *rabbitmq.Consumer
	ResultsConsumer  *studiojobs.ResultsConsumer
	ProgressConsumer *studiojobs.ProgressConsumer
	Conn             *rabbitmq.Connection
}

// NewContainer wires the dependencies. It fails instead of exiting so main
// decides how to report startup errors.
func NewContainer(db *gorm.DB, env *config.Config) (*Container, error) {
	topology := rabbitmq.DefaultTopology(
		env.RabbitMQExchange,
		env.RabbitMQQueue,
		env.RabbitMQRoutingKey,
		env.RabbitMQRetryTTLMS,
	)

	conn, err := rabbitmq.Connect(env.RabbitMQURL, topology)
	if err != nil {
		return nil, fmt.Errorf("connect to rabbitmq: %w", err)
	}

	publisher := rabbitmq.NewPublisher(conn, env.RabbitMQExchange)
	outboxRepo := outbox.NewRepository(db)
	relay := outbox.NewRelay(outboxRepo, publisher, env.OutboxPollInterval, 50)

	dedupRepo := processed.NewRepository(db)
	notifier := notification.NewLogNotifier()
	realtimePublisher := centrifugo.NewPublisher(centrifugo.Options{APIURL: env.CentrifugoURL, APIKey: env.CentrifugoAPIKey})
	publishUserRealtime := userevent.NewPublishRealtimeHandler(realtimePublisher)
	publishMediaRealtime := mediaevent.NewPublishRealtimeHandler(realtimePublisher)

	txManager := write.NewTxManager(db)
	mediaWriteRepo := write.NewMediaWriteRepository(db)
	detectionWriteRepo := write.NewDetectionWriteRepository(db)
	detectionReadRepo := read.NewDetectionReadRepository(db)
	transcriptWriteRepo := write.NewTranscriptWriteRepository(db)
	transcriptReadRepo := read.NewTranscriptReadRepository(db)
	timelineWriteRepo := write.NewTimelineWriteRepository(db)
	timelineReadRepo := read.NewTimelineReadRepository(db)
	sysClock := appclock.RealClock{}
	rebuildTimeline := timelinecmd.NewRebuildHandler(
		txManager,
		mediaWriteRepo,
		detectionReadRepo,
		transcriptReadRepo,
		timelineWriteRepo,
		timelineReadRepo,
		sysClock,
	)
	rebuildTimelineOnEvent := mediaevent.NewRebuildTimelineHandler(rebuildTimeline, realtimePublisher)

	jobPublisher, err := studiojobs.NewPublisher(env.RabbitMQURL)
	if err != nil {
		return nil, fmt.Errorf("create job publisher: %w", err)
	}

	reg := registry.New()

	reg.Register(domainuser.EventTypeUserCreated, dedup.With(
		dedupRepo, "user_created", userevent.NewUserCreatedHandler().Handle,
	))
	reg.Register(domainuser.EventTypeUserCreated, dedup.With(
		dedupRepo, "notify_user_on_created", userevent.NewNotifyUserOnCreatedHandler(notifier).Handle,
	))
	reg.Register(domainuser.EventTypeUserCreated, dedup.With(
		dedupRepo, "publish_user_created_realtime", publishUserRealtime.OnCreated,
	))
	reg.Register(domainuser.EventTypeUserUpdated, dedup.With(
		dedupRepo, "user_updated", userevent.NewUserUpdatedHandler().Handle,
	))
	reg.Register(domainuser.EventTypeUserUpdated, dedup.With(
		dedupRepo, "publish_user_updated_realtime", publishUserRealtime.OnUpdated,
	))
	reg.Register(domainuser.EventTypeUserDeleted, dedup.With(
		dedupRepo, "user_deleted", userevent.NewUserDeletedHandler().Handle,
	))
	reg.Register(domainuser.EventTypeUserDeleted, dedup.With(
		dedupRepo, "publish_user_deleted_realtime", publishUserRealtime.OnDeleted,
	))

	reg.Register(domainmedia.EventTypeMediaSourceReady, dedup.With(
		dedupRepo, "enqueue_probe_on_source_ready", mediaevent.NewEnqueueProbeHandler(jobPublisher).Handle,
	))
	reg.Register(domainmedia.EventTypeMediaSourceReady, dedup.With(
		dedupRepo, "publish_media_source_ready_realtime", publishMediaRealtime.OnSourceReady,
	))
	reg.Register(domainmedia.EventTypeMediaProbed, dedup.With(
		dedupRepo, "enqueue_audio_proxy_on_probed", mediaevent.NewEnqueueAfterProbedHandler(jobPublisher).Handle,
	))
	reg.Register(domainmedia.EventTypeMediaProbed, dedup.With(
		dedupRepo, "publish_media_probed_realtime", publishMediaRealtime.OnProbed,
	))
	reg.Register(domainmedia.EventTypeMediaAudioReady, dedup.With(
		dedupRepo,
		"enqueue_waveform_silence_on_audio_ready",
		mediaevent.NewEnqueueAfterAudioReadyHandler(jobPublisher, mediaWriteRepo, sysClock).Handle,
	))
	reg.Register(domainmedia.EventTypeMediaAudioReady, dedup.With(
		dedupRepo, "publish_media_audio_ready_realtime", publishMediaRealtime.OnAudioReady,
	))
	reg.Register(domainmedia.EventTypeMediaProxyReady, dedup.With(
		dedupRepo, "publish_media_proxy_ready_realtime", publishMediaRealtime.OnProxyReady,
	))
	reg.Register(domainmedia.EventTypeMediaWaveformReady, dedup.With(
		dedupRepo, "publish_media_waveform_ready_realtime", publishMediaRealtime.OnWaveformReady,
	))
	reg.Register(domainmedia.EventTypeMediaReady, dedup.With(
		dedupRepo, "publish_media_ready_realtime", publishMediaRealtime.OnReady,
	))
	reg.Register(domainmedia.EventTypeMediaDetectionsUpdated, dedup.With(
		dedupRepo, "publish_detections_updated_realtime", publishMediaRealtime.OnDetectionsUpdated,
	))
	reg.Register(domainmedia.EventTypeMediaDetectionsUpdated, dedup.With(
		dedupRepo,
		"rebuild_timeline_on_detections_updated",
		rebuildTimelineOnEvent.OnDetectionsUpdated,
	))
	reg.Register(domainmedia.EventTypeMediaTranscribed, dedup.With(
		dedupRepo, "publish_media_transcribed_realtime", publishMediaRealtime.OnTranscribed,
	))
	reg.Register(domainmedia.EventTypeMediaTranscribed, dedup.With(
		dedupRepo,
		"rebuild_timeline_on_transcribed",
		rebuildTimelineOnEvent.OnTranscribed,
	))
	reg.Register(domainmedia.EventTypeMediaTranscribed, dedup.With(
		dedupRepo,
		"enqueue_text_on_transcribed",
		mediaevent.NewEnqueueTextHandler(txManager, jobPublisher, mediaWriteRepo, outboxRepo, sysClock).Handle,
	))
	reg.Register(domainmedia.EventTypeMediaTranscribed, dedup.With(
		dedupRepo,
		"enqueue_llm_on_transcribed",
		mediaevent.NewEnqueueLLMHandler(jobPublisher, mediaWriteRepo, sysClock).Handle,
	))

	consumer := rabbitmq.NewConsumer(conn, reg, env.WorkerConcurrency, env.WorkerMaxRetries)

	markReady := mediacmd.NewMarkSourceReadyHandler(txManager, mediaWriteRepo, outboxRepo, sysClock)
	markFail := mediacmd.NewMarkFetchFailedHandler(mediaWriteRepo, sysClock)
	applyProbe := mediacmd.NewApplyProbeResultHandler(txManager, mediaWriteRepo, outboxRepo, sysClock)
	applyAudio := mediacmd.NewApplyAudioResultHandler(txManager, mediaWriteRepo, outboxRepo, sysClock)
	applyProxy := mediacmd.NewApplyProxyResultHandler(txManager, mediaWriteRepo, outboxRepo, sysClock)
	applyWave := mediacmd.NewApplyWaveformResultHandler(txManager, mediaWriteRepo, outboxRepo, sysClock)
	applySilence := mediacmd.NewApplySilenceResultHandler(txManager, mediaWriteRepo, detectionWriteRepo, outboxRepo, sysClock)
	applyTranscript := transcriptcmd.NewApplyResultHandler(txManager, mediaWriteRepo, transcriptWriteRepo, outboxRepo, sysClock)
	applyText := detectioncmd.NewApplyTextResultHandler(txManager, mediaWriteRepo, detectionWriteRepo, outboxRepo, sysClock)
	clipWriteRepo := write.NewClipWriteRepository(db)
	llmArtifactWriteRepo := write.NewLLMArtifactWriteRepository(db)
	applyLLM := detectioncmd.NewApplyLLMResultHandler(txManager, mediaWriteRepo, detectionWriteRepo, llmArtifactWriteRepo, clipWriteRepo, outboxRepo, sysClock)
	applyScenes := detectioncmd.NewApplyScenesResultHandler(txManager, mediaWriteRepo, detectionWriteRepo, outboxRepo, sysClock)
	renderWriteRepo := write.NewRenderWriteRepository(db)
	renderReadRepo := read.NewRenderReadRepository(db)
	outputPresetReadRepo := read.NewOutputPresetReadRepository(db)
	clipReadRepo := read.NewClipReadRepository(db)
	kickoffDeferred := rendercmd.NewKickoffDeferredHandler(
		renderWriteRepo,
		renderReadRepo,
		mediaWriteRepo,
		rendercmd.QueuedPlanDeps(
			timelineReadRepo,
			outputPresetReadRepo,
			mediaWriteRepo,
			clipReadRepo,
			nil,
			nil,
			"",
		),
		jobPublisher,
		sysClock,
	)
	applyReframe := mediacmd.NewApplyReframeResultHandler(txManager, mediaWriteRepo, kickoffDeferred, sysClock)
	applyRender := rendercmd.NewApplyResultHandler(renderWriteRepo, mediaWriteRepo, realtimePublisher, sysClock)
	resultsConsumer := studiojobs.NewResultsConsumer(
		env.RabbitMQURL, env.WorkerMaxRetries, mediaWriteRepo, markReady, markFail, applyProbe, applyAudio, applyProxy, applyWave, applySilence, applyTranscript, applyText, applyLLM, applyScenes, applyReframe, applyRender, sysClock,
	)
	progressConsumer := studiojobs.NewProgressConsumer(
		env.RabbitMQURL,
		renderWriteRepo,
		mediaWriteRepo,
		realtimePublisher,
		sysClock,
	)

	return &Container{
		Relay:            relay,
		Consumer:         consumer,
		ResultsConsumer:  resultsConsumer,
		ProgressConsumer: progressConsumer,
		Conn:             conn,
	}, nil
}
