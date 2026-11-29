package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"rema-backend/internal/modules/storage/domain"
)

// MySQLRepository implementa StorageRepository usando MySQL/MariaDB mediante consultas parametrizadas.
type MySQLRepository struct {
	db *sql.DB
}

// NewMySQL crea un repositorio que reutiliza el pool de base de datos existente.
func NewMySQL(db *sql.DB) *MySQLRepository {
	return &MySQLRepository{db: db}
}

// CreateTables crea las tablas exclusivas del modulo sin modificar tablas ajenas.
func (r *MySQLRepository) CreateTables(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS storage_carpetas (
			id CHAR(36) NOT NULL PRIMARY KEY,
			nombre VARCHAR(255) NOT NULL,
			carpeta_padre_id CHAR(36) NULL,
			subido_por CHAR(36) NOT NULL,
			creado_en DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			INDEX idx_storage_carpetas_padre (carpeta_padre_id),
			INDEX idx_storage_carpetas_usuario (subido_por),
			CONSTRAINT fk_storage_carpetas_padre FOREIGN KEY (carpeta_padre_id) REFERENCES storage_carpetas(id) ON DELETE RESTRICT,
			CONSTRAINT fk_storage_carpetas_usuario FOREIGN KEY (subido_por) REFERENCES usuarios(id) ON DELETE RESTRICT
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS storage_archivos (
			id CHAR(36) NOT NULL,
			nombre VARCHAR(255) NOT NULL,
			carpeta_padre_id CHAR(36) NULL,
			tamano_bytes BIGINT UNSIGNED NULL,
			mime_type VARCHAR(255) NULL,
			subido_por CHAR(36) NOT NULL,
			storage_key VARCHAR(1024) NOT NULL,
			proveedor VARCHAR(32) NOT NULL DEFAULT 'cloudflare_r2',
			estado ENUM('pendiente','disponible','eliminado') NOT NULL DEFAULT 'pendiente',
			creado_en DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			eliminado_en DATETIME NULL,
			eliminacion_estado VARCHAR(32) NULL,
			eliminacion_error TEXT NULL,
			PRIMARY KEY (id),
			INDEX idx_storage_archivos_key (storage_key(255)),
			INDEX idx_storage_archivos_padre (carpeta_padre_id),
			INDEX idx_storage_archivos_usuario (subido_por),
			INDEX idx_storage_archivos_estado (estado),
			CONSTRAINT fk_storage_archivos_padre FOREIGN KEY (carpeta_padre_id) REFERENCES storage_carpetas(id) ON DELETE RESTRICT,
			CONSTRAINT fk_storage_archivos_usuario FOREIGN KEY (subido_por) REFERENCES usuarios(id) ON DELETE RESTRICT
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS storage_actividad (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
			usuario_id CHAR(36) NOT NULL,
			accion ENUM('subida','descarga','eliminacion') NOT NULL,
			archivo_id CHAR(36) NOT NULL,
			fecha DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (id),
			INDEX idx_storage_actividad_usuario (usuario_id),
			INDEX idx_storage_actividad_accion (accion),
			INDEX idx_storage_actividad_fecha (fecha),
			CONSTRAINT fk_storage_actividad_usuario FOREIGN KEY (usuario_id) REFERENCES usuarios(id) ON DELETE RESTRICT
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
	for _, statement := range statements {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("no se pudo crear la estructura de almacenamiento: %w", err)
		}
	}
	return nil
}

// CreateFolder inserta una carpeta y sus metadatos.
func (r *MySQLRepository) CreateFolder(ctx context.Context, folder *domain.Carpeta) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO storage_carpetas (id,nombre,carpeta_padre_id,subido_por) VALUES (?,?,?,?)`,
		folder.ID, folder.Nombre, folder.CarpetaPadreID, folder.SubidoPor)
	return err
}

// GetFolder obtiene una carpeta por identificador.
func (r *MySQLRepository) GetFolder(ctx context.Context, id string) (*domain.Carpeta, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id,nombre,carpeta_padre_id,subido_por,creado_en FROM storage_carpetas WHERE id=?`, id)
	var folder domain.Carpeta
	var parent sql.NullString
	if err := row.Scan(&folder.ID, &folder.Nombre, &parent, &folder.SubidoPor, &folder.CreadoEn); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if parent.Valid {
		folder.CarpetaPadreID = &parent.String
	}
	folder.Tipo = "carpeta"
	return &folder, nil
}

