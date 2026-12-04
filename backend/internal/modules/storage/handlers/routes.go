package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"rema-backend/internal/auth"
	"rema-backend/internal/modules/storage/services"
)

// RegisterRoutes registra las rutas de almacenamiento con el middleware existente.
func RegisterRoutes(mux *http.ServeMux, db *sql.DB, service *services.Service) {
	mux.HandleFunc("GET /api/v1/storage/carpetas/{id}/contenido", auth.RequerirAutenticado(db, getContent(service)))
	mux.HandleFunc("POST /api/v1/storage/carpetas", auth.RequerirAutenticado(db, createFolder(service)))
	mux.HandleFunc("POST /api/v1/storage/archivos/solicitar-subida", auth.RequerirAutenticado(db, requestUpload(service)))
	mux.HandleFunc("POST /api/v1/storage/archivos/{id}/confirmar", auth.RequerirAutenticado(db, confirmUpload(service)))
	mux.HandleFunc("DELETE /api/v1/storage/archivos/{id}/pendiente", auth.RequerirAutenticado(db, cancelUpload(service)))
	mux.HandleFunc("GET /api/v1/storage/archivos/{id}/descargar", auth.RequerirAutenticado(db, downloadFile(service)))
	mux.HandleFunc("PATCH /api/v1/storage/archivos/{id}", auth.RequerirAutenticado(db, updateFile(service)))
	mux.HandleFunc("DELETE /api/v1/storage/archivos/{id}", auth.RequerirAutenticado(db, deleteFile(service)))
	mux.HandleFunc("DELETE /api/v1/storage/carpetas/{id}", auth.RequerirAutenticado(db, deleteFolder(service)))
	mux.HandleFunc("GET /api/v1/storage/actividad", auth.RequerirRol(db, []string{auth.RolAdmin}, listActivity(service)))
	mux.HandleFunc("GET /api/v1/storage/archivos", auth.RequerirRol(db, []string{auth.RolAdmin, auth.RolEditor}, listAvailableFiles(service)))
}

func getContent(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := pathID(r)
		if id == "" {
			respondError(w, http.StatusBadRequest, "INVALID_ID", "ID de carpeta requerido")
			return
		}
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		folders, files, err := service.ListContent(r.Context(), usuario, userRole(r), id)
		if err != nil {
			handleServiceError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, map[string]any{"carpetas": folders, "archivos": files})
	}
}

func createFolder(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		var input struct {
			Nombre         string  `json:"nombre"`
			CarpetaPadreID *string `json:"carpeta_padre_id"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		folder, err := service.CreateFolder(r.Context(), usuario, userRole(r), input.Nombre, input.CarpetaPadreID)
		if err != nil {
			handleServiceError(w, err)
			return
		}
		respondJSON(w, http.StatusCreated, folder)
	}
}

func requestUpload(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		var input struct {
			Nombre         string  `json:"nombre"`
			CarpetaPadreID *string `json:"carpeta_padre_id"`
			MIMEType       string  `json:"mime_type"`
			TamanoBytes    int64   `json:"tamano_bytes"`
		}
		if !readJSON(w, r, &input) {
			return
		}
		file, url, err := service.RequestUpload(r.Context(), usuario, userRole(r), input.Nombre, input.CarpetaPadreID, input.MIMEType, input.TamanoBytes)
		if err != nil {
			handleServiceError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, map[string]any{"url_subida": url, "archivo_id": file.ID})
	}
}

func confirmUpload(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		file, err := service.ConfirmUpload(r.Context(), usuario, userRole(r), pathID(r))
		if err != nil {
			handleServiceError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, file.Archivo)
	}
}

func downloadFile(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		url, err := service.DownloadURL(r.Context(), usuario, userRole(r), pathID(r))
		if err != nil {
			handleServiceError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, map[string]any{"url_descarga": url})
	}
}

func updateFile(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		var raw map[string]json.RawMessage
		if !readJSON(w, r, &raw) {
			return
		}
		var name *string
		if value, exists := raw["nombre"]; exists {
			var text string
			if err := json.Unmarshal(value, &text); err != nil {
				respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Nombre invalido")
				return
			}
			name = &text
		}
		moveToRoot := false
		var parent *string
		if value, exists := raw["carpeta_padre_id"]; exists {
			if strings.TrimSpace(string(value)) == "null" {
				moveToRoot = true
			} else {
				var text string
				if err := json.Unmarshal(value, &text); err != nil {
					respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Carpeta destino invalida")
					return
				}
				parent = &text
			}
		}
		file, err := service.UpdateFile(r.Context(), usuario, userRole(r), pathID(r), name, parent, moveToRoot)
		if err != nil {
			handleServiceError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, file.Archivo)
	}
}

func deleteFile(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		if err := service.DeleteFile(r.Context(), usuario, userRole(r), pathID(r)); err != nil {
			handleServiceError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func cancelUpload(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		if err := service.CancelUpload(r.Context(), usuario, userRole(r), pathID(r)); err != nil {
			handleServiceError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func deleteFolder(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		usuario, ok := userID(r)
		if !ok {
			respondError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesion requerida")
			return
		}
		recursive := false
		if value := r.URL.Query().Get("recursivo"); value != "" {
			var err error
			recursive, err = strconv.ParseBool(value)
			if err != nil {
				respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El parámetro recursivo debe ser true o false")
				return
			}
		}
		if err := service.DeleteFolder(r.Context(), usuario, userRole(r), pathID(r), recursive); err != nil {
			handleServiceError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func listAvailableFiles(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		files, err := service.ListAvailableFiles(r.Context())
		if err != nil {
			handleServiceError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, map[string]any{"archivos": files})
	}
}

func listActivity(service *services.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		page, _ := strconv.Atoi(query.Get("page"))
		if page < 1 {
			page = 1
		}
		items, total, page, err := service.ListActivity(r.Context(), query.Get("usuario_id"), query.Get("tipo"), page)
		if err != nil {
			handleServiceError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page})
	}
}
