package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCargarFindsEnvBesideNearestGoModAndPreservesEnvironment(t *testing.T) {
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	moduleDir := t.TempDir()
	nestedDir := filepath.Join(moduleDir, "cmd", "api")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte("module test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(moduleDir, ".env"), []byte("REMA_CONFIG_TEST_FROM_FILE=file\nREMA_CONFIG_TEST_PRECEDENCE=file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	prior, hadPrior := os.LookupEnv("REMA_CONFIG_TEST_FROM_FILE")
	t.Cleanup(func() {
		if hadPrior {
			_ = os.Setenv("REMA_CONFIG_TEST_FROM_FILE", prior)
		} else {
			_ = os.Unsetenv("REMA_CONFIG_TEST_FROM_FILE")
		}
	})
	t.Setenv("REMA_CONFIG_TEST_PRECEDENCE", "environment")
	if err := os.Chdir(nestedDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Errorf("no se pudo restaurar el directorio: %v", err)
		}
	})
	if err := Cargar(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("REMA_CONFIG_TEST_FROM_FILE"); got != "file" {
		t.Fatalf("variable de .env no cargada: %q", got)
	}
	if got := os.Getenv("REMA_CONFIG_TEST_PRECEDENCE"); got != "environment" {
		t.Fatalf("se sobrescribió la variable del entorno: %q", got)
	}
}
