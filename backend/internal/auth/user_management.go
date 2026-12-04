package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"rema-backend/internal/config"
)

type PerfilProfesional struct {
	CedulaProfesional string `json:"cedula_profesional"`
	Especialidad      string `json:"especialidad"`
	AreaPractica      string `json:"area_practica"`
	Descripcion       string `json:"descripcion"`
	AnosExperiencia   *int   `json:"anos_experiencia"`
	FotografiaURL     string `json:"fotografia_url"`
	Activo            bool   `json:"activo"`
}

type UsuarioGestion struct {
	ID                string             `json:"id"`
	Nombre            string             `json:"nombre"`
	ApellidoPaterno   string             `json:"apellido_paterno"`
	ApellidoMaterno   string             `json:"apellido_materno"`
	Email             string             `json:"email"`
	NombreUsuario     string             `json:"nombre_usuario"`
	Telefono          string             `json:"telefono"`
	Rol               string             `json:"rol"`
	Activo            bool               `json:"activo"`
	EsAbogado         bool               `json:"es_abogado"`
	PerfilProfesional *PerfilProfesional `json:"perfil_profesional,omitempty"`
	CreadoEn          time.Time          `json:"creado_en"`
}

type EstadisticasUsuarios struct {
	Total           int64 `json:"total"`
	Administradores int64 `json:"administradores"`
	Editores        int64 `json:"editores"`
	Empleados       int64 `json:"empleados"`
	Abogados        int64 `json:"abogados"`
	NoAbogados      int64 `json:"no_abogados"`
	Activos         int64 `json:"activos"`
	Inactivos       int64 `json:"inactivos"`
}

type ListaUsuariosGestion struct {
	Items []UsuarioGestion     `json:"items"`
	Total int64                `json:"total"`
	Page  int                  `json:"page"`
	Stats EstadisticasUsuarios `json:"stats"`
}

type usuarioGestionEntrada struct {
	Nombre            string             `json:"nombre"`
	ApellidoPaterno   string             `json:"apellido_paterno"`
	ApellidoMaterno   string             `json:"apellido_materno"`
	Email             string             `json:"email"`
	NombreUsuario     string             `json:"nombre_usuario"`
	Telefono          string             `json:"telefono"`
	Rol               string             `json:"rol"`
	Activo            bool               `json:"activo"`
	EsAbogado         bool               `json:"es_abogado"`
	PasswordTemporal  string             `json:"password_temporal"`
	PerfilProfesional *PerfilProfesional `json:"perfil_profesional"`
}

type usuarioGestionActualizacion struct {
	Nombre            *string            `json:"nombre"`
	ApellidoPaterno   *string            `json:"apellido_paterno"`
	ApellidoMaterno   *string            `json:"apellido_materno"`
	Email             *string            `json:"email"`
	NombreUsuario     *string            `json:"nombre_usuario"`
	Telefono          *string            `json:"telefono"`
	Rol               *string            `json:"rol"`
	Activo            *bool              `json:"activo"`
	EsAbogado         *bool              `json:"es_abogado"`
	PerfilProfesional *PerfilProfesional `json:"perfil_profesional"`
}

