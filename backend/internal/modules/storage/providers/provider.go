// Package providers define contratos independientes de Cloudflare para proveedores de objetos.
package providers

import (
	"context"
	"time"

	"rema-backend/internal/modules/storage/domain"
)

// StorageProvider abstracta las operaciones necesarias de cualquier almacenamiento compatible con objetos.
type StorageProvider interface {
	GenerateUploadURL(ctx context.Context, key, contentType string, ttl time.Duration) (string, error)
	GenerateDownloadURL(ctx context.Context, key string, ttl time.Duration) (string, error)
	GetObjectMetadata(ctx context.Context, key string) (domain.ObjectMetadata, error)
	ObjectExists(ctx context.Context, key string) (bool, error)
	DeleteObject(ctx context.Context, key string) error
}
