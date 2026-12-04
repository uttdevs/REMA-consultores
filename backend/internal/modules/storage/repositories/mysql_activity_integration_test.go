package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

func TestMySQLActivitySnapshotsIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("STORAGE_ACTIVITY_TEST_DSN"))
	if dsn == "" {
		t.Skip("set STORAGE_ACTIVITY_TEST_DSN to an isolated local *_test database")
	}
	cfg, err := mysqlDriver.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("invalid test DSN: %v", err)
	}
	if !strings.HasSuffix(strings.ToLower(cfg.DBName), "_test") {
		t.Fatalf("refusing to write to database %q; its name must end in _test", cfg.DBName)
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost") {
		t.Fatalf("refusing non-local test database address %q", cfg.Addr)
	}
	cfg.ParseTime = true
	cfg.MultiStatements = true
	dsn = cfg.FormatDSN()

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close activity test database: %v", err)
		}
	})
	db.SetMaxOpenConns(2)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS usuarios (
		id CHAR(36) NOT NULL PRIMARY KEY,
		nombre VARCHAR(150) NOT NULL,
		apellido_paterno VARCHAR(100) NULL,
		apellido_materno VARCHAR(100) NULL,
		email VARCHAR(191) NOT NULL UNIQUE,
		password_hash VARCHAR(255) NOT NULL,
		rol ENUM('admin','editor','empleado') NOT NULL DEFAULT 'editor',
		activo TINYINT(1) NOT NULL DEFAULT 1
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`); err != nil {
		t.Fatal(err)
	}

	repo := NewMySQL(db)
	if err := repo.CreateTables(ctx); err != nil {
		t.Fatal(err)
	}

	userID := uuid.NewString()
	missingUserID := uuid.NewString()
	fileIDs := make([]string, 7)
	for i := range fileIDs {
		fileIDs[i] = uuid.NewString()
	}
	email := fmt.Sprintf("activity-%s@example.test", userID)
	if _, err := db.ExecContext(ctx,
		`INSERT INTO usuarios (id,nombre,apellido_paterno,apellido_materno,email,password_hash,rol) VALUES (?,?,?,?,?,?,?)`,
		userID, "Ana", "López", "Ruiz", email, "integration-test-only", "admin"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(),
			`DELETE FROM storage_actividad WHERE usuario_id IN (?,?) OR archivo_id IN (?,?,?,?,?,?,?)`,
			userID, missingUserID, fileIDs[0], fileIDs[1], fileIDs[2], fileIDs[3], fileIDs[4], fileIDs[5], fileIDs[6]); err != nil {
			t.Errorf("clean activity test rows: %v", err)
		}
		if _, err := db.ExecContext(context.Background(), `DELETE FROM storage_archivos WHERE id IN (?,?,?,?,?,?,?)`,
			fileIDs[0], fileIDs[1], fileIDs[2], fileIDs[3], fileIDs[4], fileIDs[5], fileIDs[6]); err != nil {
			t.Errorf("clean file test rows: %v", err)
		}
		if _, err := db.ExecContext(context.Background(), `DELETE FROM usuarios WHERE id=?`, userID); err != nil {
			t.Errorf("clean user test row: %v", err)
		}
	})

	insertFile := func(id, name, state string) {
		t.Helper()
		if _, err := db.ExecContext(ctx,
			`INSERT INTO storage_archivos (id,nombre,subido_por,storage_key,estado) VALUES (?,?,?,?,?)`,
			id, name, userID, "activity-test/"+id, state); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO storage_archivos (id,nombre,subido_por,storage_key,estado) VALUES (?,?,?,?, 'pendiente')`,
		fileIDs[0], "contrato.pdf", userID, "activity-test/"+fileIDs[0]); err != nil {
		t.Fatal(err)
	}
	baseTime := time.Now().Truncate(time.Second)
	uploadedAt := baseTime.Add(-10 * time.Minute)
	if err := repo.ConfirmFileUpload(ctx, userID, fileIDs[0], uploadedAt); err != nil {
		t.Fatal(err)
	}

	if _, err := db.ExecContext(ctx,
		`UPDATE storage_archivos SET nombre='contrato-renombrado.pdf' WHERE id=?`, fileIDs[0]); err != nil {
		t.Fatal(err)
	}
	downloadedAt := baseTime.Add(-9 * time.Minute)
	if err := repo.RegisterActivity(ctx, userID, "descarga", fileIDs[0], "contrato-renombrado.pdf", downloadedAt); err != nil {
		t.Fatal(err)
	}

	insertFile(fileIDs[1], "reporte-eliminado.pdf", "disponible")
	if _, err := db.ExecContext(ctx, `UPDATE storage_archivos SET eliminacion_estado='pendiente' WHERE id=?`, fileIDs[1]); err != nil {
		t.Fatal(err)
	}
	deletedAt := baseTime.Add(-8 * time.Minute)
	if err := repo.CompleteFileDeletion(ctx, userID, fileIDs[1], deletedAt); err != nil {
		t.Fatal(err)
	}

	insertFile(fileIDs[2], "d-recoverable.pdf", "eliminado")
	insertFile(fileIDs[3], "b-current.pdf", "eliminado")
	insertFile(fileIDs[4], "c-recoverable.pdf", "eliminado")
	insertFile(fileIDs[5], "e-current.pdf", "eliminado")

	insertActivity := func(actorID, actorName, action, fileID, fileName string, at time.Time) {
		t.Helper()
		if _, err := db.ExecContext(ctx,
			`INSERT INTO storage_actividad (usuario_id,usuario_nombre,accion,archivo_id,archivo_nombre,fecha) VALUES (?,?,?,?,?,?)`,
			actorID, actorName, action, fileID, fileName, at); err != nil {
			t.Fatal(err)
		}
	}
	insertActivity(userID, "Usuario no disponible", "subida", fileIDs[2], "Nombre no disponible", baseTime.Add(-7*time.Minute))
	insertActivity(userID, "Usuario no disponible", "descarga", fileIDs[3], "b-original-snapshot.pdf", baseTime.Add(-6*time.Minute))
	insertActivity(userID, "Snapshot Usuario C", "subida", fileIDs[4], "Nombre no disponible", baseTime.Add(-5*time.Minute))

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=0`); err != nil {
		t.Fatal(err)
	}
	insertActivityWithConn := `INSERT INTO storage_actividad
		(usuario_id,usuario_nombre,accion,archivo_id,archivo_nombre,fecha) VALUES (?,?,?,?,?,?)`
	if _, err := conn.ExecContext(ctx, insertActivityWithConn,
		missingUserID, "Usuario no disponible", "descarga", fileIDs[5], "e-snapshot.pdf", baseTime.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `SET FOREIGN_KEY_CHECKS=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO storage_actividad (usuario_id,usuario_nombre,accion,archivo_id,archivo_nombre,fecha) VALUES (?,?,?,?,?,?)`,
		userID, "Ana López Ruiz", "eliminacion", fileIDs[6], "Archivo eliminado (nombre no disponible)", baseTime.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	allBeforeMigration, totalBeforeMigration, err := repo.ListActivity(ctx, "", "", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if totalBeforeMigration != 8 || len(allBeforeMigration) != 8 {
		t.Fatalf("got %d historical activity rows before migration, want 8", totalBeforeMigration)
	}
	resolvedBeforeMigration := make(map[string]domainActivitySnapshot, len(allBeforeMigration))
	for _, item := range allBeforeMigration {
		resolvedBeforeMigration[item.ArchivoID+":"+item.Accion] = domainActivitySnapshot{
			userName: item.UsuarioNombre,
			fileName: item.ArchivoNombre,
		}
	}
	for key, want := range map[string]domainActivitySnapshot{
		fileIDs[2] + ":subida":      {userName: "Ana López Ruiz", fileName: "d-recoverable.pdf"},
		fileIDs[3] + ":descarga":    {userName: "Ana López Ruiz", fileName: "b-original-snapshot.pdf"},
		fileIDs[4] + ":subida":      {userName: "Snapshot Usuario C", fileName: "c-recoverable.pdf"},
		fileIDs[5] + ":descarga":    {userName: "Usuario no disponible", fileName: "e-snapshot.pdf"},
		fileIDs[6] + ":eliminacion": {userName: "Ana López Ruiz", fileName: "Archivo eliminado (nombre no disponible)"},
	} {
		if got, ok := resolvedBeforeMigration[key]; !ok || got != want {
			t.Errorf("resolved legacy activity %s = %+v, want %+v", key, got, want)
		}
	}

	identitiesBeforeMigration := make(map[string]activityIdentity, len(allBeforeMigration))
	for _, item := range allBeforeMigration {
		identitiesBeforeMigration[item.ArchivoID+":"+item.Accion] = activityIdentity{
			userID: item.UsuarioID, action: item.Accion, fileID: item.ArchivoID, date: item.Fecha,
		}
	}
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate the activity snapshot migration")
	}
	migrationPath := filepath.Join(filepath.Dir(sourceFile), "..", "..", "..", "..", "..", "database", "storage_activity_snapshots_migration.sql")
	migration, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read activity snapshot migration: %v", err)
	}
	for range 2 {
		if _, err := db.ExecContext(ctx, string(migration)); err != nil {
			t.Fatalf("apply activity snapshot migration: %v", err)
		}
	}
	rowsAfterMigration, totalAfterMigration, err := repo.ListActivity(ctx, "", "", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if totalAfterMigration != totalBeforeMigration || len(rowsAfterMigration) != len(allBeforeMigration) {
		t.Fatalf("migration changed activity row count from %d to %d", totalBeforeMigration, totalAfterMigration)
	}
	resolvedAfterMigration := make(map[string]domainActivitySnapshot, len(rowsAfterMigration))
	for _, item := range rowsAfterMigration {
		key := item.ArchivoID + ":" + item.Accion
		resolvedAfterMigration[key] = domainActivitySnapshot{userName: item.UsuarioNombre, fileName: item.ArchivoNombre}
		original := identitiesBeforeMigration[key]
		if item.UsuarioID != original.userID || item.Accion != original.action || item.ArchivoID != original.fileID || !item.Fecha.Equal(original.date) {
			t.Errorf("migration changed non-snapshot activity fields for %s", key)
		}
	}
	for key, want := range map[string]domainActivitySnapshot{
		fileIDs[0] + ":subida":      {userName: "Ana López Ruiz", fileName: "contrato.pdf"},
		fileIDs[0] + ":descarga":    {userName: "Ana López Ruiz", fileName: "contrato-renombrado.pdf"},
		fileIDs[1] + ":eliminacion": {userName: "Ana López Ruiz", fileName: "reporte-eliminado.pdf"},
		fileIDs[2] + ":subida":      {userName: "Ana López Ruiz", fileName: "d-recoverable.pdf"},
		fileIDs[3] + ":descarga":    {userName: "Ana López Ruiz", fileName: "b-original-snapshot.pdf"},
		fileIDs[4] + ":subida":      {userName: "Snapshot Usuario C", fileName: "c-recoverable.pdf"},
		fileIDs[5] + ":descarga":    {userName: "Usuario no disponible", fileName: "e-snapshot.pdf"},
		fileIDs[6] + ":eliminacion": {userName: "Ana López Ruiz", fileName: "Archivo eliminado (nombre no disponible)"},
	} {
		if got, ok := resolvedAfterMigration[key]; !ok || got != want {
			t.Errorf("migrated activity %s = %+v, want %+v", key, got, want)
		}
	}

	filtered, filteredTotal, err := repo.ListActivity(ctx, userID, "subida", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if filteredTotal != 3 || len(filtered) != 2 || filtered[0].ArchivoID != fileIDs[4] || filtered[1].ArchivoID != fileIDs[2] {
		t.Fatalf("filtered page 1 = %+v, total %d; expected newest two upload rows", filtered, filteredTotal)
	}
	filteredPage2, filteredPage2Total, err := repo.ListActivity(ctx, userID, "subida", 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if filteredPage2Total != filteredTotal || len(filteredPage2) != 1 || filteredPage2[0].ArchivoID != fileIDs[0] {
		t.Fatalf("filtered page 2 = %+v, total %d; expected remaining upload row", filteredPage2, filteredPage2Total)
	}
	payload, err := json.Marshal(filtered[0])
	if err != nil {
		t.Fatal(err)
	}
	var apiJSON map[string]json.RawMessage
	if err := json.Unmarshal(payload, &apiJSON); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{
		"usuario_id":     userID,
		"usuario_nombre": "Snapshot Usuario C",
		"accion":         "subida",
		"archivo_id":     fileIDs[4],
		"archivo_nombre": "c-recoverable.pdf",
	} {
		var got string
		if err := json.Unmarshal(apiJSON[field], &got); err != nil || got != want {
			t.Errorf("activity JSON field %q = %q, want %q (decode error: %v)", field, got, want, err)
		}
	}
	if _, ok := apiJSON["fecha"]; !ok {
		t.Error("activity JSON omitted fecha")
	}

	if _, err := db.ExecContext(ctx, `UPDATE usuarios SET activo=0 WHERE id=?`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM storage_archivos WHERE id IN (?,?,?,?,?,?,?)`,
		fileIDs[0], fileIDs[1], fileIDs[2], fileIDs[3], fileIDs[4], fileIDs[5], fileIDs[6]); err != nil {
		t.Fatal(err)
	}

	items, total, err := repo.ListActivity(ctx, "", "", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 8 || len(items) != 8 {
		t.Fatalf("got %d activity rows (total %d), want 8", len(items), total)
	}
	got := make(map[string]domainActivitySnapshot, len(items))
	for _, item := range items {
		got[item.ArchivoID+":"+item.Accion] = domainActivitySnapshot{userName: item.UsuarioNombre, fileName: item.ArchivoNombre}
	}
	for key, want := range map[string]domainActivitySnapshot{
		fileIDs[0] + ":subida":      {userName: "Ana López Ruiz", fileName: "contrato.pdf"},
		fileIDs[0] + ":descarga":    {userName: "Ana López Ruiz", fileName: "contrato-renombrado.pdf"},
		fileIDs[1] + ":eliminacion": {userName: "Ana López Ruiz", fileName: "reporte-eliminado.pdf"},
		fileIDs[2] + ":subida":      {userName: "Ana López Ruiz", fileName: "d-recoverable.pdf"},
		fileIDs[3] + ":descarga":    {userName: "Ana López Ruiz", fileName: "b-original-snapshot.pdf"},
		fileIDs[4] + ":subida":      {userName: "Snapshot Usuario C", fileName: "c-recoverable.pdf"},
		fileIDs[5] + ":descarga":    {userName: "Usuario no disponible", fileName: "e-snapshot.pdf"},
		fileIDs[6] + ":eliminacion": {userName: "Ana López Ruiz", fileName: "Archivo eliminado (nombre no disponible)"},
	} {
		snapshot, ok := got[key]
		if !ok {
			t.Errorf("missing %s activity", key)
			continue
		}
		if snapshot != want {
			t.Errorf("%s snapshot = %+v, want %+v", key, snapshot, want)
		}
	}
	missingUserItems, missingUserTotal, err := repo.ListActivity(ctx, missingUserID, "", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if missingUserTotal != 1 || len(missingUserItems) != 1 ||
		missingUserItems[0].UsuarioNombre != "Usuario no disponible" ||
		missingUserItems[0].ArchivoNombre != "e-snapshot.pdf" {
		t.Fatalf("irrecoverable user history = %+v, total %d; expected preserved placeholder and file snapshot", missingUserItems, missingUserTotal)
	}
}

type domainActivitySnapshot struct {
	userName string
	fileName string
}

type activityIdentity struct {
	userID string
	action string
	fileID string
	date   time.Time
}