func migrarGestionUsuarios(ctx context.Context, db *sql.DB) error {
	columns := []struct {
		name string
		ddl  string
	}{
		{"apellido_paterno", "ALTER TABLE usuarios ADD COLUMN apellido_paterno VARCHAR(100) NULL AFTER nombre"},
		{"apellido_materno", "ALTER TABLE usuarios ADD COLUMN apellido_materno VARCHAR(100) NULL AFTER apellido_paterno"},
		{"nombre_usuario", "ALTER TABLE usuarios ADD COLUMN nombre_usuario VARCHAR(80) NULL"},
		{"telefono", "ALTER TABLE usuarios ADD COLUMN telefono VARCHAR(20) NULL"},
		{"es_abogado", "ALTER TABLE usuarios ADD COLUMN es_abogado TINYINT(1) NOT NULL DEFAULT 0"},
	}
	for _, column := range columns {
		var count int
		err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = DATABASE() AND table_name = 'usuarios' AND column_name = ?`, column.name).Scan(&count)
		if err != nil {
			return fmt.Errorf("comprobar columna %s: %w", column.name, err)
		}
		if count == 0 {
			if _, err := db.ExecContext(ctx, column.ddl); err != nil {
				return fmt.Errorf("crear columna %s: %w", column.name, err)
			}
		}
	}

	var usernameIndex int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.statistics
		WHERE table_schema = DATABASE() AND table_name = 'usuarios' AND index_name = 'uq_usuarios_nombre_usuario'`).Scan(&usernameIndex); err != nil {
		return fmt.Errorf("comprobar índice de nombre de usuario: %w", err)
	}
	if usernameIndex == 0 {
		if _, err := db.ExecContext(ctx, "CREATE UNIQUE INDEX uq_usuarios_nombre_usuario ON usuarios (nombre_usuario)"); err != nil {
			return fmt.Errorf("crear índice de nombre de usuario: %w", err)
		}
	}

	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS perfiles_profesionales (
		usuario_id CHAR(36) NOT NULL PRIMARY KEY,
		cedula_profesional VARCHAR(50) NOT NULL,
		especialidad VARCHAR(150) NOT NULL,
		area_practica VARCHAR(150) NOT NULL,
		descripcion TEXT NULL,
		anos_experiencia SMALLINT UNSIGNED NULL,
		fotografia_url VARCHAR(1024) NULL,
		activo TINYINT(1) NOT NULL DEFAULT 1,
		creado_en TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		actualizado_en TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
		UNIQUE INDEX uq_perfiles_profesionales_cedula (cedula_profesional),
		INDEX idx_perfiles_profesionales_activo (activo),
		CONSTRAINT fk_perfiles_profesionales_usuario FOREIGN KEY (usuario_id) REFERENCES usuarios(id) ON DELETE RESTRICT
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`)
	if err != nil {
		return fmt.Errorf("crear tabla perfiles_profesionales: %w", err)
	}
	return nil
}

func obtenerPerfil(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (*PerfilProfesional, error) {
	p := &PerfilProfesional{}
	var descripcion, fotografia sql.NullString
	var anos sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT cedula_profesional, especialidad, area_practica,
		descripcion, anos_experiencia, fotografia_url, activo
		FROM perfiles_profesionales WHERE usuario_id = ?`, id).Scan(
		&p.CedulaProfesional, &p.Especialidad, &p.AreaPractica, &descripcion, &anos, &fotografia, &p.Activo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Descripcion = descripcion.String
	p.FotografiaURL = fotografia.String
	if anos.Valid {
		value := int(anos.Int64)
		p.AnosExperiencia = &value
	}
	return p, nil
}

func obtenerUsuarioGestion(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (*UsuarioGestion, error) {
	u := &UsuarioGestion{ID: id}
	var paterno, materno, username, telefono sql.NullString
	err := q.QueryRowContext(ctx, `SELECT nombre, apellido_paterno, apellido_materno, email,
		nombre_usuario, telefono, rol, activo, es_abogado, creado_en
		FROM usuarios WHERE id = ?`, id).Scan(
		&u.Nombre, &paterno, &materno, &u.Email, &username, &telefono,
		&u.Rol, &u.Activo, &u.EsAbogado, &u.CreadoEn)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	u.ApellidoPaterno, u.ApellidoMaterno = paterno.String, materno.String
	u.NombreUsuario, u.Telefono = username.String, telefono.String
	u.PerfilProfesional, err = obtenerPerfil(ctx, q, id)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func usuarioGestionHandler(db *sql.DB) http.HandlerFunc {
	return requerirRol(db, []string{RolAdmin}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			listarUsuariosGestion(db).ServeHTTP(w, r)
		case http.MethodPost:
			crearUsuarioGestion(db).ServeHTTP(w, r)
		default:
			responderError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Método no permitido")
		}
	})
}

func listarUsuariosGestion(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		page, _ := strconv.Atoi(query.Get("page"))
		if page < 1 {
			page = 1
		}
		limit, _ := strconv.Atoi(query.Get("limit"))
		if limit < 1 || limit > 100 {
			limit = 20
		}
		role := strings.TrimSpace(query.Get("rol"))
		if role != "" && role != RolAdmin && role != RolEditor && role != RolEmpleado {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El rol no es válido")
			return
		}
		lawyer := query.Get("es_abogado")
		if lawyer != "" && lawyer != "true" && lawyer != "false" {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El filtro profesional no es válido")
			return
		}
		status := query.Get("activo")
		if status != "" && status != "true" && status != "false" {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El filtro de estado no es válido")
			return
		}

		search := "%" + strings.TrimSpace(query.Get("q")) + "%"
		where := ` WHERE (? = '' OR rol = ?)
			AND (? = '' OR es_abogado = ?)
			AND (? = '' OR activo = ?)
			AND (? = '%%' OR CONCAT_WS(' ', nombre, apellido_paterno, apellido_materno, email, nombre_usuario) LIKE ?)`
		lawyerValue, statusValue := 0, 0
		if lawyer == "true" {
			lawyerValue = 1
		}
		if status == "true" {
			statusValue = 1
		}
		args := []any{role, role, lawyer, lawyerValue, status, statusValue, search, search}

		var total int64
		countArgs := append([]any(nil), args...)
		countQuery := "SELECT COUNT(*) FROM usuarios" + where
		if err := db.QueryRowContext(r.Context(), countQuery, countArgs...).Scan(&total); err != nil {
			log.Printf("auth: error al contar usuarios de gestión: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al listar usuarios")
			return
		}

		stats := EstadisticasUsuarios{}
		err := db.QueryRowContext(r.Context(), `SELECT COUNT(*),
			COALESCE(SUM(rol = 'admin'), 0), COALESCE(SUM(rol = 'editor'), 0),
			COALESCE(SUM(rol = 'empleado'), 0), COALESCE(SUM(es_abogado = 1), 0),
			COALESCE(SUM(es_abogado = 0), 0), COALESCE(SUM(activo = 1), 0),
			COALESCE(SUM(activo = 0), 0) FROM usuarios`).Scan(
			&stats.Total, &stats.Administradores, &stats.Editores, &stats.Empleados,
			&stats.Abogados, &stats.NoAbogados, &stats.Activos, &stats.Inactivos)
		if err != nil {
			log.Printf("auth: error al consultar estadísticas de usuarios: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al consultar estadísticas")
			return
		}

		rows, err := db.QueryContext(r.Context(), `SELECT id FROM usuarios`+where+
			` ORDER BY creado_en DESC LIMIT ? OFFSET ?`, append(args, limit, (page-1)*limit)...)
		if err != nil {
			log.Printf("auth: error al consultar usuarios de gestión: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al listar usuarios")
			return
		}
		defer rows.Close()
		ids := make([]string, 0, limit)
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al leer usuarios")
				return
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al leer usuarios")
			return
		}
		items := make([]UsuarioGestion, 0, len(ids))
		for _, id := range ids {
			u, err := obtenerUsuarioGestion(r.Context(), db, id)
			if err != nil {
				log.Printf("auth: error al leer detalle de usuario: %v", err)
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al leer usuarios")
				return
			}
			if u != nil {
				items = append(items, *u)
			}
		}
		responderJSON(w, http.StatusOK, ListaUsuariosGestion{Items: items, Total: total, Page: page, Stats: stats})
	}
}

