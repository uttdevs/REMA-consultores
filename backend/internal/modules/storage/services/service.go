// Package services contiene la logica de aplicacion del almacenamiento privado.
package services

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"rema-backend/internal/auth"
	"rema-backend/internal/modules/storage/config"
	"rema-backend/internal/modules/storage/domain"
	"rema-backend/internal/modules/storage/providers"
	"rema-backend/internal/modules/storage/repositories"
)

var (
	// ErrValidation indica datos enviados por el usuario invalidos.
	ErrValidation = errors.New("validacion")
	// ErrNotFound indica una carpeta o archivo inexistente.
	ErrNotFound = errors.New("no encontrado")
	// ErrForbidden indica que el recurso no pertenece al usuario autorizado.
	ErrForbidden = errors.New("prohibido")
	// ErrConflict indica que una operacion contradice el estado actual.
	ErrConflict = errors.New("conflicto")
	// ErrFolderNotEmpty indica que una carpeta conserva archivos o subcarpetas.
	ErrFolderNotEmpty = errors.New("carpeta no vacia")
	// ErrProvider indica un fallo comunicandose con el proveedor de objetos.
	ErrProvider = errors.New("proveedor")
)

// Service coordina repositorio y proveedor sin conocer detalles de Cloudflare.
type Service struct {
	repo     repositories.StorageRepository
	provider providers.StorageProvider
	config   config.Config
}

// New crea un servicio con sus dependencias inyectadas.
func New(repo repositories.StorageRepository, provider providers.StorageProvider, cfg config.Config) *Service {
	return &Service{repo: repo, provider: provider, config: cfg}
}

// CreateFolder valida y crea una carpeta debajo de un padre existente.
func (s *Service) CreateFolder(ctx context.Context, usuarioID, rol, nombre string, parentID *string) (*domain.Carpeta, error) {
	if !validStorageRole(rol) {
		return nil, ErrForbidden
	}
	nombre = strings.TrimSpace(nombre)
	if err := validateName(nombre, 255); err != nil {
		return nil, ErrValidation
	}
	if parentID != nil {
		parent, err := s.repo.GetFolder(ctx, *parentID)
		if err != nil {
			return nil, err
		}
		if parent == nil || !canAccessOwner(rol, usuarioID, parent.SubidoPor) {
			return nil, ErrNotFound
		}
	}
	folder := &domain.Carpeta{
		ID: uuid.NewString(), Nombre: nombre, Tipo: "carpeta",
		CarpetaPadreID: parentID, SubidoPor: usuarioID, CreadoEn: time.Now(),
	}
	if err := s.repo.CreateFolder(ctx, folder); err != nil {
		return nil, err
	}
	return folder, nil
}

// ListContent consulta el contenido de raiz o de una carpeta existente.
func (s *Service) ListContent(ctx context.Context, usuarioID, rol, folderID string) ([]domain.Carpeta, []domain.Archivo, error) {
	if !validStorageRole(rol) {
		return nil, nil, ErrForbidden
	}
	var parent *string
	if folderID != "raiz" {
		folder, err := s.repo.GetFolder(ctx, folderID)
		if err != nil {
			return nil, nil, err
		}
		if folder == nil || !canAccessOwner(rol, usuarioID, folder.SubidoPor) {
			return nil, nil, ErrNotFound
		}
		parent = &folderID
	}
	return s.repo.ListContent(ctx, parent, ownerFilter(rol, usuarioID))
}

// ListAvailableFiles permite al panel seleccionar archivos existentes en R2.
func (s *Service) ListAvailableFiles(ctx context.Context) ([]domain.Archivo, error) {
	return s.repo.ListAvailableFiles(ctx)
}

// PublicDownloadURL genera acceso temporal después de que el módulo de artículos
// haya comprobado que el archivo pertenece a un artículo publicado.
func (s *Service) PublicDownloadURL(ctx context.Context, fileID string) (string, error) {
	file, err := s.repo.GetFile(ctx, fileID)
	if err != nil {
		return "", err
	}
	if file == nil || file.Estado != "disponible" || file.EliminacionEstado == "pendiente" {
		return "", ErrNotFound
	}
	url, err := s.provider.GenerateDownloadURL(ctx, file.StorageKey, s.config.DownloadTTL)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrProvider, err)
	}
	return url, nil
}