// ListContent consulta carpetas y archivos visibles dentro de una carpeta.
func (r *MySQLRepository) ListContent(ctx context.Context, folderID *string) ([]domain.Carpeta, []domain.Archivo, error) {
	where := "c.carpeta_padre_id IS NULL"
	args := []any{}
	if folderID != nil {
		where = "c.carpeta_padre_id=?"
		args = append(args, *folderID)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT c.id,c.nombre,c.carpeta_padre_id,c.subido_por,c.creado_en FROM storage_carpetas c WHERE `+where+` ORDER BY c.nombre`, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	folders := make([]domain.Carpeta, 0)
	for rows.Next() {
		var f domain.Carpeta
		var parent sql.NullString
		if err := rows.Scan(&f.ID, &f.Nombre, &parent, &f.SubidoPor, &f.CreadoEn); err != nil {
			return nil, nil, err
		}
		if parent.Valid {
			f.CarpetaPadreID = &parent.String
		}
		f.Tipo = "carpeta"
		folders = append(folders, f)
	}

	where = "f.carpeta_padre_id IS NULL"
	args = []any{}
	if folderID != nil {
		where = "f.carpeta_padre_id=?"
		args = append(args, *folderID)
	}
	rows, err = r.db.QueryContext(ctx, `SELECT f.id,f.nombre,f.carpeta_padre_id,f.tamano_bytes,f.mime_type,f.subido_por,f.creado_en FROM storage_archivos f WHERE `+where+` AND f.estado<>? ORDER BY f.nombre`, append(args, "eliminado")...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	files := make([]domain.Archivo, 0)
	for rows.Next() {
		var f domain.Archivo
		var parent sql.NullString
		var size sql.NullInt64
		var mime sql.NullString
		if err := rows.Scan(&f.ID, &f.Nombre, &parent, &size, &mime, &f.SubidoPor, &f.CreadoEn); err != nil {
			return nil, nil, err
		}
		if parent.Valid {
			f.CarpetaPadreID = &parent.String
		}
		if size.Valid {
			f.TamanoBytes = &size.Int64
		}
		if mime.Valid {
			f.MIMEType = &mime.String
		}
		f.Tipo = "archivo"
		files = append(files, f)
	}
	return folders, files, nil
}

// ListAvailableFiles devuelve los metadatos de todos los archivos disponibles.
func (r *MySQLRepository) ListAvailableFiles(ctx context.Context) ([]domain.Archivo, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id,nombre,carpeta_padre_id,tamano_bytes,mime_type,subido_por,creado_en
		 FROM storage_archivos
		 WHERE estado='disponible'
		 ORDER BY creado_en DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := make([]domain.Archivo, 0)
	for rows.Next() {
		var file domain.Archivo
		var parent sql.NullString
		var size sql.NullInt64
		var mime sql.NullString
		if err := rows.Scan(&file.ID, &file.Nombre, &parent, &size, &mime, &file.SubidoPor, &file.CreadoEn); err != nil {
			return nil, err
		}
		if parent.Valid {
			file.CarpetaPadreID = &parent.String
		}
		if size.Valid {
			file.TamanoBytes = &size.Int64
		}
		if mime.Valid {
			file.MIMEType = &mime.String
		}
		file.Tipo = "archivo"
		files = append(files, file)
	}
	return files, nil
}

// CreateFile registra un archivo pendiente.
func (r *MySQLRepository) CreateFile(ctx context.Context, file *domain.ArchivoInterno) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO storage_archivos (id,nombre,carpeta_padre_id,tamano_bytes,mime_type,subido_por,storage_key,proveedor,estado) VALUES (?,?,?,?,?,?,?,?,?)`,
		file.ID, file.Nombre, file.CarpetaPadreID, file.TamanoBytes, file.MIMEType, file.SubidoPor, file.StorageKey, file.Proveedor, "pendiente")
	return err
}

