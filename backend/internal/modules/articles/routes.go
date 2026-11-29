package articles

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"rema-backend/internal/auth"
	storageservices "rema-backend/internal/modules/storage/services"
)

type input struct {
	Title         string   `json:"title"`
	Subtitle      string   `json:"subtitle"`
	Content       string   `json:"content"`
	CoverFileID   *string  `json:"cover_file_id"`
	AttachmentIDs []string `json:"attachment_ids"`
	Status        string   `json:"status"`
	PublishedAt   *string  `json:"published_at"`
}

func RegisterRoutes(mux *http.ServeMux, db *sql.DB, storage *storageservices.Service) {
	repo := NewRepository(db)
	ctxCreate, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := repo.CreateTables(ctxCreate); err != nil {
		log.Printf("articles: advertencia al crear/verificar tablas: %v", err)
	}
	cancel()

	mux.HandleFunc("GET /api/v1/articles", publicList(repo, storage))
	mux.HandleFunc("GET /api/v1/articles/{id}", publicGet(repo, storage))
	mux.HandleFunc("GET /api/v1/articles/slug/{slug}", publicGetBySlug(repo, storage))
	mux.HandleFunc("GET /api/v1/articles/admin", auth.RequerirRol(db, []string{auth.RolAdmin, auth.RolEditor}, adminList(repo)))
	mux.HandleFunc("POST /api/v1/articles", auth.RequerirRol(db, []string{auth.RolAdmin, auth.RolEditor}, create(repo)))
	mux.HandleFunc("PATCH /api/v1/articles/{id}", auth.RequerirRol(db, []string{auth.RolAdmin, auth.RolEditor}, update(repo)))
	mux.HandleFunc("DELETE /api/v1/articles/{id}", auth.RequerirRol(db, []string{auth.RolAdmin}, remove(repo)))
	mux.HandleFunc("POST /api/v1/articles/{id}/publish", auth.RequerirRol(db, []string{auth.RolAdmin, auth.RolEditor}, publish(repo)))
	mux.HandleFunc("POST /api/v1/articles/{id}/unpublish", auth.RequerirRol(db, []string{auth.RolAdmin, auth.RolEditor}, unpublish(repo)))
}

func respondError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func readInput(w http.ResponseWriter, r *http.Request, dst *input) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		respondError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON inválido")
		return false
	}
	return true
}

var htmlPattern = regexp.MustCompile(`(?i)<\s*/?\s*[a-z][^>]*>`)

func validateInput(in *input) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Subtitle = strings.TrimSpace(in.Subtitle)
	in.Content = strings.TrimSpace(in.Content)
	in.Status = strings.TrimSpace(strings.ToLower(in.Status))
	if len([]rune(in.Title)) < 5 || len([]rune(in.Title)) > 160 {
		return errValidation("El título debe tener entre 5 y 160 caracteres")
	}
	if len([]rune(in.Subtitle)) > 500 {
		return errValidation("El subtítulo no puede superar 500 caracteres")
	}
	if len([]rune(in.Content)) < 20 || len([]rune(in.Content)) > 100000 {
		return errValidation("El contenido debe tener entre 20 y 100000 caracteres")
	}
	if htmlPattern.MatchString(in.Title + " " + in.Subtitle + " " + in.Content) {
		return errValidation("No se permiten etiquetas HTML")
	}
	if in.Status != "draft" && in.Status != "published" {
		in.Status = "draft"
	}
	return nil
}

type validationError struct{ message string }

func (e validationError) Error() string  { return e.message }
func errValidation(message string) error { return validationError{message} }

func slugify(text string) string {
	text = strings.ToLower(strings.TrimSpace(text))
	replacer := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ñ", "n", "ü", "u")
	text = replacer.Replace(text)
	var out strings.Builder
	previousDash := false
	for _, ch := range text {
		if ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' {
			out.WriteRune(ch)
			previousDash = false
		} else if !previousDash {
			out.WriteByte('-')
			previousDash = true
		}
	}
	value := strings.Trim(out.String(), "-")
	if len(value) > 100 {
		value = value[:100]
		value = strings.Trim(value, "-")
	}
	return value
}

func cleanIDs(ids []string) []string {
	result := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result
}

func makeArticle(in *input, id, authorID string) (*Article, error) {
	if err := validateInput(in); err != nil {
		return nil, err
	}
	now := time.Now()
	article := &Article{
		ID: id, Slug: slugify(in.Title) + "-" + id[:8], Title: in.Title,
		Subtitle: in.Subtitle, Content: in.Content, CoverFileID: in.CoverFileID,
		Status: in.Status, AuthorID: authorID, CreatedAt: now, UpdatedAt: now,
	}
	if in.Status == "published" {
		article.PublishedAt = &now
	}
	return article, nil
}

