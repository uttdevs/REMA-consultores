-- =====================================================================
-- Migración incremental: cifrado y metadatos en mensajes_contacto
-- Para bases existentes creadas antes del esquema unificado de
-- database/rema_consultores_F.sql. Idempotente y segura: no borra filas.
--
-- Nota: los registros previos en texto plano quedarán con key_version = 0
-- y correo_hash vacío hasta ejecutar un re-cifrado explícito.
-- =====================================================================

SET @mc_has_correo_hash = (
  SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND column_name = 'correo_hash'
);
SET @mc_sql = IF(@mc_has_correo_hash = 0,
  "ALTER TABLE mensajes_contacto ADD COLUMN correo_hash CHAR(64) NOT NULL DEFAULT '' AFTER correo",
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @mc_has_key_version = (
  SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND column_name = 'key_version'
);
SET @mc_sql = IF(@mc_has_key_version = 0,
  'ALTER TABLE mensajes_contacto ADD COLUMN key_version TINYINT UNSIGNED NOT NULL DEFAULT 0 AFTER mensaje',
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @mc_has_estado = (
  SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND column_name = 'estado'
);
SET @mc_sql = IF(@mc_has_estado = 0,
  "ALTER TABLE mensajes_contacto ADD COLUMN estado ENUM('nuevo', 'leido', 'atendido') NOT NULL DEFAULT 'nuevo' AFTER acepta_privacidad_en",
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @mc_has_atendido_por = (
  SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND column_name = 'atendido_por'
);
SET @mc_sql = IF(@mc_has_atendido_por = 0,
  'ALTER TABLE mensajes_contacto ADD COLUMN atendido_por CHAR(36) NULL AFTER estado',
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @mc_has_atendido_en = (
  SELECT COUNT(*) FROM information_schema.columns
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND column_name = 'atendido_en'
);
SET @mc_sql = IF(@mc_has_atendido_en = 0,
  'ALTER TABLE mensajes_contacto ADD COLUMN atendido_en DATETIME NULL AFTER atendido_por',
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

-- Retirar índice heredado sobre correo plano antes de convertir a VARBINARY(768)
SET @mc_has_old_correo_idx = (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND index_name = 'idx_contacto_correo'
);
SET @mc_sql = IF(@mc_has_old_correo_idx > 0,
  'ALTER TABLE mensajes_contacto DROP INDEX idx_contacto_correo',
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

ALTER TABLE `mensajes_contacto`
  MODIFY COLUMN `nombre` VARBINARY(512) NOT NULL,
  MODIFY COLUMN `empresa` VARBINARY(600) NULL,
  MODIFY COLUMN `telefono` VARBINARY(128) NULL,
  MODIFY COLUMN `correo` VARBINARY(768) NOT NULL,
  MODIFY COLUMN `asunto` VARBINARY(768) NOT NULL,
  MODIFY COLUMN `mensaje` MEDIUMBLOB NOT NULL;

SET @mc_has_hash_idx = (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND index_name = 'idx_mensajes_correo_hash'
);
SET @mc_sql = IF(@mc_has_hash_idx = 0,
  'ALTER TABLE mensajes_contacto ADD INDEX idx_mensajes_correo_hash (correo_hash)',
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @mc_has_estado_idx = (
  SELECT COUNT(*) FROM information_schema.statistics
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND index_name = 'idx_mensajes_estado'
);
SET @mc_sql = IF(@mc_has_estado_idx = 0,
  'ALTER TABLE mensajes_contacto ADD INDEX idx_mensajes_estado (estado, creado_en)',
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;

SET @mc_has_fk = (
  SELECT COUNT(*) FROM information_schema.table_constraints
  WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND constraint_name = 'fk_mensajes_atendido_por'
);
SET @mc_sql = IF(@mc_has_fk = 0,
  'ALTER TABLE mensajes_contacto ADD CONSTRAINT fk_mensajes_atendido_por FOREIGN KEY (atendido_por) REFERENCES usuarios (id) ON DELETE SET NULL',
  'SELECT 1');
PREPARE stmt FROM @mc_sql; EXECUTE stmt; DEALLOCATE PREPARE stmt;