// GetFile obtiene metadatos internos por identificador.
func (r *MySQLRepository) GetFile(ctx context.Context, id string) (*domain.ArchivoInterno, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id,nombre,carpeta_padre_id,tamano_bytes,mime_type,subido_por,storage_key,proveedor,estado,creado_en,eliminado_en FROM storage_archivos WHERE id=?`, id)
	var f domain.ArchivoInterno
	var parent sql.NullString
	var size sql.NullInt64
	var mime sql.NullString
	var deleted sql.NullTime
	if err := row.Scan(&f.ID, &f.Nombre, &parent, &size, &mime, &f.SubidoPor, &f.StorageKey, &f.Proveedor, &f.Estado, &f.CreadoEn, &deleted); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if parent.Valid {
		f.CarpetaPadreID = &parent.String
	}
	if size.Valid {
		f.TamanoBytes = &size.Int64
	}
	if mime.Valid {
		f.MIMEType = &mime.String
	}
	if deleted.Valid {
		f.EliminadoEn = &deleted.Time
	}
	f.Tipo = "archivo"
	return &f, nil
}

// MarkFileAvailable cambia un archivo pendiente a disponible tras la comprobacion HEAD.
func (r *MySQLRepository) MarkFileAvailable(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE storage_archivos SET estado='disponible' WHERE id=? AND estado='pendiente'`, id)
	return err
}

// UpdateFile renombra o mueve un archivo sin modificar su clave interna.
func (r *MySQLRepository) UpdateFile(ctx context.Context, id string, name *string, folderID *string, moveToRoot bool) (*domain.ArchivoInterno, error) {
	sets := make([]string, 0)
	args := make([]any, 0)
	if name != nil {
		sets = append(sets, "nombre=?")
		args = append(args, *name)
	}
	if folderID != nil {
		sets = append(sets, "carpeta_padre_id=?")
		args = append(args, *folderID)
	} else if moveToRoot {
		sets = append(sets, "carpeta_padre_id=NULL")
	}
	if len(sets) == 0 {
		return r.GetFile(ctx, id)
	}
	args = append(args, id)
	if _, err := r.db.ExecContext(ctx, `UPDATE storage_archivos SET `+strings.Join(sets, ",")+` WHERE id=? AND estado<>?`, append(args, "eliminado")...); err != nil {
		return nil, err
	}
	return r.GetFile(ctx, id)
}