func create(repo *Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in input
		if !readInput(w, r, &in) {
			return
		}
		user := auth.UsuarioDesdeContexto(r.Context())
		article, err := makeArticle(&in, uuid.NewString(), user.ID)
		if err != nil {
			respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		ids := cleanIDs(in.AttachmentIDs)
		if article.CoverFileID != nil {
			ids = append(ids, *article.CoverFileID)
		}
		if err := repo.ValidateAvailableFiles(r.Context(), ids); err != nil {
			respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		if err := repo.Create(r.Context(), article, cleanIDs(in.AttachmentIDs)); err != nil {
			respondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo guardar el artículo")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(article)
	}
}

func adminList(repo *Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := repo.List(r.Context(), false)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudieron consultar los artículos")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
	}
}

func update(repo *Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		article, err := repo.Get(r.Context(), id)
		if err != nil || article == nil {
			respondError(w, http.StatusNotFound, "NOT_FOUND", "Artículo no encontrado")
			return
		}
		var in input
		if !readInput(w, r, &in) {
			return
		}
		if err := validateInput(&in); err != nil {
			respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		ids := cleanIDs(in.AttachmentIDs)
		if in.CoverFileID != nil {
			ids = append(ids, *in.CoverFileID)
		}
		if err := repo.ValidateAvailableFiles(r.Context(), ids); err != nil {
			respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		article.Title, article.Subtitle, article.Content = in.Title, in.Subtitle, in.Content
		article.CoverFileID, article.Status = in.CoverFileID, in.Status
		article.Slug = slugify(in.Title) + "-" + article.ID[:8]
		if in.Status == "published" {
			if article.PublishedAt == nil {
				now := time.Now()
				article.PublishedAt = &now
			}
		} else {
			article.PublishedAt = nil
		}
		if err := repo.Update(r.Context(), article, cleanIDs(in.AttachmentIDs)); err != nil {
			respondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo actualizar el artículo")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(article)
	}
}

func remove(repo *Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		article, err := repo.Get(r.Context(), id)
		if err != nil || article == nil {
			respondError(w, http.StatusNotFound, "NOT_FOUND", "Artículo no encontrado")
			return
		}
		if err := repo.Delete(r.Context(), id); err != nil {
			respondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo eliminar el artículo")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func publish(repo *Repository) http.HandlerFunc {
	return setStatus(repo, "published")
}

func unpublish(repo *Repository) http.HandlerFunc {
	return setStatus(repo, "draft")
}

func setStatus(repo *Repository, status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		article, err := repo.Get(r.Context(), id)
		if err != nil || article == nil {
			respondError(w, http.StatusNotFound, "NOT_FOUND", "Artículo no encontrado")
			return
		}
		ids := make([]string, 0, len(article.Attachments)+1)
		for _, file := range article.Attachments {
			ids = append(ids, file.ID)
		}
		if article.CoverFileID != nil {
			ids = append(ids, *article.CoverFileID)
		}
		if len(ids) > 0 {
			if err := repo.ValidateAvailableFiles(r.Context(), ids); err != nil {
				respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
				return
			}
		}
		article.Status = status
		if status == "published" {
			now := time.Now()
			article.PublishedAt = &now
		} else {
			article.PublishedAt = nil
		}
		attachmentIDs := make([]string, 0, len(article.Attachments))
		for _, file := range article.Attachments {
			attachmentIDs = append(attachmentIDs, file.ID)
		}
		if err := repo.Update(r.Context(), article, attachmentIDs); err != nil {
			respondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo cambiar el estado")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(article)
	}
}

func publicList(repo *Repository, storage *storageservices.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := repo.List(r.Context(), true)
		if err != nil {
			respondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudieron consultar los artículos")
			return
		}
		for i := range items {
			resolvePublicFiles(r.Context(), &items[i], storage)
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
	}
}

func publicGet(repo *Repository, storage *storageservices.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		article, err := repo.Get(r.Context(), id)
		if err != nil || article == nil || article.Status != "published" {
			respondError(w, http.StatusNotFound, "NOT_FOUND", "Artículo no encontrado")
			return
		}
		resolvePublicFiles(r.Context(), article, storage)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(article)
	}
}

func publicGetBySlug(repo *Repository, storage *storageservices.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		article, err := repo.GetBySlug(r.Context(), slug)
		if err != nil || article == nil || article.Status != "published" {
			respondError(w, http.StatusNotFound, "NOT_FOUND", "Artículo no encontrado")
			return
		}
		resolvePublicFiles(r.Context(), article, storage)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(article)
	}
}

func resolvePublicFiles(ctx context.Context, article *Article, storage *storageservices.Service) {
	if storage == nil {
		return
	}
	if article.CoverFileID != nil {
		if url, err := storage.PublicDownloadURL(ctx, *article.CoverFileID); err == nil {
			article.CoverURL = url
		}
	}
	for i := range article.Attachments {
		if url, err := storage.PublicDownloadURL(ctx, article.Attachments[i].ID); err == nil {
			article.Attachments[i].URL = url
		}
	}
}
