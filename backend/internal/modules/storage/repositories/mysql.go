package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"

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
			usuario_nombre VARCHAR(512) NULL,
			accion ENUM('subida','descarga','eliminacion') NOT NULL,
			archivo_id CHAR(36) NOT NULL,
			archivo_nombre VARCHAR(255) NULL,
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
	if err := r.ensureActivitySnapshots(ctx); err != nil {
		return fmt.Errorf("no se pudo verificar la estructura historica de actividad: %w", err)
	}
	return nil
}

// ensureActivitySnapshots upgrades installations created before activity names
// were persisted. CREATE TABLE IF NOT EXISTS deliberately does not alter an
// existing table, so this check is required for upgrades as well as fresh
// installations. It is idempotent and does not remove or rewrite event keys.
func (r *MySQLRepository) ensureActivitySnapshots(ctx context.Context) error {
	columns := []struct {
		name string
		ddl  string
	}{
		{name: "usuario_nombre", ddl: "ALTER TABLE storage_actividad ADD COLUMN usuario_nombre VARCHAR(512) NULL"},
		{name: "archivo_nombre", ddl: "ALTER TABLE storage_actividad ADD COLUMN archivo_nombre VARCHAR(255) NULL"},
	}
	for _, column := range columns {
		var exists bool
		if err := r.db.QueryRowContext(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM information_schema.columns
				WHERE table_schema=DATABASE() AND table_name='storage_actividad' AND column_name=?
			)`, column.name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := r.db.ExecContext(ctx, column.ddl); err != nil {
				return err
			}
		}
	}

	// Backfill only missing/placeholder snapshots. Existing snapshots remain
	// authoritative, which preserves historical names across later renames.
	_, err := r.db.ExecContext(ctx, `
		UPDATE storage_actividad AS a
		LEFT JOIN usuarios AS u ON u.id=a.usuario_id
		LEFT JOIN storage_archivos AS f ON f.id=a.archivo_id
		SET
			a.usuario_nombre=COALESCE(
				CASE WHEN NULLIF(TRIM(a.usuario_nombre),'') IS NOT NULL
					AND TRIM(a.usuario_nombre) NOT IN ('Usuario no disponible','Nombre no disponible')
					THEN a.usuario_nombre END,
				NULLIF(TRIM(CONCAT_WS(' ', NULLIF(TRIM(u.nombre),''),
					NULLIF(TRIM(u.apellido_paterno),''), NULLIF(TRIM(u.apellido_materno),''))),''),
				'Usuario no disponible'),
			a.archivo_nombre=COALESCE(
				CASE WHEN NULLIF(TRIM(a.archivo_nombre),'') IS NOT NULL
					AND TRIM(a.archivo_nombre) NOT IN ('Nombre no disponible','Archivo eliminado (nombre no disponible)')
					THEN a.archivo_nombre END,
				NULLIF(TRIM(f.nombre),''),
				CASE WHEN a.accion='eliminacion' THEN 'Archivo eliminado (nombre no disponible)'
					ELSE 'Nombre no disponible' END)
		WHERE a.usuario_nombre IS NULL OR TRIM(a.usuario_nombre)=''
			OR TRIM(a.usuario_nombre) IN ('Usuario no disponible','Nombre no disponible')
			OR a.archivo_nombre IS NULL OR TRIM(a.archivo_nombre)=''
			OR TRIM(a.archivo_nombre) IN ('Nombre no disponible','Archivo eliminado (nombre no disponible)')`)
	return err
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
func (r *MySQLRepository) ListContent(ctx context.Context, folderID, ownerID *string) ([]domain.Carpeta, []domain.Archivo, error) {
	folderWhere := "c.carpeta_padre_id IS NULL"
	folderArgs := []any{}
	if folderID != nil {
		folderWhere = "c.carpeta_padre_id=?"
		folderArgs = append(folderArgs, *folderID)
	}
	if ownerID != nil {
		folderWhere += " AND c.subido_por=?"
		folderArgs = append(folderArgs, *ownerID)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT c.id,c.nombre,c.carpeta_padre_id,c.subido_por,c.creado_en FROM storage_carpetas c WHERE `+folderWhere+` ORDER BY c.nombre`, folderArgs...)
	if err != nil {
		return nil, nil, err
	}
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
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}

	fileWhere := "f.carpeta_padre_id IS NULL AND f.estado='disponible' AND COALESCE(f.eliminacion_estado,'')<>'pendiente'"
	fileArgs := []any{}
	if folderID != nil {
		fileWhere = "f.carpeta_padre_id=? AND f.estado='disponible' AND COALESCE(f.eliminacion_estado,'')<>'pendiente'"
		fileArgs = append(fileArgs, *folderID)
	}
	if ownerID != nil {
		fileWhere += " AND f.subido_por=?"
		fileArgs = append(fileArgs, *ownerID)
	}
	rows, err = r.db.QueryContext(ctx, `SELECT f.id,f.nombre,f.carpeta_padre_id,f.tamano_bytes,f.mime_type,f.subido_por,f.creado_en FROM storage_archivos f WHERE `+fileWhere+` ORDER BY f.nombre`, fileArgs...)
	if err != nil {
		return nil, nil, err
	}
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
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}
	return folders, files, nil
}

