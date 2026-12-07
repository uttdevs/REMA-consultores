-- =====================================================================
-- REMA Consultores - Esquema Maestro de Base de Datos (MySQL / MariaDB)
-- Módulos activos:
--   - Autenticación, sesiones, usuarios y perfiles profesionales (RF-04)
--   - Contacto con datos cifrados en aplicación (RF-02)
--   - Almacenamiento privado en Cloudflare R2 (RF-08, RF-09, RF-10)
--   - Blog / Artículos y adjuntos (RF-03, RF-05, RF-07)
-- =====================================================================

CREATE DATABASE IF NOT EXISTS `rema_consultores`
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

USE `rema_consultores`;

SET SQL_MODE = "NO_AUTO_VALUE_ON_ZERO";
SET time_zone = "+00:00";

-- ---------------------------------------------------------------------
-- 1. Usuarios, perfiles profesionales y sesiones (RF-04)
-- ---------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS `usuarios` (
  `id` CHAR(36) NOT NULL PRIMARY KEY,
  `nombre` VARCHAR(150) NOT NULL,
  `apellido_paterno` VARCHAR(100) NULL,
  `apellido_materno` VARCHAR(100) NULL,
  `email` VARCHAR(191) NOT NULL,
  `nombre_usuario` VARCHAR(80) NULL,
  `telefono` VARCHAR(20) NULL,
  `password_hash` VARCHAR(255) NOT NULL,
  `rol` ENUM('admin', 'editor', 'empleado') NOT NULL DEFAULT 'editor',
  `activo` TINYINT(1) NOT NULL DEFAULT 1,
  `es_abogado` TINYINT(1) NOT NULL DEFAULT 0,
  `creado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE INDEX `uq_usuarios_email` (`email`),
  UNIQUE INDEX `uq_usuarios_nombre_usuario` (`nombre_usuario`),
  INDEX `idx_usuarios_rol` (`rol`),
  INDEX `idx_usuarios_activo` (`activo`),
  INDEX `idx_usuarios_creado` (`creado_en`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- La profesión y sus datos no afectan los permisos definidos por usuarios.rol.
CREATE TABLE IF NOT EXISTS `perfiles_profesionales` (
  `usuario_id` CHAR(36) NOT NULL PRIMARY KEY,
  `cedula_profesional` VARCHAR(50) NOT NULL,
  `especialidad` VARCHAR(150) NOT NULL,
  `area_practica` VARCHAR(150) NOT NULL,
  `descripcion` TEXT NULL,
  `anos_experiencia` SMALLINT UNSIGNED NULL,
  `fotografia_url` VARCHAR(1024) NULL,
  `activo` TINYINT(1) NOT NULL DEFAULT 1,
  `creado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `actualizado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE INDEX `uq_perfiles_profesionales_cedula` (`cedula_profesional`),
  INDEX `idx_perfiles_profesionales_activo` (`activo`),
  CONSTRAINT `fk_perfiles_profesionales_usuario`
    FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `sesiones` (
  `id` VARCHAR(128) NOT NULL PRIMARY KEY,
  `usuario_id` CHAR(36) NOT NULL,
  `ip` VARCHAR(45) NOT NULL DEFAULT '',
  `user_agent` VARCHAR(500) NOT NULL DEFAULT '',
  `creado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `ultimo_acceso` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `expira_en` DATETIME NOT NULL,
  INDEX `idx_sesiones_usuario` (`usuario_id`),
  INDEX `idx_sesiones_expira` (`expira_en`),
  CONSTRAINT `fk_sesiones_usuario`
    FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------------------
-- 2. Mensajes de contacto (RF-02) - PII cifrada con AES-256-GCM
-- ---------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS `mensajes_contacto` (
  `id` INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `nombre` VARBINARY(512) NOT NULL,
  `empresa` VARBINARY(600) NULL,
  `telefono` VARBINARY(128) NULL,
  `correo` VARBINARY(768) NOT NULL,
  `correo_hash` CHAR(64) NOT NULL,
  `asunto` VARBINARY(768) NOT NULL,
  `mensaje` MEDIUMBLOB NOT NULL,
  `key_version` TINYINT UNSIGNED NOT NULL DEFAULT 1,
  `acepta_privacidad` TINYINT(1) NOT NULL DEFAULT 0,
  `acepta_privacidad_en` DATETIME NULL,
  `estado` ENUM('nuevo', 'leido', 'atendido') NOT NULL DEFAULT 'nuevo',
  `atendido_por` CHAR(36) NULL,
  `atendido_en` DATETIME NULL,
  `creado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX `idx_mensajes_estado` (`estado`, `creado_en`),
  INDEX `idx_mensajes_correo_hash` (`correo_hash`),
  INDEX `idx_mensajes_atendido_por` (`atendido_por`),
  INDEX `idx_mensajes_creado` (`creado_en`),
  CONSTRAINT `chk_mensajes_privacidad`
    CHECK (`acepta_privacidad` = 0 OR `acepta_privacidad_en` IS NOT NULL),
  CONSTRAINT `fk_mensajes_atendido_por`
    FOREIGN KEY (`atendido_por`) REFERENCES `usuarios` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------------------
-- 3. Almacenamiento privado en Cloudflare R2 (RF-08, RF-09, RF-10)
-- ---------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS `storage_carpetas` (
  `id` CHAR(36) NOT NULL PRIMARY KEY,
  `nombre` VARCHAR(255) NOT NULL,
  `carpeta_padre_id` CHAR(36) NULL,
  `subido_por` CHAR(36) NOT NULL,
  `creado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX `idx_storage_carpetas_padre` (`carpeta_padre_id`),
  INDEX `idx_storage_carpetas_usuario` (`subido_por`),
  CONSTRAINT `fk_storage_carpetas_padre`
    FOREIGN KEY (`carpeta_padre_id`) REFERENCES `storage_carpetas` (`id`) ON DELETE RESTRICT,
  CONSTRAINT `fk_storage_carpetas_usuario`
    FOREIGN KEY (`subido_por`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `storage_archivos` (
  `id` CHAR(36) NOT NULL PRIMARY KEY,
  `nombre` VARCHAR(255) NOT NULL,
  `carpeta_padre_id` CHAR(36) NULL,
  `tamano_bytes` BIGINT UNSIGNED NULL,
  `mime_type` VARCHAR(255) NULL,
  `subido_por` CHAR(36) NOT NULL,
  `storage_key` VARCHAR(1024) NOT NULL,
  `proveedor` VARCHAR(32) NOT NULL DEFAULT 'cloudflare_r2',
  `estado` ENUM('pendiente', 'disponible', 'eliminado') NOT NULL DEFAULT 'pendiente',
  `creado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `eliminado_en` DATETIME NULL,
  `eliminacion_estado` VARCHAR(32) NULL,
  `eliminacion_error` TEXT NULL,
  INDEX `idx_storage_archivos_key` (`storage_key`(255)),
  INDEX `idx_storage_archivos_padre` (`carpeta_padre_id`),
  INDEX `idx_storage_archivos_usuario` (`subido_por`),
  INDEX `idx_storage_archivos_estado` (`estado`),
  CONSTRAINT `fk_storage_archivos_padre`
    FOREIGN KEY (`carpeta_padre_id`) REFERENCES `storage_carpetas` (`id`) ON DELETE RESTRICT,
  CONSTRAINT `fk_storage_archivos_usuario`
    FOREIGN KEY (`subido_por`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `storage_actividad` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  `usuario_id` CHAR(36) NOT NULL,
  `usuario_nombre` VARCHAR(512) NULL,
  `accion` ENUM('subida', 'descarga', 'eliminacion') NOT NULL,
  `archivo_id` CHAR(36) NOT NULL,
  `archivo_nombre` VARCHAR(255) NULL,
  `fecha` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  INDEX `idx_storage_actividad_usuario` (`usuario_id`),
  INDEX `idx_storage_actividad_accion` (`accion`),
  INDEX `idx_storage_actividad_fecha` (`fecha`),
  CONSTRAINT `fk_storage_actividad_usuario`
    FOREIGN KEY (`usuario_id`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------------------
-- 4. Blog / Artículos y archivos adjuntos (RF-03, RF-05, RF-07)
-- ---------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS `articles` (
  `id` CHAR(36) NOT NULL PRIMARY KEY,
  `slug` VARCHAR(160) NOT NULL,
  `title` VARCHAR(160) NOT NULL,
  `subtitle` VARCHAR(500) NOT NULL,
  `content` MEDIUMTEXT NOT NULL,
  `cover_file_id` CHAR(36) NULL,
  `status` ENUM('draft', 'published') NOT NULL DEFAULT 'draft',
  `author_id` CHAR(36) NOT NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `published_at` DATETIME NULL,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE INDEX `uq_articles_slug` (`slug`),
  INDEX `idx_articles_status_published` (`status`, `published_at`),
  CONSTRAINT `fk_articles_author`
    FOREIGN KEY (`author_id`) REFERENCES `usuarios` (`id`) ON DELETE RESTRICT,
  CONSTRAINT `fk_articles_cover`
    FOREIGN KEY (`cover_file_id`) REFERENCES `storage_archivos` (`id`) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `article_archivos` (
  `article_id` CHAR(36) NOT NULL,
  `archivo_id` CHAR(36) NOT NULL,
  `posicion` INT UNSIGNED NOT NULL DEFAULT 0,
  `creado_en` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`article_id`, `archivo_id`),
  INDEX `idx_article_archivos_archivo` (`archivo_id`),
  CONSTRAINT `fk_article_archivos_article`
    FOREIGN KEY (`article_id`) REFERENCES `articles` (`id`) ON DELETE CASCADE,
  CONSTRAINT `fk_article_archivos_file`
    FOREIGN KEY (`archivo_id`) REFERENCES `storage_archivos` (`id`) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ---------------------------------------------------------------------
-- 5. Semilla: Usuario Administrador Inicial
-- Correo: admin@remaconsultores.com
-- Contraseña temporal: Admin1234#
-- Hash generado con Argon2id (m=65536, t=1, p=2)
-- NOTA: El backend también creará automáticamente este administrador si la
-- tabla 'usuarios' se encuentra vacía al iniciar.
-- ---------------------------------------------------------------------
INSERT IGNORE INTO `usuarios` (`id`, `nombre`, `email`, `password_hash`, `rol`, `activo`, `creado_en`, `actualizado_en`)
VALUES (
  'a0000000-0000-4000-8000-000000000001',
  'Administrador REMA',
  'admin@remaconsultores.com',
  '$argon2id$v=19$m=65536,t=1,p=2$B5dYn4hK1PzJ8wQ2tLv8mA$w8E6sU2jL5P9rT3vX1bN8qM4yK0hF7eD2aZ9cW3vS1u',
  'admin',
  1,
  NOW(),
  NOW()
);
