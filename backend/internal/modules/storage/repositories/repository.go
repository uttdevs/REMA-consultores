// Package repositories separa la persistencia MySQL de la logica de almacenamiento.
package repositories

import (
	"context"
	"errors"
	"time"

	"rema-backend/internal/modules/storage/domain"
)

var (
	ErrFolderNotEmpty   = errors.New("carpeta no vacia")
	ErrFileNotPending   = errors.New("archivo no pendiente")
	ErrFileNotDeletable = errors.New("archivo no eliminable")
)

// StorageRepository define las operaciones persistentes necesarias por el servicio.
type StorageRepository interface {
	CreateTables(ctx context.Context) error
	CreateFolder(ctx context.Context, folder *domain.Carpeta) error
	GetFolder(ctx context.Context, id string) (*domain.Carpeta, error)
	ListContent(ctx context.Context, folderID, ownerID *string) ([]domain.Carpeta, []domain.Archivo, error)
	ListAvailableFiles(ctx context.Context) ([]domain.Archivo, error)
	CreateFile(ctx context.Context, file *domain.ArchivoInterno) error
	DeletePendingFile(ctx context.Context, id string) error
	BeginPendingUploadCancellation(ctx context.Context, usuarioID, id string, fecha time.Time) error
	ListExpiredPendingUploadCleanup(ctx context.Context, cutoff, retryCutoff time.Time) ([]domain.ArchivoInterno, error)
	MarkPendingUploadCancellationError(ctx context.Context, id, diagnostic string, attemptedAt time.Time) error
	MarkPendingUploadCancellationAttempt(ctx context.Context, id string, attemptedAt time.Time) error
	CompletePendingUploadCancellation(ctx context.Context, id string) error
	GetFile(ctx context.Context, id string) (*domain.ArchivoInterno, error)
	ConfirmFileUpload(ctx context.Context, usuarioID, id string, fecha time.Time) error
	BeginFileDeletion(ctx context.Context, id string) error
	MarkFileDeletionError(ctx context.Context, id, diagnostic string) error
	CompleteFileDeletion(ctx context.Context, usuarioID, id string, fecha time.Time) error
	UpdateFile(ctx context.Context, id string, name *string, folderID *string, moveToRoot bool) (*domain.ArchivoInterno, error)
	ListFilesInFolder(ctx context.Context, folderID *string) ([]domain.ArchivoInterno, error)
	ListFolderDescendants(ctx context.Context, rootID string) ([]domain.Carpeta, error)
	DeleteFolder(ctx context.Context, id string, recursive bool) error
	RegisterActivity(ctx context.Context, usuarioID, accion, archivoID, archivoNombre string, fecha time.Time) error
	ListActivity(ctx context.Context, usuarioID, tipo string, page, limit int) ([]domain.Actividad, int64, error)
}