// ListAvailableFiles devuelve los metadatos de todos los archivos disponibles.
func (r *MySQLRepository) ListAvailableFiles(ctx context.Context) ([]domain.Archivo, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id,nombre,carpeta_padre_id,tamano_bytes,mime_type,subido_por,creado_en
		 FROM storage_archivos
		 WHERE estado='disponible' AND COALESCE(eliminacion_estado,'')<>'pendiente'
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
	if err := rows.Err(); err != nil {
		return nil, err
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

// DeletePendingFile compensa una subida que no pudo obtener su URL prefirmada.
func (r *MySQLRepository) DeletePendingFile(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM storage_archivos WHERE id=? AND estado='pendiente'`, id)
	return err
}

// BeginPendingUploadCancellation conserva el registro hasta que expire la URL PUT prefirmada.
func (r *MySQLRepository) BeginPendingUploadCancellation(ctx context.Context, usuarioID, id string, fecha time.Time) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE storage_archivos SET estado='eliminado',eliminado_en=?,eliminacion_estado='pendiente',eliminacion_error=NULL
		 WHERE id=? AND subido_por=? AND estado='pendiente'`,
		fecha, id, usuarioID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}

	var state, owner string
	var deletionState sql.NullString
	err = r.db.QueryRowContext(ctx,
		`SELECT estado,subido_por,eliminacion_estado FROM storage_archivos WHERE id=?`, id).
		Scan(&state, &owner, &deletionState)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if owner == usuarioID && state == "eliminado" && deletionState.Valid && deletionState.String == "pendiente" {
		return nil
	}
	return ErrFileNotPending
}

// ListExpiredPendingUploadCleanup obtiene subidas pendientes expiradas y cancelaciones por reintentar.
func (r *MySQLRepository) ListExpiredPendingUploadCleanup(ctx context.Context, cutoff, retryCutoff time.Time) ([]domain.ArchivoInterno, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id,nombre,carpeta_padre_id,tamano_bytes,mime_type,subido_por,storage_key,proveedor,estado,eliminacion_estado,creado_en,eliminado_en
		 FROM storage_archivos
		 WHERE (estado='pendiente' AND creado_en<=?)
		    OR (estado='eliminado' AND eliminacion_estado='pendiente' AND creado_en<=?
		        AND (eliminado_en IS NULL OR eliminado_en<=?))
		 ORDER BY COALESCE(eliminado_en,creado_en) ASC LIMIT 100`, cutoff, cutoff, retryCutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	files := make([]domain.ArchivoInterno, 0)
	for rows.Next() {
		var file domain.ArchivoInterno
		var parent sql.NullString
		var size sql.NullInt64
		var mime sql.NullString
		var deletionState sql.NullString
		var deleted sql.NullTime
		if err := rows.Scan(&file.ID, &file.Nombre, &parent, &size, &mime, &file.SubidoPor, &file.StorageKey, &file.Proveedor, &file.Estado, &deletionState, &file.CreadoEn, &deleted); err != nil {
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
		if deletionState.Valid {
			file.EliminacionEstado = deletionState.String
		}
		if deleted.Valid {
			file.EliminadoEn = &deleted.Time
		}
		files = append(files, file)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return files, nil
}

func (r *MySQLRepository) MarkPendingUploadCancellationError(ctx context.Context, id, diagnostic string, attemptedAt time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE storage_archivos SET eliminacion_error=?,eliminado_en=? WHERE id=? AND estado='eliminado' AND eliminacion_estado='pendiente'`,
		diagnostic, attemptedAt, id)
	return err
}

