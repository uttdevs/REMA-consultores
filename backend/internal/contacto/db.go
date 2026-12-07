package contacto

// MÓDULO CONTACTO: guardado en la tabla mensajes_contacto.
//
// Anti inyección SQL: la consulta es FIJA y los datos del usuario viajan solo
// como parámetros (?). El driver los envía por separado (prepared statement),
// así que nunca se interpretan como SQL, sin importar lo que escriban.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strings"
	"time"
)

const contactoSQLInsertar = `
INSERT INTO mensajes_contacto
  (nombre, empresa, telefono, correo, correo_hash, asunto, mensaje, acepta_privacidad, acepta_privacidad_en)
VALUES
  (?, ?, ?, ?, ?, ?, ?, ?, IF(? = 1, NOW(), NULL))`

func contactoGuardar(ctx context.Context, db *sql.DB, in *contactoEntrada) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	acepta := 0
	if in.AceptaPrivacidad {
		acepta = 1
	}

	res, err := db.ExecContext(ctx, contactoSQLInsertar,
		in.Nombre,
		contactoNulo(in.Empresa),
		contactoNulo(in.Telefono),
		in.Correo,
		contactoHashCorreo(in.Correo),
		in.Asunto,
		in.Mensaje,
		acepta,
		acepta,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// contactoHashCorreo devuelve el SHA-256 del correo (sin espacios y en
// minúsculas) en hexadecimal: 64 caracteres, como pide la columna correo_hash.
func contactoHashCorreo(correo string) string {
	suma := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(correo))))
	return hex.EncodeToString(suma[:])
}

// contactoNulo guarda NULL (y no cadena vacía) en los campos opcionales.
func contactoNulo(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}