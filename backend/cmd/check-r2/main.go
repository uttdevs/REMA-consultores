// Command check-r2 comprueba la conectividad del backend con el bucket R2 configurado.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"rema-backend/internal/config"
	storageapp "rema-backend/internal/modules/storage"
	storageconfig "rema-backend/internal/modules/storage/config"
)

type connectionChecker interface {
	CheckConnection(context.Context) error
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "check-r2:", err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.Cargar(); err != nil {
		return fmt.Errorf("no se pudo cargar la configuracion local: %w", err)
	}
	cfg, err := storageconfig.FromEnv()
	if err != nil {
		return fmt.Errorf("conexion pendiente: configuracion R2 incompleta o invalida: %w", err)
	}
	provider, err := storageapp.NewProvider(cfg)
	if err != nil {
		return fmt.Errorf("no se pudo inicializar el proveedor R2: %w", err)
	}
	fmt.Println("Cliente Cloudflare R2 inicializado; comprobando el bucket...")
	checker, ok := provider.(connectionChecker)
	if !ok {
		return fmt.Errorf("el proveedor configurado no permite comprobar la conexion")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := checker.CheckConnection(ctx); err != nil {
		return err
	}
	fmt.Println("Conexion comprobada: Cloudflare R2 responde para el bucket configurado.")
	return nil
}