func validarUsuarioGestion(in *usuarioGestionEntrada) string {
	in.Nombre = strings.TrimSpace(in.Nombre)
	in.ApellidoPaterno = strings.TrimSpace(in.ApellidoPaterno)
	in.ApellidoMaterno = strings.TrimSpace(in.ApellidoMaterno)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.NombreUsuario = strings.TrimSpace(in.NombreUsuario)
	in.Telefono = strings.TrimSpace(in.Telefono)
	in.Rol = strings.ToLower(strings.TrimSpace(in.Rol))
	if n := utf8.RuneCountInString(in.Nombre); n < 2 || n > 150 {
		return "El nombre es obligatorio y debe tener entre 2 y 150 caracteres"
	}
	if in.ApellidoPaterno == "" || utf8.RuneCountInString(in.ApellidoPaterno) > 100 ||
		utf8.RuneCountInString(in.ApellidoMaterno) > 100 {
		return "El apellido paterno es obligatorio y los apellidos no pueden exceder 100 caracteres"
	}
	if in.Email == "" || len(in.Email) > 190 {
		return "El correo es obligatorio y no puede exceder 190 caracteres"
	}
	if _, err := mail.ParseAddress(in.Email); err != nil {
		return "El formato del correo electrónico no es válido"
	}
	if in.Rol != RolAdmin && in.Rol != RolEditor && in.Rol != RolEmpleado {
		return "El rol debe ser admin, editor o empleado"
	}
	if len(in.NombreUsuario) > 80 || len(in.Telefono) > 20 {
		return "El nombre de usuario o teléfono excede el límite permitido"
	}
	if in.EsAbogado {
		if in.PerfilProfesional == nil {
			return "La información profesional es obligatoria para un abogado"
		}
		if message := validarPerfil(*in.PerfilProfesional); message != "" {
			return message
		}
	}
	return ""
}

