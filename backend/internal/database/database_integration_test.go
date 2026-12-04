package database

import (
	"context"
	"os"
	"testing"
	"time"

	"rema-backend/internal/config"
)

func TestDatabaseIntegrationReadOnlyConnection(t *testing.T) {
	if os.Getenv("DB_INTEGRATION_TESTS") != "1" {
		t.Skip("define DB_INTEGRATION_TESTS=1 to check the configured database")
	}
	if err := config.Cargar(); err != nil {
		t.Fatal("no se pudo cargar la configuración local")
	}
	db, err := Abrir()
	if err != nil {
		t.Fatal("no se pudo conectar a MySQL/MariaDB con la configuración actual")
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var result int
	if err := db.QueryRowContext(ctx, "SELECT 1").Scan(&result); err != nil {
		t.Fatal("falló la consulta SQL de solo lectura")
	}
	if result != 1 {
		t.Fatal("la consulta SQL de solo lectura devolvió un resultado inesperado")
	}
}
