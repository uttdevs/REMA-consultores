package contacto

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"
)

func TestContactoCifradoRoundTripYBlindIndex(t *testing.T) {
	keyHex := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	t.Setenv(contactoKeyEnvVar, keyHex)
	t.Setenv(contactoHashKeyEnvVar, "")

	claves, err := contactoCargarClaves()
	if err != nil {
		t.Fatalf("no se pudieron cargar las claves hex: %v", err)
	}

	// Verificar tamaño máximo en UTF-8 multibyte (ej. 120 caracteres 'á' = 240 bytes + 28B GCM <= 600B)
	casos := []struct {
		nombre string
		texto  string
		maxCol int
	}{
		{"nombre", strings.Repeat("á", contactoMaxNombre), 512},
		{"empresa", strings.Repeat("é", contactoMaxEmpresa), 600},
		{"telefono", "+52 229 387 8119", 128},
		{"correo", "usuario.ejemplo+test@remaconsultores.com", 768},
		{"asunto", strings.Repeat("ñ", contactoMaxAsunto), 768},
		{"mensaje", strings.Repeat("ó", contactoMaxMensaje), 65535},
	}

	for _, c := range casos {
		cifrado1, err := claves.cifrar(c.texto)
		if err != nil {
			t.Fatalf("%s: error al cifrar: %v", c.nombre, err)
		}
		cifrado2, err := claves.cifrar(c.texto)
		if err != nil {
			t.Fatalf("%s: error al cifrar segunda vez: %v", c.nombre, err)
		}
		if bytes.Equal(cifrado1, cifrado2) {
			t.Fatalf("%s: dos cifrados del mismo texto produjeron el mismo resultado", c.nombre)
		}
		if bytes.Contains(cifrado1, []byte(c.texto)) {
			t.Fatalf("%s: el texto plano apareció dentro del blob cifrado", c.nombre)
		}
		if len(cifrado1) > c.maxCol {
			t.Fatalf("%s: tamaño cifrado %d excede límite de columna %d", c.nombre, len(cifrado1), c.maxCol)
		}

		plano, err := claves.descifrar(cifrado1)
		if err != nil {
			t.Fatalf("%s: error al descifrar: %v", c.nombre, err)
		}
		if plano != c.texto {
			t.Fatalf("%s: texto descifrado distinto al original", c.nombre)
		}

		alterado := append([]byte(nil), cifrado1...)
		alterado[len(alterado)-1] ^= 0xff
		if _, err := claves.descifrar(alterado); err == nil {
			t.Fatalf("%s: debió fallar la autenticación GCM al alterar bytes", c.nombre)
		}
	}

	opcional, err := claves.cifrarOpcional("")
	if err != nil || opcional != nil {
		t.Fatalf("cifrarOpcional vacío debe devolver nil sin error, got len=%d err=%v", len(opcional), err)
	}

	h1 := claves.hashCorreo("  Cliente@Empresa.COM ")
	h2 := claves.hashCorreo("cliente@empresa.com")
	if len(h1) != 64 || h1 != h2 {
		t.Fatalf("hashCorreo debe ser determinista de 64 hex chars: %q vs %q", h1, h2)
	}
	if _, err := hex.DecodeString(h1); err != nil {
		t.Fatalf("hashCorreo no es hex válido: %v", err)
	}
}

func TestContactoClavesBase64YErrores(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i + 1)
	}
	t.Setenv(contactoKeyEnvVar, base64.StdEncoding.EncodeToString(raw))

	if _, err := contactoCargarClaves(); err != nil {
		t.Fatalf("debió aceptar clave base64 de 32 bytes: %v", err)
	}

	t.Setenv(contactoKeyEnvVar, "")
	if _, err := contactoCargarClaves(); err == nil {
		t.Fatalf("debió fallar si CONTACT_ENCRYPTION_KEY está vacía")
	}

	t.Setenv(contactoKeyEnvVar, "clave-corta")
	if _, err := contactoCargarClaves(); err == nil {
		t.Fatalf("debió fallar si CONTACT_ENCRYPTION_KEY es inválida")
	}
}

