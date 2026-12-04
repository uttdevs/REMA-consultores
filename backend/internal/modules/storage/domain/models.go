// Package domain define los modelos y reglas independientes de infraestructura del almacenamiento.
package domain

import "time"

// Carpeta representa una carpeta visible dentro del almacenamiento.
type Carpeta struct {
	ID             string    `json:"id"`
	Nombre         string    `json:"nombre"`
	Tipo           string    `json:"tipo"`
	CarpetaPadreID *string   `json:"carpeta_padre_id"`
	TamanoBytes    *int64    `json:"tamano_bytes"`
	MIMEType       *string   `json:"mime_type"`
	SubidoPor      string    `json:"subido_por"`
	CreadoEn       time.Time `json:"creado_en"`
}

// Archivo representa el metadato publico de un archivo almacenado.
type Archivo struct {
	ID             string    `json:"id"`
	Nombre         string    `json:"nombre"`
	Tipo           string    `json:"tipo"`
	CarpetaPadreID *string   `json:"carpeta_padre_id"`
	TamanoBytes    *int64    `json:"tamano_bytes"`
	MIMEType       *string   `json:"mime_type"`
	SubidoPor      string    `json:"subido_por"`
	CreadoEn       time.Time `json:"creado_en"`
}

// ArchivoInterno incluye datos privados necesarios para operar con el proveedor.
type ArchivoInterno struct {
	Archivo
	StorageKey        string
	Estado            string
	EliminacionEstado string
	Proveedor         string
	EliminadoEn       *time.Time
}

// Actividad representa una entrada historica de auditoria.
type Actividad struct {
	UsuarioID     string    `json:"usuario_id"`
	UsuarioNombre string    `json:"usuario_nombre"`
	Accion        string    `json:"accion"`
	ArchivoID     string    `json:"archivo_id"`
	ArchivoNombre string    `json:"archivo_nombre"`
	Fecha         time.Time `json:"fecha"`
}

// ObjectMetadata contiene metadatos obtenidos del proveedor de objetos.
type ObjectMetadata struct {
	Size        int64
	ContentType string
	Exists      bool
}