func (r *MySQLRepository) MarkPendingUploadCancellationAttempt(ctx context.Context, id string, attemptedAt time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE storage_archivos SET eliminacion_error=NULL,eliminado_en=? WHERE id=? AND estado='eliminado' AND eliminacion_estado='pendiente'`,
		attemptedAt, id)
	return err
}

func (r *MySQLRepository) CompletePendingUploadCancellation(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx,
		`DELETE FROM storage_archivos WHERE id=? AND estado='eliminado' AND eliminacion_estado='pendiente'`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM storage_archivos WHERE id=?)`, id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrFileNotDeletable
	}
	return nil
}

// GetFile obtiene metadatos internos por identificador.
func (r *MySQLRepository) GetFile(ctx context.Context, id string) (*domain.ArchivoInterno, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id,nombre,carpeta_padre_id,tamano_bytes,mime_type,subido_por,storage_key,proveedor,estado,eliminacion_estado,creado_en,eliminado_en FROM storage_archivos WHERE id=?`, id)
	var f domain.ArchivoInterno
	var parent sql.NullString
	var size sql.NullInt64
	var mime sql.NullString
	var deletionState sql.NullString
	var deleted sql.NullTime
	if err := row.Scan(&f.ID, &f.Nombre, &parent, &size, &mime, &f.SubidoPor, &f.StorageKey, &f.Proveedor, &f.Estado, &deletionState, &f.CreadoEn, &deleted); err != nil {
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
	if deletionState.Valid {
		f.EliminacionEstado = deletionState.String
	}
	if deleted.Valid {
		f.EliminadoEn = &deleted.Time
	}

	f.Tipo = "archivo"
	return &f, nil
}

// BeginFileDeletion deja un estado recuperable antes de modificar el objeto remoto.
func (r *MySQLRepository) BeginFileDeletion(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx,
		`UPDATE storage_archivos SET eliminacion_estado='pendiente',eliminacion_error=NULL WHERE id=? AND estado='disponible'`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}

	var state string
	err = r.db.QueryRowContext(ctx, `SELECT estado FROM storage_archivos WHERE id=?`, id).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && state == "eliminado") {
		return nil
	}
	if err != nil {
		return err
	}
	if state != "disponible" {
		return ErrFileNotDeletable
	}
	return nil
}

// MarkFileDeletionError conserva el fallo con un diagnóstico previamente sanitizado.
func (r *MySQLRepository) MarkFileDeletionError(ctx context.Context, id, diagnostic string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE storage_archivos SET eliminacion_estado='fallido',eliminacion_error=? WHERE id=? AND estado='disponible' AND eliminacion_estado='pendiente'`,
		diagnostic, id)
	return err
}