func validarPerfil(p PerfilProfesional) string {
	if p.CedulaProfesional = strings.TrimSpace(p.CedulaProfesional); len(p.CedulaProfesional) < 6 || len(p.CedulaProfesional) > 50 {
		return "La cédula profesional debe tener entre 6 y 50 caracteres alfanuméricos"
	}
	for _, char := range p.CedulaProfesional {
		if !(char >= 'a' && char <= 'z') && !(char >= 'A' && char <= 'Z') &&
			!(char >= '0' && char <= '9') && char != '-' {
			return "La cédula profesional solo puede contener letras, números y guiones"
		}
	}
	if p.Especialidad = strings.TrimSpace(p.Especialidad); p.Especialidad == "" || utf8.RuneCountInString(p.Especialidad) > 150 {
		return "La especialidad jurídica es obligatoria y no puede exceder 150 caracteres"
	}
	if p.AreaPractica = strings.TrimSpace(p.AreaPractica); p.AreaPractica == "" || utf8.RuneCountInString(p.AreaPractica) > 150 {
		return "El área de práctica es obligatoria y no puede exceder 150 caracteres"
	}
	if p.AnosExperiencia != nil && (*p.AnosExperiencia < 0 || *p.AnosExperiencia > 100) {
		return "Los años de experiencia deben estar entre 0 y 100"
	}
	if len(p.FotografiaURL) > 1024 {
		return "La URL de fotografía no puede exceder 1024 caracteres"
	}
	return ""
}

func guardarPerfil(ctx context.Context, tx *sql.Tx, id string, p *PerfilProfesional, activo bool) error {
	anos := any(nil)
	if p.AnosExperiencia != nil {
		anos = *p.AnosExperiencia
	}
	descripcion := strings.TrimSpace(p.Descripcion)
	fotografia := strings.TrimSpace(p.FotografiaURL)
	_, err := tx.ExecContext(ctx, `INSERT INTO perfiles_profesionales
		(usuario_id, cedula_profesional, especialidad, area_practica, descripcion, anos_experiencia, fotografia_url, activo)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?)
		ON DUPLICATE KEY UPDATE cedula_profesional = VALUES(cedula_profesional),
		especialidad = VALUES(especialidad), area_practica = VALUES(area_practica),
		descripcion = VALUES(descripcion), anos_experiencia = VALUES(anos_experiencia),
		fotografia_url = VALUES(fotografia_url), activo = VALUES(activo)`,
		id, p.CedulaProfesional, p.Especialidad, p.AreaPractica, descripcion, anos, fotografia, activo)
	return err
}

