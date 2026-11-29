// Package repositories separa la persistencia MySQL de la logica de almacenamiento.
package repositories

import (
	"context"
	"time"

	"rema-backend/internal/modules/storage/domain"
)

// StorageRepository define las operaciones persistentes necesarias por el servicio.
type StorageRepository interface {
	CreateTables(ctx context.Context) error
	CreateFolder(ctx context.Context, folder *domain.Carpeta) error
	GetFolder(ctx context.Context, id string) (*domain.Carpeta, error)
	ListContent(ctx context.Context, folderID *string) ([]domain.Carpeta, []domain.Archivo, error)
	ListAvailableFiles(ctx context.Context) ([]domain.Archivo, error)
	CreateFile(ctx context.Context, file *domain.ArchivoInterno) error
	GetFile(ctx context.Context, id string) (*domain.ArchivoInterno, error)
	MarkFileAvailable(ctx context.Context, id string) error
	UpdateFile(ctx context.Context, id string, name *string, folderID *string, moveToRoot bool) (*domain.ArchivoInterno, error)
	SoftDeleteFile(ctx context.Context, id string) error
	ListFilesInFolder(ctx context.Context, folderID *string) ([]domain.ArchivoInterno, error)
	ListFolderDescendants(ctx context.Context, rootID string) ([]domain.Carpeta, error)
	DeleteFolder(ctx context.Context, id string, recursive bool) error
	RegisterActivity(ctx context.Context, usuarioID, accion, archivoID string, fecha time.Time) error
	ListActivity(ctx context.Context, usuarioID, tipo string, page, limit int) ([]domain.Actividad, int64, error)
}
