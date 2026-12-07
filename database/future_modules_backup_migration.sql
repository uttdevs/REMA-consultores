-- =====================================================================
-- Backup / Migración independiente de módulos futuros planificados
-- Requiere el esquema maestro UUID vigente de database/rema_consultores_F.sql.
-- Contiene tablas que aún no tienen módulo implementado en el backend Go,
-- preservadas para futura implementación y adaptadas a usuarios(id) CHAR(36).
-- =====================================================================

USE `rema_consultores`;

CREATE TABLE IF NOT EXISTS `oficinas` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `ciudad` VARCHAR(80) NOT NULL,
  `direccion` VARCHAR(255) NULL,
  `telefono` VARCHAR(20) NULL,
  `correo` VARCHAR(150) NULL,
  `horario` VARCHAR(150) NULL,
  `mapa_url` VARCHAR(255) NULL,
  `activo` TINYINT(1) NOT NULL DEFAULT 1
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `servicios` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `nombre` VARCHAR(100) NOT NULL,
  `slug` VARCHAR(120) NOT NULL,
  `descripcion` TEXT NULL,
  `icono` VARCHAR(80) NULL,
  `orden` INT NOT NULL DEFAULT 0,
  `activo` TINYINT(1) NOT NULL DEFAULT 1,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY `uq_servicios_slug` (`slug`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `servicio_items` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `servicio_id` INT NOT NULL,
  `texto` VARCHAR(200) NOT NULL,
  `orden` INT NOT NULL DEFAULT 0,
  KEY `idx_servicio_items` (`servicio_id`, `orden`),
  CONSTRAINT `fk_servicio_items_servicio`
    FOREIGN KEY (`servicio_id`) REFERENCES `servicios` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `citas` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `usuario_id` CHAR(36) NULL,
  `nombre` VARBINARY(512) NOT NULL,
  `correo` VARBINARY(768) NOT NULL,
  `correo_hash` CHAR(64) NOT NULL,
  `telefono` VARBINARY(128) NULL,
  `servicio_id` INT NOT NULL,
  `oficina_id` INT NULL,
  `modalidad` ENUM('presencial', 'en_linea') NOT NULL,
  `fecha_hora` DATETIME NOT NULL,
  `duracion_minutos` INT NOT NULL DEFAULT 60,
  `fecha_fin` DATETIME GENERATED ALWAYS AS (`fecha_hora` + INTERVAL `duracion_minutos` MINUTE) PERSISTENT,
  `estado` ENUM('pendiente', 'confirmada', 'cancelada', 'completada') NOT NULL DEFAULT 'pendiente',
  `notas` MEDIUMBLOB NULL,
  `acepta_privacidad` TINYINT(1) NOT NULL DEFAULT 0,
  `acepta_privacidad_en` DATETIME NULL,
  `slot_key` VARCHAR(40) NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY `uq_citas_slot` (`slot_key`),
  KEY `idx_citas_fecha` (`fecha_hora`),
  KEY `idx_citas_rango` (`fecha_hora`, `fecha_fin`),
  KEY `idx_citas_estado_fecha` (`estado`, `fecha_hora`),
  KEY `idx_citas_correo_hash` (`correo_hash`),
  KEY `idx_citas_usuario` (`usuario_id`),
  KEY `idx_citas_servicio` (`servicio_id`),
  KEY `idx_citas_oficina` (`oficina_id`),
  CONSTRAINT `chk_citas_oficina_presencial`
    CHECK (`modalidad` <> 'presencial' OR `oficina_id` IS NOT NULL),
  CONSTRAINT `chk_citas_duracion`
    CHECK (`duracion_minutos` BETWEEN 15 AND 480),
  CONSTRAINT `chk_citas_privacidad`
    CHECK (`acepta_privacidad` = 0 OR `acepta_privacidad_en` IS NOT NULL),
  CONSTRAINT `fk_citas_oficina`
    FOREIGN KEY (`oficina_id`) REFERENCES `oficinas` (`id`),
  CONSTRAINT `fk_citas_servicio`
    FOREIGN KEY (`servicio_id`) REFERENCES `servicios` (`id`),
  CONSTRAINT `fk_citas_usuario`
    FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `solicitudes_privacidad` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `tipo` ENUM('acceso', 'rectificacion', 'cancelacion', 'oposicion') NOT NULL,
  `nombre` VARBINARY(512) NOT NULL,
  `correo` VARBINARY(768) NOT NULL,
  `correo_hash` CHAR(64) NOT NULL,
  `detalle` MEDIUMBLOB NULL,
  `estado` ENUM('recibida', 'en_proceso', 'resuelta', 'rechazada') NOT NULL DEFAULT 'recibida',
  `atendido_por` CHAR(36) NULL,
  `atendido_en` DATETIME NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY `idx_solicitudes_estado` (`estado`, `created_at`),
  KEY `idx_solicitudes_correo_hash` (`correo_hash`),
  KEY `idx_solicitudes_atendido_por` (`atendido_por`),
  CONSTRAINT `fk_solicitudes_atendido_por`
    FOREIGN KEY (`atendido_por`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `bitacora` (
  `id` BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `usuario_id` CHAR(36) NULL,
  `accion` VARCHAR(50) NOT NULL,
  `tabla` VARCHAR(60) NULL,
  `registro_id` VARCHAR(36) NULL,
  `detalle` JSON NULL,
  `ip` VARCHAR(45) NULL,
  `user_agent` VARCHAR(255) NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY `idx_bitacora_usuario` (`usuario_id`),
  KEY `idx_bitacora_fecha` (`created_at`),
  KEY `idx_bitacora_tabla_registro` (`tabla`, `registro_id`),
  CONSTRAINT `fk_bitacora_usuario`
    FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `tokens_usuario` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `usuario_id` CHAR(36) NOT NULL,
  `tipo` ENUM('recuperar_password') NOT NULL DEFAULT 'recuperar_password',
  `token_hash` CHAR(64) NOT NULL,
  `expira_en` DATETIME NOT NULL,
  `usado_en` DATETIME NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY `uq_tokens_hash` (`token_hash`),
  KEY `idx_tokens_usuario_tipo` (`usuario_id`, `tipo`),
  KEY `idx_tokens_expira` (`expira_en`),
  CONSTRAINT `fk_tokens_usuario`
    FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `configuracion_sitio` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `clave` VARCHAR(100) NOT NULL,
  `valor` TEXT NULL,
  `descripcion` VARCHAR(200) NULL,
  `actualizado_por` CHAR(36) NULL,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY `uq_config_clave` (`clave`),
  KEY `idx_config_actualizado_por` (`actualizado_por`),
  CONSTRAINT `fk_config_actualizado_por`
    FOREIGN KEY (`actualizado_por`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `redes_sociales` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `nombre` VARCHAR(50) NOT NULL,
  `url` VARCHAR(255) NOT NULL,
  `icono` VARCHAR(80) NULL,
  `orden` INT NOT NULL DEFAULT 0,
  `activo` TINYINT(1) NOT NULL DEFAULT 1
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `valores_agregados` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `titulo` VARCHAR(120) NOT NULL,
  `descripcion` TEXT NULL,
  `orden` INT NOT NULL DEFAULT 0,
  `activo` TINYINT(1) NOT NULL DEFAULT 1
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE EVENT IF NOT EXISTS `ev_limpiar_tokens`
  ON SCHEDULE EVERY 1 DAY
  DO DELETE FROM `tokens_usuario` WHERE `expira_en` < NOW() - INTERVAL 1 DAY OR `usado_en` IS NOT NULL;
