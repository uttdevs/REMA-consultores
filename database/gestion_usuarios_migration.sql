-- Gestion de usuarios y perfiles profesionales.
-- Requiere el esquema UUID actual de database/rema_consultores_F.sql.
-- La aplicación aplica estos cambios de forma idempotente al iniciar.
-- Para una instalación manual en una base existente, ejecutar una sola vez.

ALTER TABLE usuarios
  ADD COLUMN apellido_paterno VARCHAR(100) NULL AFTER nombre,
  ADD COLUMN apellido_materno VARCHAR(100) NULL AFTER apellido_paterno,
  ADD COLUMN nombre_usuario VARCHAR(80) NULL,
  ADD COLUMN telefono VARCHAR(20) NULL,
  ADD COLUMN es_abogado TINYINT(1) NOT NULL DEFAULT 0,
  ADD UNIQUE INDEX uq_usuarios_nombre_usuario (nombre_usuario);

CREATE TABLE IF NOT EXISTS perfiles_profesionales (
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
  CONSTRAINT fk_perfiles_profesionales_usuario
    FOREIGN KEY (usuario_id) REFERENCES usuarios(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
