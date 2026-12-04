// Package handlers expone los endpoints HTTP JSON del modulo de almacenamiento.
package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"rema-backend/internal/auth"
	"rema-backend/internal/modules/storage/services"
)

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func respondError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	resp := errorResponse{}
	resp.Error.Code = code
	resp.Error.Message = message
	_ = json.NewEncoder(w).Encode(resp)
}

func respondJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		respondError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON invalido")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		respondError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON invalido")
		return false
	}
	return true
}

func userID(r *http.Request) (string, bool) {
	u := auth.UsuarioDesdeContexto(r.Context())
	if u == nil {
		return "", false
	}
	return u.ID, true
}

func userRole(r *http.Request) string {
	u := auth.UsuarioDesdeContexto(r.Context())
	if u == nil {
		return ""
	}
	return u.Rol
}

func pathID(r *http.Request) string {
	if id := r.PathValue("id"); id != "" {
		return strings.TrimSpace(id)
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}

func handleServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, services.ErrValidation):
		respondError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Los datos proporcionados no son validos")
	case errors.Is(err, services.ErrNotFound):
		respondError(w, http.StatusNotFound, "NOT_FOUND", "Recurso no encontrado")
	case errors.Is(err, services.ErrForbidden):
		respondError(w, http.StatusForbidden, "FORBIDDEN", "No tienes permisos sobre este recurso")
	case errors.Is(err, services.ErrFolderNotEmpty):
		respondError(w, http.StatusConflict, "FOLDER_NOT_EMPTY", "La carpeta contiene archivos o subcarpetas; confirma la eliminación recursiva para borrarlos")
	case errors.Is(err, services.ErrConflict):
		respondError(w, http.StatusConflict, "CONFLICT", "La operacion no es valida para el estado actual")
	case errors.Is(err, services.ErrProvider):
		var diagnostic interface{ SafeDiagnostic() string }
		if errors.As(err, &diagnostic) {
			log.Printf("storage: error del proveedor de objetos: %s", diagnostic.SafeDiagnostic())
		} else {
			log.Printf("storage: error del proveedor de objetos; diagnóstico no disponible")
		}
		respondError(w, http.StatusBadGateway, "STORAGE_PROVIDER_ERROR", "El proveedor de almacenamiento no pudo completar la operacion")
	default:
		log.Printf("storage: error interno: %v", err)
		respondError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error interno al procesar el almacenamiento")
	}
}
