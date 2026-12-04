package main

// SERVIDOR HTTP PRINCIPAL (Punto de entrada de la aplicación)
// Inicializa la configuración, la base de datos, los middlewares globales
// y registra los módulos de la aplicación (contacto, auth, etc.).

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"rema-backend/internal/auth"
	"rema-backend/internal/config"
	"rema-backend/internal/contacto"
	"rema-backend/internal/database"
	"rema-backend/internal/middleware"
	articles "rema-backend/internal/modules/articles"
	storageapp "rema-backend/internal/modules/storage"
	storageconfig "rema-backend/internal/modules/storage/config"
	storagehandlers "rema-backend/internal/modules/storage/handlers"
	storageproviders "rema-backend/internal/modules/storage/providers"
	storager2 "rema-backend/internal/modules/storage/providers/cloudflare_r2"
	storagerepositories "rema-backend/internal/modules/storage/repositories"
	storageservices "rema-backend/internal/modules/storage/services"
)

func main() {
	if err := config.Cargar(); err != nil {
		log.Fatalf("no se pudo cargar la configuracion local: %v", err)
	}

	db, err := database.Abrir()
	if err != nil {
		log.Fatalf("no se pudo conectar a la base de datos: %v", err)
	}
	defer db.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/salud", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write([]byte(`{"ok":true}`))
	})

	// --- Registro de módulos de la aplicación ---
	contacto.RegistrarRutas(mux, db)
	auth.RegistrarRutas(mux, db)
	storageCfg, err := storageconfig.FromEnv()
	var storageProvider storageproviders.StorageProvider = &storager2.UnavailableProvider{}
	storageProviderReady := false
	if err != nil {
		log.Printf("storage: Cloudflare R2 no configurado o invalido; el modulo respondera con STORAGE_PROVIDER_ERROR: %v", err)
	} else {
		storageProvider, err = storageapp.NewProvider(storageCfg)
		if err != nil {
			log.Printf("storage: no se pudo inicializar R2: %v", err)
			storageProvider = &storager2.UnavailableProvider{}
		} else {
			storageProviderReady = true
		}
	}
	storageRepo := storagerepositories.NewMySQL(db)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	storageTablesReady := true
	if err := storageRepo.CreateTables(ctx); err != nil {
		log.Printf("storage: advertencia al crear/verificar tablas: %v", err)
		storageTablesReady = false
	}
	cancel()
	storageService := storageservices.New(storageRepo, storageProvider, storageCfg)
	storagehandlers.RegisterRoutes(mux, db, storageService)
	articles.RegisterRoutes(mux, db, storageService)
	cleanupCtx, cancelStorageCleanup := context.WithCancel(context.Background())
	defer cancelStorageCleanup()
	if storageProviderReady && storageTablesReady {
		go func() {
			ticker := time.NewTicker(time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-cleanupCtx.Done():
					return
				case <-ticker.C:
					cleanupRunCtx, cancel := context.WithTimeout(cleanupCtx, 30*time.Second)
					if err := storageService.CleanupExpiredPendingUploads(cleanupRunCtx); err != nil {
						log.Printf("storage: no se pudo completar limpieza de subidas canceladas: %v", err)
					}
					cancel()
				}
			}
		}()
	}
	// chatbot.RegistrarRutas(mux, db)
	// blog.RegistrarRutas(mux, db)
	// nube.RegistrarRutas(mux, db)

	srv := &http.Server{
		Addr:              ":" + config.Get("PORT", "8080"),
		Handler:           middleware.CORSYSeguridad(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 14,
	}

	salir := make(chan os.Signal, 1)
	signal.Notify(salir, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-salir
		cancelStorageCleanup()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
	}()

	cert, key := os.Getenv("TLS_CERT"), os.Getenv("TLS_KEY")
	if cert != "" && key != "" {
		log.Printf("API en https://localhost%s", srv.Addr)
		err = srv.ListenAndServeTLS(cert, key)
	} else {
		log.Printf("API en http://localhost%s (sin HTTPS: en producción usa TLS_CERT/TLS_KEY o un proxy con HTTPS)", srv.Addr)
		err = srv.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
