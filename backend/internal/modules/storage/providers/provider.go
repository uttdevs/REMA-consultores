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

// DownloadOptions describe los encabezados de respuesta que deben firmarse
// para una descarga administrativa, sin cambiar la configuración del bucket.
type DownloadOptions struct {
	FileName    string
	ContentType string
}

// DownloadProvider permite solicitar una URL firmada como descarga adjunta.
// Se mantiene separado de StorageProvider para no romper proveedores externos.
type DownloadProvider interface {
	GenerateDownloadURLWithOptions(ctx context.Context, key string, ttl time.Duration, options DownloadOptions) (string, error)
}
