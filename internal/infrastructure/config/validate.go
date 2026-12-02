package config

import (
	"fmt"
	"strings"
)

const (
	devS3AccessKey           = "devuser"
	devS3SecretKey           = "devpassword"
	devMinioWebhookSecret    = "dev-minio-webhook-secret"
	devCentrifugoAPIKey      = "dev-centrifugo-api-key"
	devCentrifugoTokenSecret = "dev-centrifugo-token-secret"
)

func (c *Config) ValidateForAPI() error {
	if !IsProduction(c.Environment) {
		return nil
	}
	var problems []string
	requireProductionSecret(&problems, "S3AccessKey", c.S3AccessKey, devS3AccessKey)
	requireProductionSecret(&problems, "S3SecretKey", c.S3SecretKey, devS3SecretKey)
	requireProductionSecret(&problems, "MinioWebhookSecret", c.MinioWebhookSecret, devMinioWebhookSecret)
	requireProductionSecret(&problems, "CentrifugoAPIKey", c.CentrifugoAPIKey, devCentrifugoAPIKey)
	requireProductionSecret(&problems, "CentrifugoTokenSecret", c.CentrifugoTokenSecret, devCentrifugoTokenSecret)
	requireProductionSecret(&problems, "ClerkWebhookSecret", c.ClerkWebhookSecret)
	requireProductionSecret(&problems, "ClerkSecretKey", c.ClerkSecretKey)
	if len(problems) > 0 {
		return fmt.Errorf("invalid production configuration: %s", strings.Join(problems, "; "))
	}
	return nil
}

func (c *Config) ValidateForWorker() error {
	if !IsProduction(c.Environment) {
		return nil
	}
	var problems []string
	requireProductionSecret(&problems, "CentrifugoAPIKey", c.CentrifugoAPIKey, devCentrifugoAPIKey)
	if len(problems) > 0 {
		return fmt.Errorf("invalid production configuration: %s", strings.Join(problems, "; "))
	}
	return nil
}

func requireProductionSecret(problems *[]string, name, value string, forbiddenDev ...string) {
	if value == "" {
		*problems = append(*problems, name+" must be set in production")
		return
	}
	for _, dev := range forbiddenDev {
		if value == dev {
			*problems = append(*problems, name+" must not use a development default in production")
			return
		}
	}
}
