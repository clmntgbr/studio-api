package config

import "testing"

func TestConfigValidateForAPI_Production(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name:    "development skips validation",
			cfg:     Config{Environment: "development", S3AccessKey: devS3AccessKey},
			wantErr: false,
		},
		{
			name: "production ok",
			cfg: Config{
				Environment:           "production",
				S3AccessKey:           "prod-key",
				S3SecretKey:           "prod-secret",
				MinioWebhookSecret:    "whsec-prod",
				CentrifugoAPIKey:      "api-prod",
				CentrifugoTokenSecret: "token-prod",
				ClerkWebhookSecret:    "whsec_clerk",
				ClerkSecretKey:        "sk_live",
			},
			wantErr: false,
		},
		{
			name: "production rejects dev s3 access key",
			cfg: Config{
				Environment:           "production",
				S3AccessKey:           devS3AccessKey,
				S3SecretKey:           "prod-secret",
				MinioWebhookSecret:    "whsec-prod",
				CentrifugoAPIKey:      "api-prod",
				CentrifugoTokenSecret: "token-prod",
				ClerkWebhookSecret:    "whsec_clerk",
				ClerkSecretKey:        "sk_live",
			},
			wantErr: true,
		},
		{
			name: "production rejects empty clerk secret",
			cfg: Config{
				Environment:           "production",
				S3AccessKey:           "prod-key",
				S3SecretKey:           "prod-secret",
				MinioWebhookSecret:    "whsec-prod",
				CentrifugoAPIKey:      "api-prod",
				CentrifugoTokenSecret: "token-prod",
				ClerkWebhookSecret:    "whsec_clerk",
				ClerkSecretKey:        "",
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.ValidateForAPI()
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestConfigValidateForWorker_Production(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{
			name:    "development skips validation",
			cfg:     Config{Environment: "dev", CentrifugoAPIKey: devCentrifugoAPIKey},
			wantErr: false,
		},
		{
			name:    "production rejects dev centrifugo key",
			cfg:     Config{Environment: "prod", CentrifugoAPIKey: devCentrifugoAPIKey},
			wantErr: true,
		},
		{
			name:    "production ok",
			cfg:     Config{Environment: "production", CentrifugoAPIKey: "live-key"},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.ValidateForWorker()
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