// CompleteFileDeletion actualiza el archivo y registra su actividad atómicamente.
func (r *MySQLRepository) CompleteFileDeletion(ctx context.Context, usuarioID, id string, fecha time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var state, fileName string
	var pendingState sql.NullString
	err = tx.QueryRowContext(ctx,
		`SELECT estado,eliminacion_estado,nombre FROM storage_archivos WHERE id=? FOR UPDATE`, id).
		Scan(&state, &pendingState, &fileName)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrFileNotDeletable
	}
	if err != nil {
		return err
	}
	if state == "eliminado" {
		return tx.Commit()
	}
	if state != "disponible" || !pendingState.Valid || pendingState.String != "pendiente" {
		return ErrFileNotDeletable
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE storage_archivos SET estado='eliminado',eliminado_en=?,eliminacion_estado='completado',eliminacion_error=NULL WHERE id=?`,
		fecha, id); err != nil {
		return err
	}
	if err := insertActivity(ctx, tx, usuarioID, "eliminacion", id, fileName, fecha); err != nil {
		return err
	}
	return tx.Commit()
}

// ConfirmFileUpload actualiza el archivo y registra su actividad en una sola transaccion.
func (r *MySQLRepository) ConfirmFileUpload(ctx context.Context, usuarioID, id string, fecha time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `UPDATE storage_archivos SET estado='disponible' WHERE id=? AND subido_por=? AND estado='pendiente'`, id, usuarioID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		var state string
		err := tx.QueryRowContext(ctx, `SELECT estado FROM storage_archivos WHERE id=? AND subido_por=? FOR UPDATE`, id, usuarioID).Scan(&state)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && state != "disponible") {
			return ErrFileNotPending
		}
		if err != nil {
			return err
		}
		return tx.Commit()
	}

	var fileName string
	if err := tx.QueryRowContext(ctx, `SELECT nombre FROM storage_archivos WHERE id=? AND subido_por=?`, id, usuarioID).Scan(&fileName); err != nil {
		return err
	}
	if err := insertActivity(ctx, tx, usuarioID, "subida", id, fileName, fecha); err != nil {
		return err
	}
	return tx.Commit()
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

// ListFilesInFolder retorna archivos no eliminados de una carpeta.
func (r *MySQLRepository) ListFilesInFolder(ctx context.Context, folderID *string) ([]domain.ArchivoInterno, error) {
	query := `SELECT id,nombre,carpeta_padre_id,tamano_bytes,mime_type,subido_por,storage_key,proveedor,estado,eliminacion_estado,creado_en,eliminado_en FROM storage_archivos WHERE estado<>?`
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
		var deletionState sql.NullString
		var deleted sql.NullTime
		if err := rows.Scan(&f.ID, &f.Nombre, &parent, &size, &mime, &f.SubidoPor, &f.StorageKey, &f.Proveedor, &f.Estado, &deletionState, &f.CreadoEn, &deleted); err != nil {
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
		if deletionState.Valid {
			f.EliminacionEstado = deletionState.String
		}
		if deleted.Valid {
			f.EliminadoEn = &deleted.Time
		}
		files = append(files, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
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

// DeleteFolder desvincula metadatos ya eliminados y borra la carpeta en una transaccion.
func (r *MySQLRepository) DeleteFolder(ctx context.Context, id string, _ bool) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var hasContents bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM storage_carpetas WHERE carpeta_padre_id=?)
			OR EXISTS(SELECT 1 FROM storage_archivos WHERE carpeta_padre_id=? AND estado<>'eliminado')`,
		id, id).Scan(&hasContents); err != nil {
		return err
	}
	if hasContents {
		return ErrFolderNotEmpty
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE storage_archivos SET carpeta_padre_id=NULL WHERE carpeta_padre_id=? AND estado='eliminado'`, id); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM storage_carpetas WHERE id=?`, id)
	if err != nil {
		var mysqlErr *mysqlDriver.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1451 {
			return ErrFolderNotEmpty
		}
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// RegisterActivity registra una actividad con los nombres disponibles al momento del evento.
func (r *MySQLRepository) RegisterActivity(ctx context.Context, usuarioID, accion, archivoID, archivoNombre string, fecha time.Time) error {
	if accion != "subida" && accion != "descarga" && accion != "eliminacion" {
		return fmt.Errorf("tipo de actividad invalido")
	}
	return insertActivity(ctx, r.db, usuarioID, accion, archivoID, archivoNombre, fecha)
}

// ListActivity aplica filtros parametrizados y paginacion.
func (r *MySQLRepository) ListActivity(ctx context.Context, usuarioID, tipo string, page, limit int) ([]domain.Actividad, int64, error) {
	conditions := make([]string, 0)
	args := make([]any, 0)
	if usuarioID != "" {
		conditions = append(conditions, "a.usuario_id=?")
		args = append(args, usuarioID)
	}
	if tipo != "" {
		conditions = append(conditions, "a.accion=?")
		args = append(args, tipo)
	}
	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_actividad AS a`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * limit
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := r.db.QueryContext(ctx, `SELECT
		a.usuario_id,
		CASE
			WHEN NULLIF(TRIM(a.usuario_nombre), '') IS NOT NULL
				AND TRIM(a.usuario_nombre) NOT IN ('Usuario no disponible', 'Nombre no disponible')
			THEN a.usuario_nombre
			ELSE COALESCE(
				NULLIF(TRIM(CONCAT_WS(
					' ',
					NULLIF(TRIM(u.nombre), ''),
					NULLIF(TRIM(u.apellido_paterno), ''),
					NULLIF(TRIM(u.apellido_materno), '')
				)), ''),
				'Usuario no disponible'
			)
		END,
		a.accion,
		a.archivo_id,
		CASE
			WHEN NULLIF(TRIM(a.archivo_nombre), '') IS NOT NULL
				AND TRIM(a.archivo_nombre) NOT IN ('Nombre no disponible', 'Archivo eliminado (nombre no disponible)')
			THEN a.archivo_nombre
			ELSE COALESCE(
				NULLIF(TRIM(f.nombre), ''),
				CASE
					WHEN a.accion = 'eliminacion' THEN 'Archivo eliminado (nombre no disponible)'
					ELSE 'Nombre no disponible'
				END
			)
		END,
		a.fecha
	FROM storage_actividad AS a
	LEFT JOIN usuarios AS u ON u.id = a.usuario_id
	LEFT JOIN storage_archivos AS f ON f.id = a.archivo_id`+where+` ORDER BY a.fecha DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]domain.Actividad, 0)
	for rows.Next() {
		var item domain.Actividad
		if err := rows.Scan(&item.UsuarioID, &item.UsuarioNombre, &item.Accion, &item.ArchivoID, &item.ArchivoNombre, &item.Fecha); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

type activitySQLExecutor interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func insertActivity(ctx context.Context, executor activitySQLExecutor, usuarioID, accion, archivoID, archivoNombre string, fecha time.Time) error {
	var nombre, apellidoPaterno, apellidoMaterno sql.NullString
	if err := executor.QueryRowContext(ctx,
		`SELECT nombre,apellido_paterno,apellido_materno FROM usuarios WHERE id=?`, usuarioID).
		Scan(&nombre, &apellidoPaterno, &apellidoMaterno); err != nil {
		return fmt.Errorf("no se pudo obtener el nombre del usuario de actividad: %w", err)
	}
	usuarioNombre := activityUserDisplayName(nombre.String, apellidoPaterno.String, apellidoMaterno.String)
	if usuarioNombre == "Nombre no disponible" {
		return fmt.Errorf("no se puede registrar actividad: el usuario no tiene nombre descriptivo")
	}
	if strings.TrimSpace(archivoNombre) == "" {
		return fmt.Errorf("no se puede registrar actividad: no se obtuvo el nombre original del archivo")
	}
	_, err := executor.ExecContext(ctx,
		`INSERT INTO storage_actividad (usuario_id,usuario_nombre,accion,archivo_id,archivo_nombre,fecha) VALUES (?,?,?,?,?,?)`,
		usuarioID, usuarioNombre, accion, archivoID, archivoNombre, fecha)
	return err
}

func activityUserDisplayName(nombre, apellidoPaterno, apellidoMaterno string) string {
	parts := make([]string, 0, 3)
	for _, part := range []string{nombre, apellidoPaterno, apellidoMaterno} {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "Nombre no disponible"
	}
	return strings.Join(parts, " ")
}

func activityFileDisplayName(accion, archivoNombre string) string {
	if strings.TrimSpace(archivoNombre) != "" {
		return archivoNombre
	}
	if accion == "eliminacion" {
		return "Archivo eliminado (nombre no disponible)"
	}
	return "Nombre no disponible"
}