func TestContactoHandlerFallaSinClaveCifrado(t *testing.T) {
	t.Setenv(contactoKeyEnvVar, "")
	h := contactoHandler(nil)

	body := `{"nombre":"Ana Pérez","correo":"ana@ejemplo.com","asunto":"Asesoría","mensaje":"Hola REMA","acepta_privacidad":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/contacto", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("se esperaba 500 sin clave de cifrado, se obtuvo %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestContactoMariaDBIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("CONTACT_TEST_DSN"))
	if dsn == "" {
		t.Skip("define CONTACT_TEST_DSN apuntando a una base local *_test para validar contacto contra MariaDB")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("error abriendo conexión: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("error conectando a MariaDB: %v", err)
	}

	var dbName string
	if err := db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&dbName); err != nil || !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("la base de pruebas debe terminar en _test, se obtuvo %q (err=%v)", dbName, err)
	}

	_, _ = db.ExecContext(ctx, "DROP TABLE IF EXISTS mensajes_contacto")
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS usuarios (id CHAR(36) NOT NULL PRIMARY KEY) ENGINE=InnoDB`); err != nil {
		t.Fatalf("no se pudo crear tabla usuarios mínima: %v", err)
	}

	keyHex := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	t.Setenv(contactoKeyEnvVar, keyHex)
	t.Setenv("SMTP_HOST", "")

	mux := http.NewServeMux()
	RegistrarRutas(mux, db)

	body := `{"nombre":"Sofía Martínez","empresa":"REMA Test S.A.","telefono":"+52 229 387 8119","correo":"Sofia.Test@Empresa.COM","asunto":"Auditoría fiscal","mensaje":"Necesitamos asesoría corporativa.\nGracias.","acepta_privacidad":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/contacto", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:54321"
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("se esperaba 201 Created, se obtuvo %d (%s)", rec.Code, rec.Body.String())
	}

	var nombreBlob, empresaBlob, telBlob, correoBlob, asuntoBlob, msgBlob []byte
	var correoHash string
	var keyVersion uint8
	var acepta bool
	err = db.QueryRowContext(ctx,
		`SELECT nombre, empresa, telefono, correo, correo_hash, asunto, mensaje, key_version, acepta_privacidad
		 FROM mensajes_contacto ORDER BY id DESC LIMIT 1`,
	).Scan(&nombreBlob, &empresaBlob, &telBlob, &correoBlob, &correoHash, &asuntoBlob, &msgBlob, &keyVersion, &acepta)
	if err != nil {
		t.Fatalf("error leyendo fila guardada: %v", err)
	}

	if keyVersion != 1 || !acepta {
		t.Fatalf("metadatos inesperados: keyVersion=%d acepta=%v", keyVersion, acepta)
	}
	if bytes.Contains(nombreBlob, []byte("Sofía")) || bytes.Contains(correoBlob, []byte("Empresa")) || bytes.Contains(msgBlob, []byte("corporativa")) {
		t.Fatalf("se encontraron fragmentos en texto plano dentro de la BD")
	}

	claves, err := contactoCargarClaves()
	if err != nil {
		t.Fatalf("error cargando claves: %v", err)
	}
	if got, _ := claves.descifrar(nombreBlob); got != "Sofía Martínez" {
		t.Fatalf("nombre descifrado inesperado: %q", got)
	}
	if got, _ := claves.descifrar(empresaBlob); got != "REMA Test S.A." {
		t.Fatalf("empresa descifrada inesperada: %q", got)
	}
	if got, _ := claves.descifrar(telBlob); got != "+52 229 387 8119" {
		t.Fatalf("teléfono descifrado inesperado: %q", got)
	}
	if got, _ := claves.descifrar(correoBlob); got != "Sofia.Test@Empresa.COM" {
		t.Fatalf("correo descifrado inesperado: %q", got)
	}
	if got, _ := claves.descifrar(asuntoBlob); got != "Auditoría fiscal" {
		t.Fatalf("asunto descifrado inesperado: %q", got)
	}
	if got, _ := claves.descifrar(msgBlob); got != "Necesitamos asesoría corporativa.\nGracias." {
		t.Fatalf("mensaje descifrado inesperado: %q", got)
	}
	if want := claves.hashCorreo("sofia.test@empresa.com"); correoHash != want {
		t.Fatalf("correo_hash inesperado: got=%q want=%q", correoHash, want)
	}
}