func crearUsuarioGestion(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		var in usuarioGestionEntrada
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			responderError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON inválido o mal formado")
			return
		}
		if message := validarUsuarioGestion(&in); message != "" {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", message)
			return
		}
		if utf8.RuneCountInString(in.PasswordTemporal) < 12 {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "La contraseña temporal debe tener al menos 12 caracteres")
			return
		}
		hash, err := HashPassword(in.PasswordTemporal)
		if err != nil {
			log.Printf("auth: error al hashear contraseña de usuario: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo procesar la contraseña")
			return
		}
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo iniciar la operación")
			return
		}
		defer tx.Rollback()
		id := generarUUID()
		_, err = tx.ExecContext(r.Context(), `INSERT INTO usuarios
			(id, nombre, apellido_paterno, apellido_materno, email, nombre_usuario, telefono, password_hash, rol, activo, es_abogado)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?)`,
			id, in.Nombre, in.ApellidoPaterno, in.ApellidoMaterno, in.Email, in.NombreUsuario, in.Telefono,
			hash, in.Rol, in.Activo, in.EsAbogado)
		if err != nil {
			if isDuplicateKey(err) {
				responderError(w, http.StatusConflict, "USER_ALREADY_EXISTS", "El correo o nombre de usuario ya está registrado")
				return
			}
			log.Printf("auth: error al crear usuario gestionado: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo crear el usuario")
			return
		}
		if in.EsAbogado {
			if err := guardarPerfil(r.Context(), tx, id, in.PerfilProfesional, true); err != nil {
				if isDuplicateKey(err) {
					responderError(w, http.StatusConflict, "PROFESSIONAL_PROFILE_CONFLICT", "La cédula profesional ya está registrada")
					return
				}
				log.Printf("auth: error al guardar perfil profesional: %v", err)
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo guardar el perfil profesional")
				return
			}
		}
		if err := tx.Commit(); err != nil {
			log.Printf("auth: error al confirmar usuario nuevo: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo guardar el usuario")
			return
		}
		user, err := obtenerUsuarioGestion(r.Context(), db, id)
		if err != nil || user == nil {
			log.Printf("auth: error al consultar el usuario creado: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "El usuario se guardó pero no se pudo consultar")
			return
		}
		responderJSON(w, http.StatusCreated, user)
	}
}

func usuarioGestionPorID(db *sql.DB) http.HandlerFunc {
	return requerirRol(db, []string{RolAdmin}, func(w http.ResponseWriter, r *http.Request) {
		id := obtenerParametroID(r)
		if r.Method == http.MethodGet {
			user, err := obtenerUsuarioGestion(r.Context(), db, id)
			if err != nil {
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al consultar el usuario")
				return
			}
			if user == nil {
				responderError(w, http.StatusNotFound, "USER_NOT_FOUND", "Usuario no encontrado")
				return
			}
			responderJSON(w, http.StatusOK, user)
			return
		}
		if r.Method != http.MethodPut && r.Method != http.MethodPatch {
			responderError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Método no permitido")
			return
		}
		actual := usuarioDesdeContexto(r.Context())
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		var in usuarioGestionActualizacion
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			responderError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON inválido o mal formado")
			return
		}
		if in.Rol != nil {
			value := strings.ToLower(strings.TrimSpace(*in.Rol))
			in.Rol = &value
			if value != RolAdmin && value != RolEditor && value != RolEmpleado {
				responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El rol debe ser admin, editor o empleado")
				return
			}
			if actual != nil && actual.ID == id && value != actual.Rol {
				responderError(w, http.StatusBadRequest, "CANNOT_CHANGE_OWN_ROLE", "No puedes cambiar tu propio rol")
				return
			}
		}
		if actual != nil && actual.ID == id && in.Activo != nil && !*in.Activo {
			responderError(w, http.StatusBadRequest, "CANNOT_DEACTIVATE_SELF", "No puedes desactivar tu propia cuenta")
			return
		}
		if in.EsAbogado != nil && *in.EsAbogado && in.PerfilProfesional == nil {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "La información profesional es obligatoria para un abogado")
			return
		}
		if in.PerfilProfesional != nil {
			if message := validarPerfil(*in.PerfilProfesional); message != "" {
				responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", message)
				return
			}
		}
		if in.Nombre != nil && (utf8.RuneCountInString(strings.TrimSpace(*in.Nombre)) < 2 || utf8.RuneCountInString(strings.TrimSpace(*in.Nombre)) > 150) {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El nombre debe tener entre 2 y 150 caracteres")
			return
		}
		if in.ApellidoPaterno != nil && (strings.TrimSpace(*in.ApellidoPaterno) == "" || utf8.RuneCountInString(strings.TrimSpace(*in.ApellidoPaterno)) > 100) {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El apellido paterno es obligatorio y no puede exceder 100 caracteres")
			return
		}
		if in.ApellidoMaterno != nil && utf8.RuneCountInString(strings.TrimSpace(*in.ApellidoMaterno)) > 100 {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El apellido materno no puede exceder 100 caracteres")
			return
		}
		if in.Email != nil {
			*in.Email = strings.ToLower(strings.TrimSpace(*in.Email))
			if len(*in.Email) > 190 {
				responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El correo no puede exceder 190 caracteres")
				return
			}
			if _, err := mail.ParseAddress(*in.Email); err != nil {
				responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El formato del correo electrónico no es válido")
				return
			}
		}
		if in.NombreUsuario != nil && len(strings.TrimSpace(*in.NombreUsuario)) > 80 ||
			in.Telefono != nil && len(strings.TrimSpace(*in.Telefono)) > 20 {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "El nombre de usuario o teléfono excede el límite permitido")
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo iniciar la operación")
			return
		}
		defer tx.Rollback()
		if err := guardarActualizacionGestion(r.Context(), tx, id, in); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				responderError(w, http.StatusNotFound, "USER_NOT_FOUND", "Usuario no encontrado")
				return
			}
			if errors.Is(err, errUltimoAdministrador) {
				responderError(w, http.StatusConflict, "LAST_ACTIVE_ADMIN", "No se puede dejar el sistema sin un administrador activo")
				return
			}
			if isDuplicateKey(err) {
				responderError(w, http.StatusConflict, "UPDATE_CONFLICT", "El correo, nombre de usuario o cédula ya está registrado")
				return
			}
			log.Printf("auth: error al actualizar usuario de gestión: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo actualizar el usuario")
			return
		}
		if in.Activo != nil && !*in.Activo {
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM sesiones WHERE usuario_id = ?", id); err != nil {
				log.Printf("auth: error al revocar sesiones del usuario desactivado: %v", err)
				responderError(w, http.StatusInternalServerError, "SESSION_REVOCATION_FAILED", "No se pudo completar la desactivación de forma segura")
				return
			}
		}
		if err := tx.Commit(); err != nil {
			log.Printf("auth: error al confirmar actualización: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo guardar la actualización")
			return
		}
		user, err := obtenerUsuarioGestion(r.Context(), db, id)
		if err != nil || user == nil {
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo consultar el usuario actualizado")
			return
		}
		responderJSON(w, http.StatusOK, user)
	})
}

