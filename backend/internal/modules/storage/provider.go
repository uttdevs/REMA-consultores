// Package storage conecta la configuración con el proveedor de almacenamiento activo.
package storage

import (
	"fmt"

	"rema-backend/internal/modules/storage/config"
	"rema-backend/internal/modules/storage/providers"
	"rema-backend/internal/modules/storage/providers/cloudflare_r2"
)

// NewProvider crea el proveedor configurado sin acoplar los servicios a Cloudflare.
func NewProvider(cfg config.Config) (providers.StorageProvider, error) {
	if cfg.Provider != "cloudflare_r2" {
		return nil, fmt.Errorf("proveedor de almacenamiento no soportado: %s", cfg.Provider)
	}
	return cloudflare_r2.New(
		cfg.AccountID,
		cfg.AccessKeyID,
		cfg.SecretAccessKey,
		cfg.Endpoint,
		cfg.Region,
		cfg.BucketName,
	)
}
