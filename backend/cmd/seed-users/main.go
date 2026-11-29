// Package main inicializa usuarios locales de prueba sin exponer credenciales en el codigo.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"

	"rema-backend/internal/auth"
	"rema-backend/internal/config"
	"rema-backend/internal/database"
)

type seedUser struct {
	name     string
	email    string
	password string
	role     string
}

func main() {
	config.Cargar(".env", "../.env")

	environment := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if environment == "" {
		environment = strings.ToLower(strings.TrimSpace(os.Getenv("ENVIRONMENT")))
	}
	if environment == "production" || environment == "prod" || environment == "release" {
		log.Fatal("seed-users: la inicializacion no puede ejecutarse en produccion")
	}

	users := []seedUser{
		{name: "Administrador", email: "admin@demo.test", password: os.Getenv("SEED_ADMIN_PASSWORD"), role: auth.RolAdmin},
		{name: "Editor", email: "editor@demo.test", password: os.Getenv("SEED_EDITOR_PASSWORD"), role: auth.RolEditor},
	}
	for _, user := range users {
		if user.password == "" {
			log.Fatalf("seed-users: falta la variable de entorno necesaria para %s", user.email)
		}
	}

	dbName := config.Get("DB_NAME", "rema_consultores")
	if err := ensureDatabase(dbName); err != nil {
		log.Fatalf("seed-users: no se pudo preparar la base de desarrollo: %v", err)
	}

	db, err := database.Abrir()
	if err != nil {
		log.Fatalf("seed-users: no se pudo conectar a MySQL/MariaDB: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := ensureAuthTables(ctx, db); err != nil {
		log.Fatalf("seed-users: no se pudieron preparar las tablas de autenticacion: %v", err)
	}

	for _, user := range users {
		if err := ensureUser(ctx, db, user); err != nil {
			log.Fatalf("seed-users: no se pudo procesar %s: %v", user.email, err)
		}
	}
}

// ensureDatabase crea la base local si falta y rechaza nombres SQL inseguros.
func ensureDatabase(dbName string) error {
	if dbName == "" {
		return fmt.Errorf("DB_NAME esta vacio")
	}
	for _, r := range dbName {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return fmt.Errorf("DB_NAME contiene caracteres no permitidos")
		}
	}

	cfg := mysqlDriver.NewConfig()
	cfg.User = config.Get("DB_USER", "root")
	cfg.Passwd = os.Getenv("DB_PASS")
	cfg.Net = "tcp"
	cfg.Addr = config.Get("DB_HOST", "127.0.0.1") + ":" + config.Get("DB_PORT", "3306")
	cfg.Params = map[string]string{"charset": "utf8mb4"}
	cfg.Collation = "utf8mb4_unicode_ci"
	cfg.Timeout = 5 * time.Second

	serverDB, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer serverDB.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := serverDB.PingContext(ctx); err != nil {
		return err
	}
	_, err = serverDB.ExecContext(ctx,
		"CREATE DATABASE IF NOT EXISTS `"+dbName+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
	return err
}

// ensureAuthTables prepara las tablas necesarias sin modificar datos existentes.
func ensureAuthTables(ctx context.Context, db *sql.DB) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS usuarios (
			id CHAR(36) NOT NULL PRIMARY KEY,
			nombre VARCHAR(150) NOT NULL,
			email VARCHAR(191) NOT NULL UNIQUE,
			password_hash VARCHAR(255) NOT NULL,
			rol ENUM('admin', 'editor', 'empleado') NOT NULL DEFAULT 'editor',
			activo TINYINT(1) NOT NULL DEFAULT 1,
			creado_en TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			actualizado_en TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			INDEX idx_usuarios_rol (rol),
			INDEX idx_usuarios_activo (activo)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS sesiones (
			id VARCHAR(128) NOT NULL PRIMARY KEY,
			usuario_id CHAR(36) NOT NULL,
			ip VARCHAR(45) NOT NULL DEFAULT '',
			user_agent VARCHAR(500) NOT NULL DEFAULT '',
			creado_en DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			ultimo_acceso DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			expira_en DATETIME NOT NULL,
			INDEX idx_sesiones_usuario (usuario_id),
			INDEX idx_sesiones_expira (expira_en),
			CONSTRAINT fk_sesiones_usuario FOREIGN KEY (usuario_id) REFERENCES usuarios(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// ensureUser inserta un usuario solo cuando su correo no existe.
// Las filas existentes no se modifican ni sobrescriben.
func ensureUser(ctx context.Context, db *sql.DB, user seedUser) error {
	var existingID string
	err := db.QueryRowContext(ctx,
		"SELECT id FROM usuarios WHERE email = ? LIMIT 1",
		strings.ToLower(strings.TrimSpace(user.email)),
	).Scan(&existingID)

	if err == nil {
		fmt.Printf("seed-users: ya existe %s; no se modifico\n", user.email)
		return verifyStoredUser(ctx, db, user)
	}
	if err != sql.ErrNoRows {
		return err
	}

	passwordHash, err := auth.HashPassword(user.password)
	if err != nil {
		return fmt.Errorf("no se pudo generar el hash Argon2")
	}

	_, err = db.ExecContext(ctx,
		`INSERT INTO usuarios (id, nombre, email, password_hash, rol, activo)
		 VALUES (?, ?, ?, ?, ?, 1)`,
		auth.GenerarUUID(),
		user.name,
		strings.ToLower(strings.TrimSpace(user.email)),
		passwordHash,
		user.role,
	)
	if err != nil {
		return err
	}

	fmt.Printf("seed-users: creado %s con rol %s\n", user.email, user.role)
	return verifyStoredUser(ctx, db, user)
}

// verifyStoredUser comprueba rol, estado y validez Argon2 sin imprimir secretos.
func verifyStoredUser(ctx context.Context, db *sql.DB, user seedUser) error {
	var name, role, passwordHash string
	var active bool
	err := db.QueryRowContext(ctx,
		`SELECT nombre, rol, activo, password_hash
		 FROM usuarios WHERE email = ? LIMIT 1`,
		strings.ToLower(strings.TrimSpace(user.email)),
	).Scan(&name, &role, &active, &passwordHash)
	if err != nil {
		return err
	}

	if name == "" || role == "" {
		return fmt.Errorf("el registro existente no tiene nombre o rol")
	}
	valid, err := auth.VerificarPassword(user.password, passwordHash)
	if err != nil {
		return fmt.Errorf("el hash Argon2 almacenado no pudo validarse")
	}
	if !valid {
		return fmt.Errorf("la contraseña proporcionada no coincide con el registro existente")
	}
	if role != user.role {
		return fmt.Errorf("rol almacenado inesperado")
	}
	if !active {
		return fmt.Errorf("el usuario existe pero no esta activo")
	}

	fmt.Printf("seed-users: verificado %s rol=%s activo=%t argon2=valido\n", user.email, role, active)
	return nil
}
