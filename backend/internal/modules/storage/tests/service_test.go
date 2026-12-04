package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"rema-backend/internal/auth"
	"rema-backend/internal/modules/storage/config"
	"rema-backend/internal/modules/storage/domain"
	"rema-backend/internal/modules/storage/repositories"
	"rema-backend/internal/modules/storage/services"
)

type mockProvider struct {
	uploadURL   string
	downloadURL string
	meta        domain.ObjectMetadata
	deleted     []string
	providerErr error
}

func (m *mockProvider) GenerateUploadURL(context.Context, string, string, time.Duration) (string, error) {
	if m.providerErr != nil {
		return "", m.providerErr
	}
	return m.uploadURL, nil
}
func (m *mockProvider) GenerateDownloadURL(context.Context, string, time.Duration) (string, error) {
	if m.providerErr != nil {
		return "", m.providerErr
	}
	return m.downloadURL, nil
}
func (m *mockProvider) GetObjectMetadata(context.Context, string) (domain.ObjectMetadata, error) {
	if m.providerErr != nil {
		return domain.ObjectMetadata{}, m.providerErr
	}
	return m.meta, nil
}
func (m *mockProvider) ObjectExists(context.Context, string) (bool, error) {
	return m.meta.Exists, m.providerErr
}
func (m *mockProvider) DeleteObject(_ context.Context, key string) error {
	if m.providerErr != nil {
		return m.providerErr
	}
	m.deleted = append(m.deleted, key)
	return nil
}

type mockRepo struct {
	folders           map[string]*domain.Carpeta
	files             map[string]*domain.ArchivoInterno
	activity          []domain.Actividad
	dbErr             error
	confirmErr        error
	deleteBeginErr    error
	deleteMarkErr     error
	deleteCompleteErr error
	cancelBeginErr    error
	cancelMarkErr     error
	cancelCompleteErr error
}

func (m *mockRepo) CreateTables(context.Context) error { return m.dbErr }
func (m *mockRepo) CreateFolder(_ context.Context, f *domain.Carpeta) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	m.folders[f.ID] = f
	return nil
}
func (m *mockRepo) GetFolder(_ context.Context, id string) (*domain.Carpeta, error) {
	if m.dbErr != nil {
		return nil, m.dbErr
	}
	return m.folders[id], nil
}
func (m *mockRepo) ListContent(_ context.Context, parent, ownerID *string) ([]domain.Carpeta, []domain.Archivo, error) {
	folders := make([]domain.Carpeta, 0)
	files := make([]domain.Archivo, 0)
	for _, f := range m.folders {
		if sameParent(f.CarpetaPadreID, parent) && (ownerID == nil || f.SubidoPor == *ownerID) {
			folders = append(folders, *f)
		}
	}
	for _, f := range m.files {
		if f.Estado == "disponible" && f.EliminacionEstado != "pendiente" && sameParent(f.CarpetaPadreID, parent) && (ownerID == nil || f.SubidoPor == *ownerID) {
			files = append(files, f.Archivo)
		}
	}
	return folders, files, m.dbErr
}

func (m *mockRepo) ListAvailableFiles(_ context.Context) ([]domain.Archivo, error) {
	files := make([]domain.Archivo, 0)
	for _, file := range m.files {
		if file.Estado == "disponible" && file.EliminacionEstado != "pendiente" {
			files = append(files, file.Archivo)
		}
	}
	return files, m.dbErr
}