// RequestUpload registra el archivo pendiente y genera una URL PUT temporal.
func (s *Service) RequestUpload(ctx context.Context, usuarioID, rol, nombre string, parentID *string, contentType string, size int64) (*domain.ArchivoInterno, string, error) {
	if !validStorageRole(rol) {
		return nil, "", ErrForbidden
	}
	nombre = strings.TrimSpace(nombre)
	if err := validateName(nombre, 255); err != nil {
		return nil, "", ErrValidation
	}
	if size < 0 || size > s.config.MaxFileBytes {
		return nil, "", ErrValidation
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType == "" {
		return nil, "", ErrValidation
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if !s.allowedMIME(mediaType) {
		return nil, "", ErrValidation
	}
	if parentID != nil {
		parent, err := s.repo.GetFolder(ctx, *parentID)
		if err != nil {
			return nil, "", err
		}
		if parent == nil || !canAccessOwner(rol, usuarioID, parent.SubidoPor) {
			return nil, "", ErrNotFound
		}
	}
	fileID := uuid.NewString()
	objectPrefix := strings.TrimSpace(s.config.ObjectKeyPrefix)
	if objectPrefix == "" {
		objectPrefix = "private"
	}
	key := objectPrefix + "/" + usuarioID + "/" + fileID
	file := &domain.ArchivoInterno{
		Archivo: domain.Archivo{
			ID: fileID, Nombre: nombre, Tipo: "archivo", CarpetaPadreID: parentID,
			TamanoBytes: &size, MIMEType: &mediaType, SubidoPor: usuarioID, CreadoEn: time.Now(),
		},
		StorageKey: key, Estado: "pendiente", Proveedor: "cloudflare_r2",
	}
	if err := s.repo.CreateFile(ctx, file); err != nil {
		return nil, "", err
	}
	url, err := s.provider.GenerateUploadURL(ctx, key, mediaType, s.config.UploadTTL)
	if err != nil {
		if cleanupErr := s.repo.DeletePendingFile(ctx, file.ID); cleanupErr != nil {
			return nil, "", fmt.Errorf("%w: no se pudo limpiar el registro pendiente tras fallar la firma: %v", ErrProvider, cleanupErr)
		}
		return nil, "", fmt.Errorf("%w: %w", ErrProvider, err)
	}
	return file, url, nil
}

// ConfirmUpload comprueba HEAD y solo marca disponible si el tamaño y MIME coinciden.
func (s *Service) ConfirmUpload(ctx context.Context, usuarioID, rol, fileID string) (*domain.ArchivoInterno, error) {
	if !validStorageRole(rol) {
		return nil, ErrForbidden
	}
	file, err := s.repo.GetFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, ErrNotFound
	}
	if file.SubidoPor != usuarioID {
		return nil, ErrForbidden
	}
	if file.Estado == "disponible" {
		return file, nil
	}
	if file.Estado == "eliminado" {
		return nil, ErrConflict
	}
	meta, err := s.provider.GetObjectMetadata(ctx, file.StorageKey)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrProvider, err)
	}
	if !meta.Exists {
		return nil, ErrNotFound
	}
	if file.TamanoBytes != nil && meta.Size != *file.TamanoBytes {
		return nil, ErrConflict
	}
	if file.MIMEType != nil {
		headMediaType := strings.TrimSpace(meta.ContentType)
		if parsed, _, err := mime.ParseMediaType(headMediaType); err == nil {
			headMediaType = parsed
		}
		if !strings.EqualFold(headMediaType, *file.MIMEType) {
			return nil, ErrConflict
		}
	}
	if err := s.repo.ConfirmFileUpload(ctx, usuarioID, file.ID, time.Now()); err != nil {
		if errors.Is(err, repositories.ErrFileNotPending) {
			return nil, ErrConflict
		}
		return nil, err
	}
	file.Estado = "disponible"
	return file, nil
}

