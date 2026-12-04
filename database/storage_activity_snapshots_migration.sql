-- Migration: persist descriptive actor and file names in storage_actividad.
-- Prerequisites: storage_actividad/storage_archivos exist and usuarios has
-- nombre, apellido_paterno, and apellido_materno columns.
-- Take a backup before applying. This migration only adds nullable columns and
-- fills missing/blank snapshots; it does not overwrite existing nonblank values.
-- Historical backfill can use only the current user/file names; prior renames
-- or profile-name changes were not stored with the original activity event.

SET @activity_user_name_exists = (
  SELECT COUNT(*)
  FROM information_schema.columns
  WHERE table_schema = DATABASE()
    AND table_name = 'storage_actividad'
    AND column_name = 'usuario_nombre'
);
SET @activity_user_name_ddl = IF(
  @activity_user_name_exists = 0,
  'ALTER TABLE storage_actividad ADD COLUMN usuario_nombre VARCHAR(512) NULL',
  'SELECT 1'
);
PREPARE add_activity_user_name FROM @activity_user_name_ddl;
EXECUTE add_activity_user_name;
DEALLOCATE PREPARE add_activity_user_name;

SET @activity_file_name_exists = (
  SELECT COUNT(*)
  FROM information_schema.columns
  WHERE table_schema = DATABASE()
    AND table_name = 'storage_actividad'
    AND column_name = 'archivo_nombre'
);
SET @activity_file_name_ddl = IF(
  @activity_file_name_exists = 0,
  'ALTER TABLE storage_actividad ADD COLUMN archivo_nombre VARCHAR(255) NULL',
  'SELECT 1'
);
PREPARE add_activity_file_name FROM @activity_file_name_ddl;
EXECUTE add_activity_file_name;
DEALLOCATE PREPARE add_activity_file_name;

UPDATE storage_actividad AS a
LEFT JOIN usuarios AS u ON u.id = a.usuario_id
LEFT JOIN storage_archivos AS f ON f.id = a.archivo_id
SET
  a.usuario_nombre = COALESCE(
    CASE
      WHEN NULLIF(TRIM(a.usuario_nombre), '') IS NOT NULL
        AND TRIM(a.usuario_nombre) NOT IN ('Usuario no disponible', 'Nombre no disponible')
      THEN a.usuario_nombre
    END,
    NULLIF(TRIM(CONCAT_WS(
      ' ',
      NULLIF(TRIM(u.nombre), ''),
      NULLIF(TRIM(u.apellido_paterno), ''),
      NULLIF(TRIM(u.apellido_materno), '')
    )), ''),
    'Usuario no disponible'
  ),
  a.archivo_nombre = COALESCE(
    CASE
      WHEN NULLIF(TRIM(a.archivo_nombre), '') IS NOT NULL
        AND TRIM(a.archivo_nombre) NOT IN ('Nombre no disponible', 'Archivo eliminado (nombre no disponible)')
      THEN a.archivo_nombre
    END,
    CASE WHEN NULLIF(TRIM(f.nombre), '') IS NOT NULL THEN f.nombre END,
    CASE
      WHEN a.accion = 'eliminacion' THEN 'Archivo eliminado (nombre no disponible)'
      ELSE 'Nombre no disponible'
    END
  )
WHERE
  a.usuario_nombre IS NULL
  OR TRIM(a.usuario_nombre) = ''
  OR TRIM(a.usuario_nombre) IN ('Usuario no disponible', 'Nombre no disponible')
  OR a.archivo_nombre IS NULL
  OR TRIM(a.archivo_nombre) = ''
  OR TRIM(a.archivo_nombre) IN ('Nombre no disponible', 'Archivo eliminado (nombre no disponible)');

-- Rollback after deploying the previous backend version:
--   ALTER TABLE storage_actividad
--     DROP COLUMN archivo_nombre,
--     DROP COLUMN usuario_nombre;
-- This removes only the snapshots; back up/export them first if they must be retained.