var errUltimoAdministrador = errors.New("no se puede desactivar al último administrador")

func guardarActualizacionGestion(ctx context.Context, tx *sql.Tx, id string, in usuarioGestionActualizacion) error {
	var oldRole string
	var oldActive bool
	err := tx.QueryRowContext(ctx, "SELECT rol, activo FROM usuarios WHERE id = ? FOR UPDATE", id).Scan(&oldRole, &oldActive)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.ErrNoRows
	}
	if err != nil {
		return err
	}
	newRole, newActive := oldRole, oldActive
	if in.Rol != nil {
		newRole = *in.Rol
	}
	if in.Activo != nil {
		newActive = *in.Activo
	}
	if err := protegerUltimoAdministrador(ctx, tx, oldRole, oldActive, newRole, newActive); err != nil {
		return err
	}

	sets := make([]string, 0, 9)
	args := make([]any, 0, 10)
	add := func(column string, value any) { sets = append(sets, column+" = ?"); args = append(args, value) }
	if in.Nombre != nil {
		add("nombre", strings.TrimSpace(*in.Nombre))
	}
	if in.ApellidoPaterno != nil {
		add("apellido_paterno", strings.TrimSpace(*in.ApellidoPaterno))
	}
	if in.ApellidoMaterno != nil {
		add("apellido_materno", strings.TrimSpace(*in.ApellidoMaterno))
	}
	if in.Email != nil {
		add("email", *in.Email)
	}
	if in.NombreUsuario != nil {
		add("nombre_usuario", nullableText(*in.NombreUsuario))
	}
	if in.Telefono != nil {
		add("telefono", nullableText(*in.Telefono))
	}
	if in.Rol != nil {
		add("rol", *in.Rol)
	}
	if in.Activo != nil {
		add("activo", *in.Activo)
	}
	if in.EsAbogado != nil {
		add("es_abogado", *in.EsAbogado)
	}
	if len(sets) > 0 {
		args = append(args, id)
		if _, err := tx.ExecContext(ctx, "UPDATE usuarios SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...); err != nil {
			return err
		}
	}
	if in.EsAbogado != nil {
		if *in.EsAbogado {
			if in.PerfilProfesional != nil {
				if err := guardarPerfil(ctx, tx, id, in.PerfilProfesional, true); err != nil {
					return err
				}
			} else if _, err := tx.ExecContext(ctx, "UPDATE perfiles_profesionales SET activo = 1 WHERE usuario_id = ?", id); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, "UPDATE perfiles_profesionales SET activo = 0 WHERE usuario_id = ?", id); err != nil {
			return err
		}
	} else if in.PerfilProfesional != nil {
		if err := guardarPerfil(ctx, tx, id, in.PerfilProfesional, true); err != nil {
			return err
		}
	}
	return nil
}

