package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"rema-backend/internal/modules/storage/config"
	"rema-backend/internal/modules/storage/domain"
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
	folders  map[string]*domain.Carpeta
	files    map[string]*domain.ArchivoInterno
	activity []domain.Actividad
	dbErr    error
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
func (m *mockRepo) ListContent(_ context.Context, parent *string) ([]domain.Carpeta, []domain.Archivo, error) {
	folders := make([]domain.Carpeta, 0)
	files := make([]domain.Archivo, 0)
	for _, f := range m.folders {
		if sameParent(f.CarpetaPadreID, parent) {
			folders = append(folders, *f)
		}
	}
	for _, f := range m.files {
		if f.Estado != "eliminado" && sameParent(f.CarpetaPadreID, parent) {
			files = append(files, f.Archivo)
		}
	}
	return folders, files, m.dbErr
}

func (m *mockRepo) ListAvailableFiles(_ context.Context) ([]domain.Archivo, error) {
	files := make([]domain.Archivo, 0)
	for _, file := range m.files {
		if file.Estado == "disponible" {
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
func (m *mockRepo) GetFile(_ context.Context, id string) (*domain.ArchivoInterno, error) {
	if m.dbErr != nil {
		return nil, m.dbErr
	}
	return m.files[id], nil
}
func (m *mockRepo) MarkFileAvailable(_ context.Context, id string) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	m.files[id].Estado = "disponible"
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
func (m *mockRepo) SoftDeleteFile(_ context.Context, id string) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	m.files[id].Estado = "eliminado"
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
	for _, f := range m.folders {
		if f.CarpetaPadreID != nil && *f.CarpetaPadreID == root {
			result = append(result, *f)
		}
	}
	return result, m.dbErr
}
func (m *mockRepo) DeleteFolder(_ context.Context, id string, recursive bool) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	delete(m.folders, id)
	return nil
}
func (m *mockRepo) RegisterActivity(_ context.Context, user, action, file string, fecha time.Time) error {
	if m.dbErr != nil {
		return m.dbErr
	}
	m.activity = append(m.activity, domain.Actividad{UsuarioID: user, Accion: action, ArchivoID: file, Fecha: fecha})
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

	folder, err := service.CreateFolder(context.Background(), "u1", "Contratos", nil)
	if err != nil {
		t.Fatal(err)
	}
	file, url, err := service.RequestUpload(context.Background(), "u1", "contrato.pdf", &folder.ID, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://signed.invalid/put" || file.Estado != "pendiente" {
		t.Fatalf("respuesta de subida inesperada")
	}
}

func TestConfirmAndDownload(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{downloadURL: "https://signed.invalid/get", meta: domain.ObjectMetadata{Exists: true, Size: 100, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)
	file, _, err := service.RequestUpload(context.Background(), "u1", "a.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmUpload(context.Background(), "u1", file.ID); err != nil {
		t.Fatal(err)
	}
	url, err := service.DownloadURL(context.Background(), "u1", file.ID)
	if err != nil || url != provider.downloadURL {
		t.Fatalf("descarga fallida: %v", err)
	}
	if len(repo.activity) != 2 {
		t.Fatalf("se esperaban actividades de subida y descarga")
	}
}

func TestRejectWrongSizeAndPendingDownload(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{meta: domain.ObjectMetadata{Exists: true, Size: 99, ContentType: "application/pdf"}}
	service := newTestService(repo, provider)
	file, _, err := service.RequestUpload(context.Background(), "u1", "a.pdf", nil, "application/pdf", 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmUpload(context.Background(), "u1", file.ID); !errors.Is(err, services.ErrConflict) {
		t.Fatalf("esperado conflicto por tamano")
	}
	if _, err := service.DownloadURL(context.Background(), "u1", file.ID); !errors.Is(err, services.ErrConflict) {
		t.Fatalf("descarga pendiente debio rechazarse")
	}
}

func TestRenameMoveAndDelete(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{}
	service := newTestService(repo, provider)
	folder, _ := service.CreateFolder(context.Background(), "u1", "Destino", nil)
	file, _, _ := service.RequestUpload(context.Background(), "u1", "a.pdf", nil, "application/pdf", 100)
	name := "nuevo.pdf"
	updated, err := service.UpdateFile(context.Background(), "u1", file.ID, &name, &folder.ID, false)
	if err != nil || updated.Nombre != name || updated.CarpetaPadreID == nil {
		t.Fatalf("renombrado/movimiento fallido")
	}
	if err := service.DeleteFile(context.Background(), "u1", file.ID); err != nil {
		t.Fatal(err)
	}
	if file.Estado != "eliminado" {
		t.Fatal("archivo no fue marcado eliminado")
	}
}

func TestFolderNonRecursiveAndRecursiveDelete(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}}
	provider := &mockProvider{}
	service := newTestService(repo, provider)
	folder, _ := service.CreateFolder(context.Background(), "u1", "Padre", nil)
	_, _, _ = service.RequestUpload(context.Background(), "u1", "a.pdf", &folder.ID, "application/pdf", 100)
	if err := service.DeleteFolder(context.Background(), "u1", folder.ID, false); !errors.Is(err, services.ErrConflict) {
		t.Fatal("carpeta no vacia debio rechazarse")
	}
	if err := service.DeleteFolder(context.Background(), "u1", folder.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, exists := repo.folders[folder.ID]; exists {
		t.Fatal("carpeta recursiva no fue eliminada")
	}
}

func TestProviderAndDatabaseErrors(t *testing.T) {
	repo := &mockRepo{folders: map[string]*domain.Carpeta{}, files: map[string]*domain.ArchivoInterno{}, dbErr: errors.New("mysql down")}
	service := newTestService(repo, &mockProvider{providerErr: errors.New("r2 down")})
	if _, err := service.CreateFolder(context.Background(), "u1", "A", nil); err == nil {
		t.Fatal("error MySQL debio propagarse")
	}
	repo.dbErr = nil
	file, _, err := service.RequestUpload(context.Background(), "u1", "a.pdf", nil, "application/pdf", 100)
	if err == nil {
		t.Fatal("esperado fallo de proveedor")
	}
	if file != nil {
		t.Fatal("no debio devolver archivo tras fallo del proveedor")
	}
}