// DownloadURL genera una GET firmada solo para archivos disponibles.
func (s *Service) DownloadURL(ctx context.Context, usuarioID, rol, fileID string) (string, error) {
	file, err := s.repo.GetFile(ctx, fileID)
	if err != nil {
		return "", err
	}
	if file == nil {
		return "", ErrNotFound
	}
	if !canAccessOwner(rol, usuarioID, file.SubidoPor) {
		return "", ErrForbidden
	}
	if file.Estado != "disponible" || file.EliminacionEstado == "pendiente" {
		return "", ErrConflict
	}
	options := providers.DownloadOptions{FileName: file.Nombre}
	if file.MIMEType != nil {
		options.ContentType = *file.MIMEType
	}
	url := ""
	if downloadable, ok := s.provider.(providers.DownloadProvider); ok {
		url, err = downloadable.GenerateDownloadURLWithOptions(ctx, file.StorageKey, s.config.DownloadTTL, options)
	} else {
		url, err = s.provider.GenerateDownloadURL(ctx, file.StorageKey, s.config.DownloadTTL)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrProvider, err)
	}
	if err := s.repo.RegisterActivity(ctx, usuarioID, "descarga", file.ID, file.Nombre, time.Now()); err != nil {
		return "", err
	}
	return url, nil
}

// UpdateFile renombra y/o mueve un archivo sin tocar su storage_key.
func (s *Service) UpdateFile(ctx context.Context, usuarioID, rol, fileID string, name *string, parentID *string, moveToRoot bool) (*domain.ArchivoInterno, error) {
	file, err := s.repo.GetFile(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, ErrNotFound
	}
	if !canAccessOwner(rol, usuarioID, file.SubidoPor) {
		return nil, ErrForbidden
	}
	if file.Estado != "disponible" || file.EliminacionEstado == "pendiente" {
		return nil, ErrConflict
	}
	if name != nil {
		clean := strings.TrimSpace(*name)
		if err := validateName(clean, 255); err != nil {
			return nil, ErrValidation
		}
		name = &clean
	}
	if moveToRoot {
		parentID = nil
	} else if parentID != nil {
		folder, err := s.repo.GetFolder(ctx, *parentID)
		if err != nil {
			return nil, err
		}
		if folder == nil || !canAccessOwner(rol, usuarioID, folder.SubidoPor) {
			return nil, ErrNotFound
		}
	}
	return s.repo.UpdateFile(ctx, fileID, name, parentID, moveToRoot)
}

// DeleteFile elimina primero el objeto y despues marca el registro como eliminado.
func (s *Service) DeleteFile(ctx context.Context, usuarioID, rol, fileID string) error {
	file, err := s.repo.GetFile(ctx, fileID)
	if err != nil {
		return err
	}
	if file == nil {
		return nil
	}
	if !canAccessOwner(rol, usuarioID, file.SubidoPor) {
		return ErrForbidden
	}
	if file.Estado == "eliminado" {
		return nil
	}
	if file.Estado != "disponible" {
		return ErrConflict
	}
	return s.deleteObjectAndRecord(ctx, usuarioID, file)
}

// CancelUpload cancela la subida y conserva un tombstone hasta que expire la URL prefirmada.
func (s *Service) CancelUpload(ctx context.Context, usuarioID, rol, fileID string) error {
	file, err := s.repo.GetFile(ctx, fileID)
	if err != nil {
		return err
	}
	if file == nil {
		return nil
	}
	if !canAccessOwner(rol, usuarioID, file.SubidoPor) {
		return ErrForbidden
	}
	if file.Estado == "eliminado" && file.EliminacionEstado == "pendiente" {
		return nil
	}
	if file.Estado != "pendiente" {
		return ErrConflict
	}
	if err := s.repo.BeginPendingUploadCancellation(ctx, usuarioID, file.ID, time.Now()); err != nil {
		if errors.Is(err, repositories.ErrFileNotPending) {
			return ErrConflict
		}
		return err
	}
	if err := s.provider.DeleteObject(ctx, file.StorageKey); err != nil {
		diagnostic := safeDeletionDiagnostic(err)
		if statusErr := s.repo.MarkPendingUploadCancellationError(ctx, file.ID, diagnostic, time.Now()); statusErr != nil {
			return fmt.Errorf("%w: %w; no se pudo registrar el fallo de limpieza: %v", ErrProvider, err, statusErr)
		}
		return fmt.Errorf("%w: %w", ErrProvider, err)
	}
	return nil
}

