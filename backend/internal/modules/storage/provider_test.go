package storage

import (
	"testing"
	"time"

	"rema-backend/internal/modules/storage/config"
	"rema-backend/internal/modules/storage/providers/cloudflare_r2"
)

func TestNewProviderInitializesCloudflareR2WithoutConnecting(t *testing.T) {
	provider, err := NewProvider(config.Config{
		Provider:        "cloudflare_r2",
		AccountID:       "0123456789abcdef0123456789abcdef",
		AccessKeyID:     "EXAMPLEACCESSKEY",
		SecretAccessKey: "example-secret-value",
		BucketName:      "rema-private",
		Region:          "auto",
		UploadTTL:       15 * time.Minute,
		DownloadTTL:     15 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := provider.(*cloudflare_r2.Provider); !ok {
		t.Fatalf("tipo de proveedor inesperado: %T", provider)
	}
}