// SoftDeleteFile registra el archivo como eliminado despues de una eliminacion exitosa en el proveedor.
func (r *MySQLRepository) SoftDeleteFile(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE storage_archivos SET estado='eliminado',eliminado_en=NOW(),eliminacion_estado='completado',eliminacion_error=NULL WHERE id=?`, id)
	return err
}

// ListFilesInFolder retorna archivos no eliminados de una carpeta.
func (r *MySQLRepository) ListFilesInFolder(ctx context.Context, folderID *string) ([]domain.ArchivoInterno, error) {
	query := `SELECT id,nombre,carpeta_padre_id,tamano_bytes,mime_type,subido_por,storage_key,proveedor,estado,creado_en,eliminado_en FROM storage_archivos WHERE estado<>?`
	args := []any{"eliminado"}
	if folderID == nil {
		query += ` AND carpeta_padre_id IS NULL`
	} else {
		query += ` AND carpeta_padre_id=?`
		args = append(args, *folderID)
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := make([]domain.ArchivoInterno, 0)
	for rows.Next() {
		var f domain.ArchivoInterno
		var parent sql.NullString
		var size sql.NullInt64
		var mime sql.NullString
		var deleted sql.NullTime
		if err := rows.Scan(&f.ID, &f.Nombre, &parent, &size, &mime, &f.SubidoPor, &f.StorageKey, &f.Proveedor, &f.Estado, &f.CreadoEn, &deleted); err != nil {
			return nil, err
		}
		if parent.Valid {
			f.CarpetaPadreID = &parent.String
		}
		if size.Valid {
			f.TamanoBytes = &size.Int64
		}
		if mime.Valid {
			f.MIMEType = &mime.String
		}
		if deleted.Valid {
			f.EliminadoEn = &deleted.Time
		}
		files = append(files, f)
	}
	return files, nil
}

// ListFolderDescendants obtiene todas las subcarpetas bajo una raiz.
func (r *MySQLRepository) ListFolderDescendants(ctx context.Context, rootID string) ([]domain.Carpeta, error) {
	result := make([]domain.Carpeta, 0)
	queue := []string{rootID}
	for len(queue) > 0 {
		parentID := queue[0]
		queue = queue[1:]
		rows, err := r.db.QueryContext(ctx,
			`SELECT id,nombre,carpeta_padre_id,subido_por,creado_en FROM storage_carpetas WHERE carpeta_padre_id=? ORDER BY creado_en,id`, parentID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var f domain.Carpeta
			var parent sql.NullString
			if err := rows.Scan(&f.ID, &f.Nombre, &parent, &f.SubidoPor, &f.CreadoEn); err != nil {
				rows.Close()
				return nil, err
			}
			if parent.Valid {
				f.CarpetaPadreID = &parent.String
			}
			f.Tipo = "carpeta"
			result = append(result, f)
			queue = append(queue, f.ID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return result, nil
}

// DeleteFolder elimina una carpeta; el borrado recursivo ya fue aplicado por el servicio.
func (r *MySQLRepository) DeleteFolder(ctx context.Context, id string, recursive bool) error {
	if !recursive {
		result, err := r.db.ExecContext(ctx, `DELETE FROM storage_carpetas WHERE id=?`, id)
		if err != nil {
			return err
		}
		n, _ := result.RowsAffected()
		if n == 0 {
			return sql.ErrNoRows
		}
		return nil
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM storage_carpetas WHERE id=?`, id)
	return err
}

// RegisterActivity registra subida, descarga o eliminacion sin almacenar URLs.
func (r *MySQLRepository) RegisterActivity(ctx context.Context, usuarioID, accion, archivoID string, fecha time.Time) error {
	if accion != "subida" && accion != "descarga" && accion != "eliminacion" {
		return fmt.Errorf("tipo de actividad invalido")
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO storage_actividad (usuario_id,accion,archivo_id,fecha) VALUES (?,?,?,?)`, usuarioID, accion, archivoID, fecha)
	return err
}

// ListActivity aplica filtros parametrizados y paginacion.
func (r *MySQLRepository) ListActivity(ctx context.Context, usuarioID, tipo string, page, limit int) ([]domain.Actividad, int64, error) {
	conditions := make([]string, 0)
	args := make([]any, 0)
	if usuarioID != "" {
		conditions = append(conditions, "usuario_id=?")
		args = append(args, usuarioID)
	}
	if tipo != "" {
		conditions = append(conditions, "accion=?")
		args = append(args, tipo)
	}
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_actividad`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * limit
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.db.QueryContext(ctx, `SELECT usuario_id,accion,archivo_id,fecha FROM storage_actividad`+where+` ORDER BY fecha DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]domain.Actividad, 0)
	for rows.Next() {
		var item domain.Actividad
		if err := rows.Scan(&item.UsuarioID, &item.Accion, &item.ArchivoID, &item.Fecha); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, nil
}