// CleanupExpiredPendingUploads elimina subidas pendientes expiradas y reintenta cancelaciones.
func (s *Service) CleanupExpiredPendingUploads(ctx context.Context) error {
	if s.config.UploadTTL <= 0 {
		return fmt.Errorf("duracion de URL de subida invalida")
	}
	now := time.Now()
	cutoff := now.Add(-(s.config.UploadTTL + time.Minute))
	retryCutoff := now.Add(-5 * time.Minute)
	files, err := s.repo.ListExpiredPendingUploadCleanup(ctx, cutoff, retryCutoff)
	if err != nil {
		return err
	}
	var cleanupErrors []error
	for _, file := range files {
		if file.Estado == "pendiente" {
			if err := s.repo.BeginPendingUploadCancellation(ctx, file.SubidoPor, file.ID, now); err != nil {
				if errors.Is(err, repositories.ErrFileNotPending) {
					continue
				}
				cleanupErrors = append(cleanupErrors, fmt.Errorf("registro de cancelación de %s: %w", file.ID, err))
				continue
			}
		}
		if err := s.provider.DeleteObject(ctx, file.StorageKey); err != nil {
			diagnostic := safeDeletionDiagnostic(err)
			if statusErr := s.repo.MarkPendingUploadCancellationError(ctx, file.ID, diagnostic, time.Now()); statusErr != nil {
				cleanupErrors = append(cleanupErrors, fmt.Errorf("limpieza de %s: %w; no se pudo guardar el error: %v", file.ID, err, statusErr))
			} else {
				cleanupErrors = append(cleanupErrors, fmt.Errorf("limpieza de %s: %w", file.ID, err))
			}
			continue
		}
		finalCleanupAt := file.CreadoEn.Add(s.config.UploadTTL + time.Minute + time.Hour)
		if now.Before(finalCleanupAt) {
			if err := s.repo.MarkPendingUploadCancellationAttempt(ctx, file.ID, now); err != nil {
				cleanupErrors = append(cleanupErrors, fmt.Errorf("registro de limpieza de %s: %w", file.ID, err))
			}
			continue
		}
		if err := s.repo.CompletePendingUploadCancellation(ctx, file.ID); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("finalizacion de limpieza de %s: %w", file.ID, err))
		}
	}
	return errors.Join(cleanupErrors...)
}

// DeleteFolder elimina una carpeta vacia o, con recursivo=true, todos sus objetos y subcarpetas.
func (s *Service) DeleteFolder(ctx context.Context, usuarioID, rol, folderID string, recursive bool) error {
	folder, err := s.repo.GetFolder(ctx, folderID)
	if err != nil {
		return err
	}
	if folder == nil {
		return nil
	}
	if !canAccessOwner(rol, usuarioID, folder.SubidoPor) {
		return ErrForbidden
	}
	if !recursive {
		childrenFolders, childrenFiles, err := s.repo.ListContent(ctx, &folderID, ownerFilter(rol, usuarioID))
		if err != nil {
			return err
		}
		if len(childrenFolders) > 0 || len(childrenFiles) > 0 {
			return ErrFolderNotEmpty
		}
		if err := s.repo.DeleteFolder(ctx, folderID, false); err != nil {
			if errors.Is(err, repositories.ErrFolderNotEmpty) {
				return ErrFolderNotEmpty
			}
			return err
		}
		return nil
	}
	descendants, err := s.repo.ListFolderDescendants(ctx, folderID)
	if err != nil {
		return err
	}
	folders := append([]domain.Carpeta{*folder}, descendants...)
	if rol == auth.RolEmpleado {
		for _, child := range descendants {
			if child.SubidoPor != usuarioID {
				return ErrForbidden
			}
		}
	}
	for i := range folders {
		files, err := s.repo.ListFilesInFolder(ctx, &folders[i].ID)
		if err != nil {
			return err
		}
		for _, file := range files {
			if !canAccessOwner(rol, usuarioID, file.SubidoPor) {
				return ErrForbidden
			}
			if file.Estado != "disponible" {
				return ErrConflict
			}
		}
	}
	for i := len(folders) - 1; i >= 0; i-- {
		var parent *string
		parent = &folders[i].ID
		files, err := s.repo.ListFilesInFolder(ctx, parent)
		if err != nil {
			return err
		}
		for _, file := range files {
			if !canAccessOwner(rol, usuarioID, file.SubidoPor) {
				return ErrForbidden
			}
			if err := s.deleteObjectAndRecord(ctx, usuarioID, &file); err != nil {
				return err
			}
		}
	}
	for i := len(folders) - 1; i >= 0; i-- {
		if err := s.repo.DeleteFolder(ctx, folders[i].ID, true); err != nil {
			if errors.Is(err, repositories.ErrFolderNotEmpty) {
				return ErrFolderNotEmpty
			}
			return err
		}
	}
	return nil
}