func sameParent(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
func (m *mockRepo) CreateFile(_ context.Context, f *domain.ArchivoInterno) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	m.files[f.ID] = f
	return nil
}
func (m *mockRepo) DeletePendingFile(_ context.Context, id string) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	if file := m.files[id]; file != nil && file.Estado == "pendiente" {
		delete(m.files, id)
	}
	return nil
}
func (m *mockRepo) BeginPendingUploadCancellation(_ context.Context, user, id string, fecha time.Time) error {
	if m.cancelBeginErr != nil {
		return m.cancelBeginErr
	}
	file := m.files[id]
	if file == nil {
		return nil
	}
	if file.SubidoPor != user {
		return repositories.ErrFileNotPending
	}
	if file.Estado == "eliminado" && file.EliminacionEstado == "pendiente" {
		return nil
	}
	if file.Estado != "pendiente" {
		return repositories.ErrFileNotPending
	}
	file.Estado = "eliminado"
	file.EliminacionEstado = "pendiente"
	file.EliminadoEn = &fecha
	return nil
}
func (m *mockRepo) ListExpiredPendingUploadCleanup(_ context.Context, cutoff, retryCutoff time.Time) ([]domain.ArchivoInterno, error) {
	files := make([]domain.ArchivoInterno, 0)
	for _, file := range m.files {
		retryDue := file.EliminadoEn == nil || !file.EliminadoEn.After(retryCutoff)
		expiredPending := file.Estado == "pendiente" && !file.CreadoEn.After(cutoff)
		pendingCancellation := file.Estado == "eliminado" && file.EliminacionEstado == "pendiente" && !file.CreadoEn.After(cutoff) && retryDue
		if expiredPending || pendingCancellation {
			files = append(files, *file)
		}
	}
	return files, m.dbErr
}
func (m *mockRepo) MarkPendingUploadCancellationError(_ context.Context, id, _ string, attemptedAt time.Time) error {
	if m.cancelMarkErr != nil {
		return m.cancelMarkErr
	}
	if file := m.files[id]; file != nil {
		file.EliminadoEn = &attemptedAt
	}
	return nil
}
func (m *mockRepo) MarkPendingUploadCancellationAttempt(_ context.Context, id string, attemptedAt time.Time) error {
	if file := m.files[id]; file != nil {
		file.EliminadoEn = &attemptedAt
	}
	return nil
}
func (m *mockRepo) CompletePendingUploadCancellation(_ context.Context, id string) error {
	if m.cancelCompleteErr != nil {
		return m.cancelCompleteErr
	}
	if file := m.files[id]; file != nil && file.Estado == "eliminado" && file.EliminacionEstado == "pendiente" {
		delete(m.files, id)
	}
	return nil
}
func (m *mockRepo) GetFile(_ context.Context, id string) (*domain.ArchivoInterno, error) {
	if m.dbErr != nil {
		return nil, m.dbErr
	}
	return m.files[id], nil
}
func (m *mockRepo) ConfirmFileUpload(_ context.Context, user, id string, fecha time.Time) error {
	if m.confirmErr != nil {
		return m.confirmErr
	}
	file := m.files[id]
	if file == nil || file.SubidoPor != user {
		return repositories.ErrFileNotPending
	}
	if file.Estado == "disponible" {
		return nil
	}
	if file.Estado != "pendiente" {
		return repositories.ErrFileNotPending
	}
	file.Estado = "disponible"
	m.activity = append(m.activity, domain.Actividad{UsuarioID: user, Accion: "subida", ArchivoID: id, ArchivoNombre: file.Nombre, Fecha: fecha})
	return nil
}
func (m *mockRepo) UpdateFile(_ context.Context, id string, name *string, folder *string, root bool) (*domain.ArchivoInterno, error) {
	f := m.files[id]
	if name != nil {
		f.Nombre = *name
	}
	if root {
		f.CarpetaPadreID = nil
	} else if folder != nil {
		f.CarpetaPadreID = folder
	}
	return f, m.dbErr
}
func (m *mockRepo) BeginFileDeletion(_ context.Context, id string) error {
	if m.deleteBeginErr != nil {
		return m.deleteBeginErr
	}
	m.files[id].EliminacionEstado = "pendiente"
	return nil
}
func (m *mockRepo) MarkFileDeletionError(_ context.Context, id, diagnostic string) error {
	if m.deleteMarkErr != nil {
		return m.deleteMarkErr
	}
	m.files[id].EliminacionEstado = "fallido"
	return nil
}
func (m *mockRepo) CompleteFileDeletion(_ context.Context, user, id string, fecha time.Time) error {
	if m.deleteCompleteErr != nil {
		return m.deleteCompleteErr
	}
	file := m.files[id]
	if file == nil {
		return repositories.ErrFileNotDeletable
	}
	if file.Estado == "eliminado" {
		return nil
	}
	if file.Estado != "disponible" || file.EliminacionEstado != "pendiente" {
		return repositories.ErrFileNotDeletable
	}
	file.Estado = "eliminado"
	file.EliminacionEstado = "completado"
	m.activity = append(m.activity, domain.Actividad{UsuarioID: user, Accion: "eliminacion", ArchivoID: id, ArchivoNombre: file.Nombre, Fecha: fecha})
	return nil
}
func (m *mockRepo) ListFilesInFolder(_ context.Context, parent *string) ([]domain.ArchivoInterno, error) {
	files := make([]domain.ArchivoInterno, 0)
	for _, f := range m.files {
		if f.Estado != "eliminado" && sameParent(f.CarpetaPadreID, parent) {
			files = append(files, *f)
		}
	}
	return files, m.dbErr
}
func (m *mockRepo) ListFolderDescendants(_ context.Context, root string) ([]domain.Carpeta, error) {
	result := make([]domain.Carpeta, 0)
	queue := []string{root}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, folder := range m.folders {
			if folder.CarpetaPadreID != nil && *folder.CarpetaPadreID == parent {
				result = append(result, *folder)
				queue = append(queue, folder.ID)
			}
		}
	}
	return result, m.dbErr
}
func (m *mockRepo) DeleteFolder(_ context.Context, id string, _ bool) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	for _, file := range m.files {
		if file.CarpetaPadreID != nil && *file.CarpetaPadreID == id {
			if file.Estado != "eliminado" {
				return repositories.ErrFolderNotEmpty
			}
			file.CarpetaPadreID = nil
		}
	}
	for _, folder := range m.folders {
		if folder.CarpetaPadreID != nil && *folder.CarpetaPadreID == id {
			return repositories.ErrFolderNotEmpty
		}
	}
	delete(m.folders, id)
	return nil
}
func (m *mockRepo) RegisterActivity(_ context.Context, user, action, file, fileName string, fecha time.Time) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	m.activity = append(m.activity, domain.Actividad{UsuarioID: user, Accion: action, ArchivoID: file, ArchivoNombre: fileName, Fecha: fecha})
	return nil
}
func (m *mockRepo) ListActivity(_ context.Context, user, tipo string, page, limit int) ([]domain.Actividad, int64, error) {
	if m.dbErr != nil {
		return nil, 0, m.dbErr
	}
	result := make([]domain.Actividad, 0)
	for _, a := range m.activity {
		if (user == "" || a.UsuarioID == user) && (tipo == "" || a.Accion == tipo) {
			result = append(result, a)
		}
	}
	return result, int64(len(result)), nil
}

