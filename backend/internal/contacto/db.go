package contacto

// MÓDULO CONTACTO: guardado cifrado en la tabla mensajes_contacto.
//
// Anti inyección SQL: la consulta es FIJA y los datos del usuario viajan solo
// como parámetros (?). Los campos personales se cifran en aplicación con
// AES-256-GCM y correo_hash almacena un HMAC-SHA256 normalizado.

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const contactoSQLInsertar = `
INSERT INTO mensajes_contacto
  (nombre, empresa, telefono, correo, correo_hash, asunto, mensaje, key_version, acepta_privacidad, acepta_privacidad_en)
VALUES
  (?, ?, ?, ?, ?, ?, ?, ?, ?, IF(? = 1, NOW(), NULL))`

// contactoCrearTablaSiNoExiste garantiza que mensajes_contacto exista y tenga las
// columnas binarias y de hash esperadas por el módulo de contacto.
func contactoCrearTablaSiNoExiste(ctx context.Context, db *sql.DB) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	ddl := `
	CREATE TABLE IF NOT EXISTS mensajes_contacto (
		id INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
		nombre VARBINARY(512) NOT NULL,
		empresa VARBINARY(600) NULL,
		telefono VARBINARY(128) NULL,
		correo VARBINARY(768) NOT NULL,
		correo_hash CHAR(64) NOT NULL,
		asunto VARBINARY(768) NOT NULL,
		mensaje MEDIUMBLOB NOT NULL,
		key_version TINYINT UNSIGNED NOT NULL DEFAULT 1,
		acepta_privacidad TINYINT(1) NOT NULL DEFAULT 0,
		acepta_privacidad_en DATETIME NULL,
		estado ENUM('nuevo', 'leido', 'atendido') NOT NULL DEFAULT 'nuevo',
		atendido_por CHAR(36) NULL,
		atendido_en DATETIME NULL,
		creado_en DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		INDEX idx_mensajes_estado (estado, creado_en),
		INDEX idx_mensajes_correo_hash (correo_hash),
		INDEX idx_mensajes_atendido_por (atendido_por),
		INDEX idx_mensajes_creado (creado_en),
		CONSTRAINT chk_mensajes_privacidad CHECK (acepta_privacidad = 0 OR acepta_privacidad_en IS NOT NULL),
		CONSTRAINT fk_mensajes_atendido_por FOREIGN KEY (atendido_por) REFERENCES usuarios(id) ON DELETE SET NULL
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`

	if _, err := db.ExecContext(ctx, ddl); err != nil {
		return fmt.Errorf("error al verificar/crear tabla mensajes_contacto: %w", err)
	}

	return contactoMigrarTablaExistente(ctx, db)
}

func contactoMigrarTablaExistente(ctx context.Context, db *sql.DB) error {
	columnas := []struct {
		nombre string
		ddl    string
	}{
		{"correo_hash", "ALTER TABLE mensajes_contacto ADD COLUMN correo_hash CHAR(64) NOT NULL DEFAULT '' AFTER correo"},
		{"key_version", "ALTER TABLE mensajes_contacto ADD COLUMN key_version TINYINT UNSIGNED NOT NULL DEFAULT 0 AFTER mensaje"},
		{"estado", "ALTER TABLE mensajes_contacto ADD COLUMN estado ENUM('nuevo', 'leido', 'atendido') NOT NULL DEFAULT 'nuevo' AFTER acepta_privacidad_en"},
		{"atendido_por", "ALTER TABLE mensajes_contacto ADD COLUMN atendido_por CHAR(36) NULL AFTER estado"},
		{"atendido_en", "ALTER TABLE mensajes_contacto ADD COLUMN atendido_en DATETIME NULL AFTER atendido_por"},
	}

	migrado := false
	for _, col := range columnas {
		var count int
		err := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM information_schema.columns
			 WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND column_name = ?`,
			col.nombre,
		).Scan(&count)
		if err != nil {
			return fmt.Errorf("comprobar columna %s en mensajes_contacto: %w", col.nombre, err)
		}
		if count == 0 {
			if _, err := db.ExecContext(ctx, col.ddl); err != nil {
				return fmt.Errorf("agregar columna %s en mensajes_contacto: %w", col.nombre, err)
			}
			migrado = true
		}
	}

	if migrado {
		var oldIdx int
		if err := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM information_schema.statistics
			 WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND index_name = 'idx_contacto_correo'`,
		).Scan(&oldIdx); err == nil && oldIdx > 0 {
			_, _ = db.ExecContext(ctx, "ALTER TABLE mensajes_contacto DROP INDEX idx_contacto_correo")
		}

		_, err := db.ExecContext(ctx, `ALTER TABLE mensajes_contacto
			MODIFY COLUMN nombre VARBINARY(512) NOT NULL,
			MODIFY COLUMN empresa VARBINARY(600) NULL,
			MODIFY COLUMN telefono VARBINARY(128) NULL,
			MODIFY COLUMN correo VARBINARY(768) NOT NULL,
			MODIFY COLUMN asunto VARBINARY(768) NOT NULL,
			MODIFY COLUMN mensaje MEDIUMBLOB NOT NULL`)
		if err != nil {
			return fmt.Errorf("convertir columnas de mensajes_contacto a binario: %w", err)
		}
	}

	var hashIdx int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM information_schema.statistics
		 WHERE table_schema = DATABASE() AND table_name = 'mensajes_contacto' AND index_name = 'idx_mensajes_correo_hash'`,
	).Scan(&hashIdx); err == nil && hashIdx == 0 {
		if _, err := db.ExecContext(ctx, "ALTER TABLE mensajes_contacto ADD INDEX idx_mensajes_correo_hash (correo_hash)"); err != nil {
			return fmt.Errorf("crear índice idx_mensajes_correo_hash: %w", err)
		}
	}

	return nil
}

func contactoGuardar(ctx context.Context, db *sql.DB, claves *contactoClaves, in *contactoEntrada) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if claves == nil {
		return 0, errClaveContactoFaltante
	}

	nombreCifrado, err := claves.cifrar(in.Nombre)
	if err != nil {
		return 0, fmt.Errorf("cifrar nombre: %w", err)
	}
	empresaCifrada, err := claves.cifrarOpcional(in.Empresa)
	if err != nil {
		return 0, fmt.Errorf("cifrar empresa: %w", err)
	}
	telefonoCifrado, err := claves.cifrarOpcional(in.Telefono)
	if err != nil {
		return 0, fmt.Errorf("cifrar telefono: %w", err)
	}
	correoCifrado, err := claves.cifrar(in.Correo)
	if err != nil {
		return 0, fmt.Errorf("cifrar correo: %w", err)
	}
	asuntoCifrado, err := claves.cifrar(in.Asunto)
	if err != nil {
		return 0, fmt.Errorf("cifrar asunto: %w", err)
	}
	mensajeCifrado, err := claves.cifrar(in.Mensaje)
	if err != nil {
		return 0, fmt.Errorf("cifrar mensaje: %w", err)
	}

	acepta := 0
	if in.AceptaPrivacidad {
		acepta = 1
	}

	res, err := db.ExecContext(ctx, contactoSQLInsertar,
		nombreCifrado,
		contactoBlobOpcional(empresaCifrada),
		contactoBlobOpcional(telefonoCifrado),
		correoCifrado,
		claves.hashCorreo(in.Correo),
		asuntoCifrado,
		mensajeCifrado,
		claves.version,
		acepta,
		acepta,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func contactoBlobOpcional(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}