func (s *Service) deleteObjectAndRecord(ctx context.Context, usuarioID string, file *domain.ArchivoInterno) error {
	if err := s.repo.BeginFileDeletion(ctx, file.ID); err != nil {
		return err
	}
	if err := s.provider.DeleteObject(ctx, file.StorageKey); err != nil {
		diagnostic := safeDeletionDiagnostic(err)
		if statusErr := s.repo.MarkFileDeletionError(ctx, file.ID, diagnostic); statusErr != nil {
			return fmt.Errorf("%w: %w; no se pudo registrar el estado de eliminación: %v", ErrProvider, err, statusErr)
		}
		return fmt.Errorf("%w: %w", ErrProvider, err)
	}
	if err := s.repo.CompleteFileDeletion(ctx, usuarioID, file.ID, time.Now()); err != nil {
		if errors.Is(err, repositories.ErrFileNotDeletable) {
			return ErrConflict
		}
		return err
	}
	return nil
}

func safeDeletionDiagnostic(err error) string {
	diagnostic := "provider_error"
	var safeDiagnostic interface{ SafeDiagnostic() string }
	if errors.As(err, &safeDiagnostic) {
		diagnostic = safeDiagnostic.SafeDiagnostic()
	}
	return diagnostic
}

func validStorageRole(rol string) bool {
	return rol == auth.RolAdmin || rol == auth.RolEditor || rol == auth.RolEmpleado
}

func canAccessOwner(rol, usuarioID, ownerID string) bool {
	switch rol {
	case auth.RolAdmin, auth.RolEditor:
		return true
	case auth.RolEmpleado:
		return usuarioID == ownerID
	default:
		return false
	}
}

func ownerFilter(rol, usuarioID string) *string {
	if rol == auth.RolEmpleado {
		return &usuarioID
	}
	return nil
}

// ListActivity devuelve actividad paginada para administradores.
func (s *Service) ListActivity(ctx context.Context, usuarioID, tipo string, page int) ([]domain.Actividad, int64, int, error) {
	if usuarioID != "" {
		// La validacion de UUID se realiza aqui para evitar filtros malformados.
		if _, err := uuid.Parse(usuarioID); err != nil {
			return nil, 0, page, ErrValidation
		}
	}
	if tipo != "" && tipo != "subida" && tipo != "descarga" && tipo != "eliminacion" {
		return nil, 0, page, ErrValidation
	}
	if page < 1 {
		page = 1
	}
	items, total, err := s.repo.ListActivity(ctx, usuarioID, tipo, page, 50)
	return items, total, page, err
}

func (s *Service) allowedMIME(mediaType string) bool {
	for _, allowed := range s.config.AllowedMIME {
		if allowed == mediaType || strings.HasSuffix(allowed, "/*") && strings.HasPrefix(mediaType, strings.TrimSuffix(allowed, "*")) {
			return true
		}
	}
	return false
}

func validateName(name string, max int) error {
	if name == "" || utf8.RuneCountInString(name) > max {
		return ErrValidation
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '/' || r == '\\' || r == 0 {
			return ErrValidation
		}
	}
	if name == "." || name == ".." {
		return ErrValidation
	}
	return nil
}