func protegerUltimoAdministrador(ctx context.Context, tx *sql.Tx, oldRole string, oldActive bool, newRole string, newActive bool) error {
	if oldRole != RolAdmin || !oldActive || (newRole == RolAdmin && newActive) {
		return nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT id FROM usuarios WHERE rol = 'admin' AND activo = 1 FOR UPDATE")
	if err != nil {
		return err
	}
	count := 0
	for rows.Next() {
		count++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if count <= 1 {
		return errUltimoAdministrador
	}
	return nil
}

func nullableText(value string) any {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return nil
}

func perfilProfesionalHandler(db *sql.DB) http.HandlerFunc {
	return requerirRol(db, []string{RolAdmin}, func(w http.ResponseWriter, r *http.Request) {
		id := obtenerParametroID(r)
		switch r.Method {
		case http.MethodGet:
			perfil, err := obtenerPerfil(r.Context(), db, id)
			if err != nil {
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al consultar el perfil profesional")
				return
			}
			if perfil == nil {
				responderError(w, http.StatusNotFound, "PROFILE_NOT_FOUND", "Perfil profesional no encontrado")
				return
			}
			responderJSON(w, http.StatusOK, perfil)
		case http.MethodPut:
			r.Body = http.MaxBytesReader(w, r.Body, 1<<15)
			var p PerfilProfesional
			if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
				responderError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON inválido o mal formado")
				return
			}
			if message := validarPerfil(p); message != "" {
				responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", message)
				return
			}
			tx, err := db.BeginTx(r.Context(), nil)
			if err != nil {
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo iniciar la operación")
				return
			}
			defer tx.Rollback()
			var exists bool
			err = tx.QueryRowContext(r.Context(), "SELECT es_abogado FROM usuarios WHERE id = ? FOR UPDATE", id).Scan(&exists)
			if errors.Is(err, sql.ErrNoRows) {
				responderError(w, http.StatusNotFound, "USER_NOT_FOUND", "Usuario no encontrado")
				return
			}
			if err != nil {
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Error al verificar el usuario")
				return
			}
			if err := guardarPerfil(r.Context(), tx, id, &p, true); err != nil {
				if isDuplicateKey(err) {
					responderError(w, http.StatusConflict, "PROFESSIONAL_PROFILE_CONFLICT", "La cédula profesional ya está registrada")
					return
				}
				log.Printf("auth: error al actualizar perfil profesional: %v", err)
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo actualizar el perfil profesional")
				return
			}
			if _, err := tx.ExecContext(r.Context(), "UPDATE usuarios SET es_abogado = 1 WHERE id = ?", id); err != nil {
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo guardar el perfil")
				return
			}
			if err := tx.Commit(); err != nil {
				responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo guardar el perfil")
				return
			}
			responderJSON(w, http.StatusOK, p)
		default:
			responderError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Método no permitido")
		}
	})
}

func restablecerPasswordHandler(db *sql.DB) http.HandlerFunc {
	return requerirRol(db, []string{RolAdmin}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			responderError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Método no permitido")
			return
		}
		id := obtenerParametroID(r)
		r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
		var in struct {
			PasswordTemporal string `json:"password_temporal"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			responderError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON inválido o mal formado")
			return
		}
		if utf8.RuneCountInString(in.PasswordTemporal) < 12 {
			responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "La contraseña temporal debe tener al menos 12 caracteres")
			return
		}
		hash, err := HashPassword(in.PasswordTemporal)
		if err != nil {
			log.Printf("auth: error al hashear contraseña temporal: %v", err)
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo procesar la contraseña")
			return
		}
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo iniciar la operación")
			return
		}
		defer tx.Rollback()
		result, err := tx.ExecContext(r.Context(), "UPDATE usuarios SET password_hash = ? WHERE id = ?", hash, id)
		if err != nil {
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo restablecer la contraseña")
			return
		}
		count, err := result.RowsAffected()
		if err != nil || count == 0 {
			responderError(w, http.StatusNotFound, "USER_NOT_FOUND", "Usuario no encontrado")
			return
		}
		if _, err := tx.ExecContext(r.Context(), "DELETE FROM sesiones WHERE usuario_id = ?", id); err != nil {
			responderError(w, http.StatusInternalServerError, "SESSION_REVOCATION_FAILED", "No se pudo invalidar las sesiones activas")
			return
		}
		if err := tx.Commit(); err != nil {
			responderError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "No se pudo restablecer la contraseña")
			return
		}
		responderJSON(w, http.StatusOK, map[string]string{"mensaje": "Contraseña temporal actualizada; todas las sesiones anteriores fueron invalidadas"})
	})
}

func protegerEscriturasAdmin(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			siguiente.ServeHTTP(w, r)
			return
		}

		origen := strings.TrimSpace(r.Header.Get("Origin"))
		if origen != "" {
			permitido := false
			for _, candidato := range strings.Split(config.Get("CORS_ORIGINS", "http://127.0.0.1:5500,http://localhost:5500,http://localhost:5173,http://127.0.0.1:5173,http://localhost:3000,http://127.0.0.1:3000"), ",") {
				if strings.TrimSpace(candidato) == origen {
					permitido = true
					break
				}
			}
			if !permitido {
				responderError(w, http.StatusForbidden, "INVALID_ORIGIN", "Origen de solicitud no permitido")
				return
			}
		} else if _, err := r.Cookie(nombreCookie); err == nil {
			responderError(w, http.StatusForbidden, "MISSING_ORIGIN", "Se requiere un origen válido para esta operación")
			return
		}

		tipo, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.EqualFold(tipo, "application/json") {
			responderError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "El contenido debe ser application/json")
			return
		}

		siguiente.ServeHTTP(w, r)
	})
}

func registrarRutasGestionUsuarios(mux *http.ServeMux, db *sql.DB) {
	mux.Handle("/api/v1/admin/users", protegerEscriturasAdmin(usuarioGestionHandler(db)))
	mux.Handle("/api/v1/admin/users/", protegerEscriturasAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/users/"), "/")
		parts := strings.Split(path, "/")
		r.SetPathValue("id", parts[0])
		switch {
		case len(parts) == 1:
			usuarioGestionPorID(db).ServeHTTP(w, r)
		case len(parts) == 2 && parts[1] == "professional-profile":
			perfilProfesionalHandler(db).ServeHTTP(w, r)
		case len(parts) == 2 && parts[1] == "password-reset":
			restablecerPasswordHandler(db).ServeHTTP(w, r)
		case len(parts) == 2 && (parts[1] == "role" || parts[1] == "status"):
			if r.Method != http.MethodPatch {
				responderError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Método no permitido")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
			var in map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				responderError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON inválido o mal formado")
				return
			}
			field := "rol"
			if parts[1] == "status" {
				field = "activo"
			}
			value, ok := in[field]
			if !ok {
				responderError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Falta el valor requerido")
				return
			}
			r.Method = http.MethodPatch
			payload, err := json.Marshal(map[string]json.RawMessage{field: value})
			if err != nil {
				responderError(w, http.StatusBadRequest, "INVALID_JSON", "Cuerpo JSON inválido o mal formado")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(payload))
			usuarioGestionPorID(db).ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})))
}

func isDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}