func newTestService(repo *mockRepo, provider *mockProvider) *services.Service {
	cfg := config.Config{UploadTTL: time.Minute, DownloadTTL: time.Minute, MaxFileBytes: 1024,
		AllowedMIME: []string{"application/pdf"}}
	return services.New(repo, provider, cfg)
}

func TestCreateAndRequestUpload(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{uploadURL: "https://signed.invalid/put", meta: domain.ObjectMetadata{Exists: true, Size: 100, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)

	folder, err := service.CreateFolder(context.Background(), "u1", auth.RolAdmin, "Contratos", nil)
	if err != nil {
		t.Fatal(err)
	}
	file, url, err := service.RequestUpload(context.Background(), "u1", auth.RolAdmin, "contrato.pdf", &folder.ID, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://signed.invalid/put" || file.Estado != "pendiente" {
		t.Fatalf("respuesta de subida inesperada")
	}
}

func TestRequestUploadUsesConfiguredObjectPrefix(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{uploadURL: "https://signed.invalid/put"}
	cfg := config.Config{
		UploadTTL:       time.Minute,
		MaxFileBytes:    1024,
		AllowedMIME:     []string{"application/pdf"},
		ObjectKeyPrefix: "rema-integration/run-123/api",
	}
	service := services.New(repo, provider, cfg)

	file, _, err := service.RequestUpload(context.Background(), "u1", auth.RolAdmin, "test.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	wantPrefix := "rema-integration/run-123/api/u1/" + file.ID
	if file.StorageKey != wantPrefix {
		t.Fatalf("storage key %q does not use configured integration prefix", file.StorageKey)
	}
}

func TestConfirmAndDownload(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{downloadURL: "https://signed.invalid/get", meta: domain.ObjectMetadata{Exists: true, Size: 100, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)
	file, _, err := service.RequestUpload(context.Background(), "u1", auth.RolAdmin, "a.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmUpload(context.Background(), "u1", auth.RolAdmin, file.ID); err != nil {
		t.Fatal(err)
	}
	url, err := service.DownloadURL(context.Background(), "u1", auth.RolAdmin, file.ID)
	if err != nil || url != provider.downloadURL {
		t.Fatalf("descarga fallida: %v", err)
	}
	if len(repo.activity) != 2 {
		t.Fatalf("se esperaban actividades de subida y descarga")
	}
	if repo.activity[0].ArchivoNombre != "a.pdf" || repo.activity[1].ArchivoNombre != "a.pdf" {
		t.Fatalf("las actividades deben guardar el nombre del archivo en el momento del evento")
	}
}

func TestConfirmUploadLeavesFilePendingWhenAtomicPersistenceFails(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{meta: domain.ObjectMetadata{Exists: true, Size: 100, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)
	file, _, err := service.RequestUpload(context.Background(), "u1", auth.RolAdmin, "a.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}

	repo.confirmErr = errors.New("database transaction failed")
	if _, err := service.ConfirmUpload(context.Background(), "u1", auth.RolAdmin, file.ID); err == nil {
		t.Fatal("se esperaba el fallo de persistencia")
	}
	if file.Estado != "pendiente" || len(repo.activity) != 0 {
		t.Fatal("la confirmacion parcial no debe marcar el archivo ni registrar actividad")
	}

	repo.confirmErr = nil
	if _, err := service.ConfirmUpload(context.Background(), "u1", auth.RolAdmin, file.ID); err != nil {
		t.Fatal(err)
	}
	if file.Estado != "disponible" || len(repo.activity) != 1 {
		t.Fatal("la confirmacion reintentada no persistio ambos cambios")
	}
}

func TestRejectWrongSizeAndPendingDownload(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{meta: domain.ObjectMetadata{Exists: true, Size: 99, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)
	file, _, err := service.RequestUpload(context.Background(), "u1", auth.RolAdmin, "a.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmUpload(context.Background(), "u1", auth.RolAdmin, file.ID); !errors.Is(err, services.ErrConflict) {
		t.Fatalf("esperado conflicto por tamano")
	}
	if _, err := service.DownloadURL(context.Background(), "u1", auth.RolAdmin, file.ID); !errors.Is(err, services.ErrConflict) {
		t.Fatalf("descarga pendiente debio rechazarse")
	}
}

func TestRenameMoveAndDelete(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{meta: domain.ObjectMetadata{Exists: true, Size: 100, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)
	folder, _ := service.CreateFolder(context.Background(), "u1", auth.RolAdmin, "Destino", nil)
	file, _, _ := service.RequestUpload(context.Background(), "u1", auth.RolAdmin, "a.pdf", nil, "application/pdf", 100)
	if _, err := service.ConfirmUpload(context.Background(), "u1", auth.RolAdmin, file.ID); err != nil {
		t.Fatal(err)
	}
	name := "nuevo.pdf"
	updated, err := service.UpdateFile(context.Background(), "u1", auth.RolAdmin, file.ID, &name, &folder.ID, false)
	if err != nil || updated.Nombre != name || updated.CarpetaPadreID == nil {
		t.Fatalf("renombrado/movimiento fallido")
	}
	if err := service.DeleteFile(context.Background(), "u1", auth.RolAdmin, file.ID); err != nil {
		t.Fatal(err)
	}
	if file.Estado != "eliminado" {
		t.Fatal("archivo no fue marcado eliminado")
	}
}

func TestEmployeeScopeAndEditorSharedAccess(t *testing.T) {
	ownFolder := &domain.Carpeta{ID: "own-folder", Nombre: "Propia", SubidoPor: "employee-1"}
	otherFolder := &domain.Carpeta{ID: "other-folder", Nombre: "Ajena", SubidoPor: "employee-2"}
	ownFile := &domain.ArchivoInterno{
		Archivo:    domain.Archivo{ID: "own-file", Nombre: "propio.pdf", SubidoPor: "employee-1"},
		StorageKey: "private/employee-1/own-file", Estado: "disponible",
	}
	otherFile := &domain.ArchivoInterno{
		Archivo:    domain.Archivo{ID: "other-file", Nombre: "ajeno.pdf", SubidoPor: "employee-2"},
		StorageKey: "private/employee-2/other-file", Estado: "disponible",
	}
	repo := &mockRepo{
		folders: map[string]*domain.Carpeta{ownFolder.ID: ownFolder, otherFolder.ID: otherFolder},
		files:   map[string]*domain.ArchivoInterno{ownFile.ID: ownFile, otherFile.ID: otherFile},
	}
	provider := &mockProvider{downloadURL: "https://signed.invalid/get"}
	service := newTestService(repo, provider)

	folders, files, err := service.ListContent(context.Background(), "employee-1", auth.RolEmpleado, "raiz")
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) != 1 || folders[0].ID != ownFolder.ID || len(files) != 1 || files[0].ID != ownFile.ID {
		t.Fatal("el empleado debe ver solo sus carpetas y documentos")
	}
	if _, _, err := service.ListContent(context.Background(), "employee-1", auth.RolEmpleado, otherFolder.ID); !errors.Is(err, services.ErrNotFound) {
		t.Fatal("un empleado no debe poder consultar la carpeta de otro usuario")
	}
	if _, err := service.DownloadURL(context.Background(), "employee-1", auth.RolEmpleado, otherFile.ID); !errors.Is(err, services.ErrForbidden) {
		t.Fatal("un empleado no debe descargar documentos ajenos")
	}
	if _, err := service.UpdateFile(context.Background(), "employee-1", auth.RolEmpleado, otherFile.ID, nil, nil, false); !errors.Is(err, services.ErrForbidden) {
		t.Fatal("un empleado no debe modificar documentos ajenos")
	}
	if err := service.DeleteFile(context.Background(), "employee-1", auth.RolEmpleado, otherFile.ID); !errors.Is(err, services.ErrForbidden) {
		t.Fatal("un empleado no debe eliminar documentos ajenos")
	}
	if len(provider.deleted) != 0 {
		t.Fatal("un recurso ajeno no debe llegar al proveedor")
	}

	folders, files, err = service.ListContent(context.Background(), "editor-1", auth.RolEditor, "raiz")
	if err != nil || len(folders) != 2 || len(files) != 2 {
		t.Fatal("el editor debe ver los documentos compartidos")
	}
	name := "editado.pdf"
	if _, err := service.UpdateFile(context.Background(), "editor-1", auth.RolEditor, otherFile.ID, &name, nil, false); err != nil {
		t.Fatal("el editor debe poder modificar documentos compartidos")
	}
	if err := service.DeleteFile(context.Background(), "editor-1", auth.RolEditor, otherFile.ID); err != nil {
		t.Fatal("el editor debe poder eliminar documentos compartidos")
	}
}

func TestEmployeeCannotRecursivelyDeleteMixedOwnershipFolder(t *testing.T) {
	folder := &domain.Carpeta{ID: "employee-folder", Nombre: "Mi carpeta", SubidoPor: "employee-1"}
	foreignFile := &domain.ArchivoInterno{
		Archivo:    domain.Archivo{ID: "foreign-file", Nombre: "ajeno.pdf", CarpetaPadreID: &folder.ID, SubidoPor: "employee-2"},
		StorageKey: "private/employee-2/foreign-file", Estado: "disponible",
	}
	repo := &mockRepo{
		folders: map[string]*domain.Carpeta{folder.ID: folder},
		files:   map[string]*domain.ArchivoInterno{foreignFile.ID: foreignFile},
	}
	provider := &mockProvider{}
	service := newTestService(repo, provider)

	if err := service.DeleteFolder(context.Background(), "employee-1", auth.RolEmpleado, folder.ID, true); !errors.Is(err, services.ErrForbidden) {
		t.Fatal("la eliminación recursiva debe rechazarse si contiene documentos ajenos")
	}
	if len(provider.deleted) != 0 || foreignFile.Estado != "disponible" {
		t.Fatal("la comprobación de permisos debe ocurrir antes de eliminar objetos")
	}
}

func TestEmployeeCanRecursivelyDeleteOwnFolder(t *testing.T) {
	root := &domain.Carpeta{ID: "root", Nombre: "Propia", SubidoPor: "employee-1"}
	child := &domain.Carpeta{ID: "child", Nombre: "Hija", CarpetaPadreID: &root.ID, SubidoPor: "employee-1"}
	file := &domain.ArchivoInterno{
		Archivo:    domain.Archivo{ID: "own-file", Nombre: "propio.pdf", CarpetaPadreID: &child.ID, SubidoPor: "employee-1"},
		StorageKey: "private/employee-1/own-file", Estado: "disponible",
	}
	repo := &mockRepo{
		folders: map[string]*domain.Carpeta{root.ID: root, child.ID: child},
		files:   map[string]*domain.ArchivoInterno{file.ID: file},
	}
	provider := &mockProvider{}
	service := newTestService(repo, provider)

	if err := service.DeleteFolder(context.Background(), "employee-1", auth.RolEmpleado, root.ID, true); err != nil {
		t.Fatal(err)
	}
	if len(provider.deleted) != 1 || file.Estado != "eliminado" || len(repo.folders) != 0 {
		t.Fatal("el empleado debe poder eliminar su carpeta y contenido de forma recursiva")
	}
}

func TestRecursiveDeletePrevalidatesPendingFiles(t *testing.T) {
	root := &domain.Carpeta{ID: "root", Nombre: "Propia", SubidoPor: "employee-1"}
	child := &domain.Carpeta{ID: "child", Nombre: "Hija", CarpetaPadreID: &root.ID, SubidoPor: "employee-1"}
	available := &domain.ArchivoInterno{
		Archivo:    domain.Archivo{ID: "available", Nombre: "listo.pdf", CarpetaPadreID: &child.ID, SubidoPor: "employee-1"},
		StorageKey: "private/employee-1/available", Estado: "disponible",
	}
	pending := &domain.ArchivoInterno{
		Archivo:    domain.Archivo{ID: "pending", Nombre: "pendiente.pdf", CarpetaPadreID: &root.ID, SubidoPor: "employee-1"},
		StorageKey: "private/employee-1/pending", Estado: "pendiente",
	}
	repo := &mockRepo{
		folders: map[string]*domain.Carpeta{root.ID: root, child.ID: child},
		files:   map[string]*domain.ArchivoInterno{available.ID: available, pending.ID: pending},
	}
	provider := &mockProvider{}
	service := newTestService(repo, provider)

	if err := service.DeleteFolder(context.Background(), "employee-1", auth.RolEmpleado, root.ID, true); !errors.Is(err, services.ErrConflict) {
		t.Fatal("una subida pendiente debe bloquear la eliminación recursiva")
	}
	if len(provider.deleted) != 0 || available.Estado != "disponible" || len(repo.folders) != 2 {
		t.Fatal("la prevalidación debe evitar eliminaciones parciales")
	}
}

func TestDeleteFileRecordsRecoverableStateAndRetriesFinalization(t *testing.T) {
	file := &domain.ArchivoInterno{
		Archivo:    domain.Archivo{ID: "file-1", Nombre: "a.pdf", SubidoPor: "u1"},
		StorageKey: "private/u1/file-1", Estado: "disponible",
	}
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{file.ID: file}}
	provider := &mockProvider{providerErr: errors.New("R2 unavailable")}
	service := newTestService(repo, provider)

	if err := service.DeleteFile(context.Background(), "u1", auth.RolEmpleado, file.ID); !errors.Is(err, services.ErrProvider) {
		t.Fatal("se esperaba reportar el error de R2")
	}
	if file.Estado != "disponible" || file.EliminacionEstado != "fallido" {
		t.Fatal("un fallo de R2 debe conservar el archivo y registrar estado recuperable")
	}

	provider.providerErr = nil
	repo.deleteCompleteErr = errors.New("MySQL unavailable")
	if err := service.DeleteFile(context.Background(), "u1", auth.RolEmpleado, file.ID); err == nil {
		t.Fatal("se esperaba el fallo de finalización SQL")
	}
	if file.Estado != "disponible" || file.EliminacionEstado != "pendiente" || len(repo.activity) != 0 {
		t.Fatal("si R2 ya se modificó pero falla MySQL, el registro debe quedar pendiente y reintentable")
	}

	repo.deleteCompleteErr = nil
	if err := service.DeleteFile(context.Background(), "u1", auth.RolEmpleado, file.ID); err != nil {
		t.Fatal(err)
	}
	if file.Estado != "eliminado" || file.EliminacionEstado != "completado" || len(repo.activity) != 1 {
		t.Fatal("el reintento debe finalizar el registro y crear una sola actividad")
	}
}

func TestCancelUploadRetainsTombstoneUntilSignedURLExpires(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{}
	service := newTestService(repo, provider)
	file, _, err := service.RequestUpload(context.Background(), "owner", auth.RolEmpleado, "a.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.CancelUpload(context.Background(), "other", auth.RolEmpleado, file.ID); !errors.Is(err, services.ErrForbidden) {
		t.Fatal("un usuario distinto no debe cancelar la subida")
	}
	if err := service.CancelUpload(context.Background(), "owner", auth.RolEmpleado, file.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.CancelUpload(context.Background(), "owner", auth.RolEmpleado, file.ID); err != nil {
		t.Fatal("la cancelación repetida debe ser idempotente")
	}
	if file.Estado != "eliminado" || file.EliminacionEstado != "pendiente" {
		t.Fatal("la cancelación debe conservar un tombstone mientras la URL siga vigente")
	}
	if len(provider.deleted) != 1 || provider.deleted[0] != file.StorageKey {
		t.Fatal("la cancelación debe intentar borrar de inmediato el objeto temporal")
	}
	if _, err := service.ConfirmUpload(context.Background(), "owner", auth.RolEmpleado, file.ID); !errors.Is(err, services.ErrConflict) {
		t.Fatal("un intento cancelado no debe poder confirmarse")
	}
	if err := service.CleanupExpiredPendingUploads(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, exists := repo.files[file.ID]; !exists || len(provider.deleted) != 1 {
		t.Fatal("la limpieza final no debe ejecutarse antes de expirar la URL")
	}

	file.CreadoEn = time.Now().Add(-30 * time.Minute)
	file.EliminadoEn = &file.CreadoEn
	if err := service.CleanupExpiredPendingUploads(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, exists := repo.files[file.ID]; !exists || len(provider.deleted) != 2 {
		t.Fatal("la limpieza debe conservar el tombstone durante el periodo de estabilidad")
	}

	file.CreadoEn = time.Now().Add(-2 * time.Hour)
	file.EliminadoEn = &file.CreadoEn
	if err := service.CleanupExpiredPendingUploads(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, exists := repo.files[file.ID]; exists || len(provider.deleted) != 3 {
		t.Fatal("la limpieza final debe borrar el objeto y retirar el tombstone tras expirar la URL")
	}
}

func TestExpiredUploadAfterActivityWriteFailureIsReconciled(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{meta: domain.ObjectMetadata{Exists: true, Size: 100, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)
	file, _, err := service.RequestUpload(context.Background(), "owner", auth.RolEmpleado, "audit-failure.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}

	repo.confirmErr = errors.New("activity insert failed")
	if _, err := service.ConfirmUpload(context.Background(), "owner", auth.RolEmpleado, file.ID); err == nil {
		t.Fatal("confirmation must report the activity persistence failure")
	}
	if file.Estado != "pendiente" || len(repo.activity) != 0 {
		t.Fatal("a failed activity transaction must leave the upload pending and unrecorded")
	}

	existingFile := &domain.ArchivoInterno{
		Archivo:    domain.Archivo{ID: "existing-file", Nombre: "existing.pdf", SubidoPor: "owner"},
		StorageKey: "private/owner/existing-file", Estado: "disponible",
	}
	repo.files[existingFile.ID] = existingFile
	file.CreadoEn = time.Now().Add(-48 * time.Hour)
	repo.confirmErr = nil

	if err := service.CleanupExpiredPendingUploads(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, exists := repo.files[file.ID]; exists {
		t.Fatal("the expired, unconfirmed upload should be removed after object cleanup")
	}
	if repo.files[existingFile.ID] == nil || repo.files[existingFile.ID].Estado != "disponible" {
		t.Fatal("cleanup must not remove an existing available document")
	}
	if len(provider.deleted) != 1 || provider.deleted[0] != file.StorageKey {
		t.Fatalf("cleanup deleted unexpected objects: %v", provider.deleted)
	}
	if len(repo.activity) != 0 {
		t.Fatal("a failed confirmation must not create activity")
	}
}

func TestCanceledUploadCleanupRetriesProviderFailures(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	providerFailure := errors.New("R2 unavailable")
	provider := &mockProvider{}
	service := newTestService(repo, provider)
	file, _, err := service.RequestUpload(context.Background(), "owner", auth.RolEmpleado, "a.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	provider.providerErr = providerFailure
	if err := service.CancelUpload(context.Background(), "owner", auth.RolEmpleado, file.ID); !errors.Is(err, services.ErrProvider) {
		t.Fatal("se debe notificar el fallo inicial de limpieza")
	}
	if file.Estado != "eliminado" || file.EliminacionEstado != "pendiente" {
		t.Fatal("el fallo de R2 no debe borrar el tombstone de cancelación")
	}

	file.CreadoEn = time.Now().Add(-2 * time.Hour)
	file.EliminadoEn = &file.CreadoEn
	if err := service.CleanupExpiredPendingUploads(context.Background()); !errors.Is(err, providerFailure) {
		t.Fatal("la limpieza periódica debe reportar el fallo del proveedor")
	}
	if _, exists := repo.files[file.ID]; !exists {
		t.Fatal("un fallo de limpieza no debe retirar el tombstone")
	}

	provider.providerErr = nil
	file.EliminadoEn = &file.CreadoEn
	if err := service.CleanupExpiredPendingUploads(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, exists := repo.files[file.ID]; exists || len(provider.deleted) != 1 {
		t.Fatal("la limpieza periódica debe reintentar y cerrar el tombstone")
	}
}

func TestFolderNonRecursiveAndRecursiveDelete(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{meta: domain.ObjectMetadata{Exists: true, Size: 100, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)
	folder, _ := service.CreateFolder(context.Background(), "u1", auth.RolAdmin, "Padre", nil)
	child, _ := service.CreateFolder(context.Background(), "u1", auth.RolAdmin, "Hija", &folder.ID)
	file, _, _ := service.RequestUpload(context.Background(), "u1", auth.RolAdmin, "a.pdf", &child.ID, "application/pdf", 100)
	if _, err := service.ConfirmUpload(context.Background(), "u1", auth.RolAdmin, file.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteFolder(context.Background(), "u1", auth.RolAdmin, folder.ID, false); !errors.Is(err, services.ErrFolderNotEmpty) {
		t.Fatal("carpeta no vacia debio rechazarse")
	}
	if err := service.DeleteFolder(context.Background(), "u1", auth.RolAdmin, folder.ID, true); err != nil {
		t.Fatal(err)
	}
	if len(repo.folders) != 0 {
		t.Fatal("carpeta recursiva no fue eliminada")
	}
	if len(repo.files) != 1 {
		t.Fatal("los metadatos del archivo eliminado deben conservarse")
	}
	for _, file := range repo.files {
		if file.Estado != "eliminado" || file.CarpetaPadreID != nil {
			t.Fatal("los metadatos eliminados deben quedar desvinculados de la carpeta borrada")
		}
	}
}

func TestProviderAndDatabaseErrors(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}, dbErr: errors.New("mysql down")}
	service := newTestService(repo, &mockProvider{providerErr: errors.New("r2 down")})
	if _, err := service.CreateFolder(context.Background(), "u1", auth.RolAdmin, "A", nil); err == nil {
		t.Fatal("error MySQL debio propagarse")
	}
	repo.dbErr = nil
	file, _, err := service.RequestUpload(context.Background(), "u1", auth.RolAdmin, "a.pdf", nil, "application/pdf", 100)
	if err == nil {
		t.Fatal("esperado fallo de proveedor")
	}
	if file != nil {
		t.Fatal("no debio devolver archivo tras fallo del proveedor")
	}
	if len(repo.files) != 0 {
		t.Fatal("el registro pendiente debio limpiarse al fallar la firma")
	}
}
