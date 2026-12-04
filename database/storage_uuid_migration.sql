-- Migracion del modulo privado de almacenamiento.
-- No modifica ni elimina tablas ajenas. Ejecutar una sola vez.

CREATE TABLE IF NOT EXISTS storage_carpetas (
  id CHAR(36) NOT NULL PRIMARY KEY,
  nombre VARCHAR(255) NOT NULL,
  carpeta_padre_id CHAR(36) NULL,
  subido_por CHAR(36) NOT NULL,
  creado_en DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_storage_carpetas_padre (carpeta_padre_id),
  INDEX idx_storage_carpetas_usuario (subido_por),
  CONSTRAINT fk_storage_carpetas_padre FOREIGN KEY (carpeta_padre_id) REFERENCES storage_carpetas(id) ON DELETE RESTRICT,
  CONSTRAINT fk_storage_carpetas_usuario FOREIGN KEY (subido_por) REFERENCES usuarios(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS storage_archivos (
  id CHAR(36) NOT NULL PRIMARY KEY,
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
  INDEX idx_storage_archivos_key (storage_key(255)),
  INDEX idx_storage_archivos_padre (carpeta_padre_id),
  INDEX idx_storage_archivos_usuario (subido_por),
  INDEX idx_storage_archivos_estado (estado),
  CONSTRAINT fk_storage_archivos_padre FOREIGN KEY (carpeta_padre_id) REFERENCES storage_carpetas(id) ON DELETE RESTRICT,
  CONSTRAINT fk_storage_archivos_usuario FOREIGN KEY (subido_por) REFERENCES usuarios(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS storage_actividad (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  usuario_id CHAR(36) NOT NULL,
  usuario_nombre VARCHAR(512) NULL,
  accion ENUM('subida','descarga','eliminacion') NOT NULL,
  archivo_id CHAR(36) NOT NULL,
  archivo_nombre VARCHAR(255) NULL,
  fecha DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX idx_storage_actividad_usuario (usuario_id),
  INDEX idx_storage_actividad_accion (accion),
  INDEX idx_storage_actividad_fecha (fecha),
  CONSTRAINT fk_storage_actividad_usuario FOREIGN KEY (usuario_id) REFERENCES usuarios(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
