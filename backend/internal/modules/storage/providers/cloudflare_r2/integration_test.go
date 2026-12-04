package cloudflare_r2

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	storageconfig "rema-backend/internal/modules/storage/config"
)

func TestR2IntegrationObjectRoundTrip(t *testing.T) {
	if os.Getenv("R2_INTEGRATION_TESTS") != "1" {
		t.Skip("define R2_INTEGRATION_TESTS=1 to run against the configured private bucket")
	}
	provider := integrationProvider(t)

	smallPayload := []byte("REMA small R2 integration object")
	largePayload := make([]byte, 5<<20)
	for i := range largePayload {
		largePayload[i] = byte((i*31 + 17) % 251)
	}
	tests := []struct {
		name    string
		payload []byte
	}{
		{name: "small", payload: smallPayload},
		{name: "large", payload: largePayload},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testR2ObjectRoundTrip(t, provider, test.payload)
		})
	}
}

func testR2ObjectRoundTrip(t *testing.T, provider *Provider, payload []byte) {
	t.Helper()
	var randomKey [16]byte
	if _, err := rand.Read(randomKey[:]); err != nil {
		t.Fatal("no se pudo generar una clave de prueba única")
	}
	key := integrationObjectPrefix(t) + "/provider/" + hex.EncodeToString(randomKey[:]) + ".txt"
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	deleted := false
	t.Cleanup(func() {
		if deleted {
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if err := provider.DeleteObject(cleanupCtx, key); err != nil {
			t.Error("no se pudo limpiar el objeto R2 de prueba")
		}
	})

	uploadURL, err := provider.GenerateUploadURL(ctx, key, "text/plain", 15*time.Minute)
	if err != nil {
		t.Fatal("no se pudo generar la URL de subida")
	}
	uploadRequest, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, bytes.NewReader(payload))
	if err != nil {
		t.Fatal("no se pudo preparar la subida de prueba")
	}
	uploadRequest.Header.Set("Content-Type", "text/plain")
	client := &http.Client{
		Timeout: 45 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	uploadResponse, err := client.Do(uploadRequest)
	if err != nil {
		t.Fatal("falló la subida al bucket R2")
	}
	_ = uploadResponse.Body.Close()
	if uploadResponse.StatusCode < http.StatusOK || uploadResponse.StatusCode >= http.StatusMultipleChoices {
		t.Fatalf("la subida de prueba respondió HTTP %d", uploadResponse.StatusCode)
	}

	metadata, err := provider.GetObjectMetadata(ctx, key)
	if err != nil {
		t.Fatal("no se pudieron consultar los metadatos del objeto")
	}
	if !metadata.Exists || metadata.Size != int64(len(payload)) || metadata.ContentType != "text/plain" {
		t.Fatalf("los metadatos del objeto no coinciden con la subida: exists=%t size=%d content-type=%q", metadata.Exists, metadata.Size, metadata.ContentType)
	}

	downloadURL, err := provider.GenerateDownloadURL(ctx, key, 15*time.Minute)
	if err != nil {
		t.Fatal("no se pudo generar la URL de descarga")
	}
	downloadRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		t.Fatal("no se pudo preparar la descarga de prueba")
	}
	downloadResponse, err := client.Do(downloadRequest)
	if err != nil {
		t.Fatal("falló la descarga desde el bucket R2")
	}
	defer downloadResponse.Body.Close()
	if downloadResponse.StatusCode != http.StatusOK {
		t.Fatalf("la descarga de prueba respondió HTTP %d", downloadResponse.StatusCode)
	}
	downloaded, err := io.ReadAll(io.LimitReader(downloadResponse.Body, int64(len(payload))+1))
	if err != nil {
		t.Fatal("no se pudo leer el objeto descargado")
	}
	if sha256.Sum256(downloaded) != sha256.Sum256(payload) {
		t.Fatal("el SHA-256 descargado no coincide con el objeto de prueba")
	}

	if err := provider.DeleteObject(ctx, key); err != nil {
		t.Fatal("no se pudo eliminar el objeto de prueba")
	}
	deleted = true
	metadata, err = provider.GetObjectMetadata(ctx, key)
	if err != nil {
		t.Fatal("no se pudo comprobar la eliminación del objeto")
	}
	if metadata.Exists {
		t.Fatal("el objeto de prueba sigue existiendo después de eliminarlo")
	}
}

func TestR2IntegrationBrowserPUTCORS(t *testing.T) {
	if os.Getenv("R2_INTEGRATION_TESTS") != "1" {
		t.Skip("define R2_INTEGRATION_TESTS=1 to check the bucket CORS policy")
	}
	provider := integrationProvider(t)
	origin := strings.TrimSpace(os.Getenv("R2_INTEGRATION_TEST_ORIGIN"))
	if origin == "" {
		origin = "http://localhost:3000"
	}
	parsedOrigin, err := url.Parse(origin)
	if err != nil || parsedOrigin.Scheme == "" || parsedOrigin.Host == "" || parsedOrigin.Path != "" {
		t.Fatal("R2_INTEGRATION_TEST_ORIGIN debe ser un origen, sin ruta")
	}
	var randomKey [16]byte
	if _, err := rand.Read(randomKey[:]); err != nil {
		t.Fatal("no se pudo generar una clave de prueba única")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	uploadURL, err := provider.GenerateUploadURL(ctx, integrationObjectPrefix(t)+"/preflight/"+hex.EncodeToString(randomKey[:])+".txt", "text/plain", 5*time.Minute)
	if err != nil {
		t.Fatal("no se pudo generar la URL PUT para comprobar CORS")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodOptions, uploadURL, nil)
	if err != nil {
		t.Fatal("no se pudo preparar la preflight CORS")
	}
	request.Header.Set("Origin", origin)
	request.Header.Set("Access-Control-Request-Method", http.MethodPut)
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal("no se pudo consultar la preflight CORS del bucket")
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		t.Fatalf("la preflight PUT del bucket respondió HTTP %d (allow-origin=%q, allow-methods=%q, allow-headers=%q)",
			response.StatusCode,
			response.Header.Get("Access-Control-Allow-Origin"),
			response.Header.Get("Access-Control-Allow-Methods"),
			response.Header.Get("Access-Control-Allow-Headers"))
	}
	allowedOrigin := response.Header.Get("Access-Control-Allow-Origin")
	if allowedOrigin != "*" && allowedOrigin != origin {
		t.Fatal("CORS de R2 no permite el origen del frontend indicado para la prueba")
	}
	if !containsCORSValue(response.Header.Get("Access-Control-Allow-Methods"), "PUT") {
		t.Fatal("CORS de R2 no permite el método PUT")
	}
	if !containsCORSValue(response.Header.Get("Access-Control-Allow-Headers"), "content-type") &&
		!containsCORSValue(response.Header.Get("Access-Control-Allow-Headers"), "*") {
		t.Fatal("CORS de R2 no permite el encabezado Content-Type")
	}
	t.Logf("preflight CORS válida: HTTP %d, Access-Control-Allow-Origin=%q, Access-Control-Allow-Methods=%q, Access-Control-Allow-Headers=%q",
		response.StatusCode,
		allowedOrigin,
		response.Header.Get("Access-Control-Allow-Methods"),
		response.Header.Get("Access-Control-Allow-Headers"))
}

func integrationProvider(t *testing.T) *Provider {
	t.Helper()
	if os.Getenv("R2_TEST_BUCKET_CONFIRMATION") != "I_CONFIRM_THIS_IS_A_TEST_BUCKET" {
		t.Fatal("R2 requiere confirmación explícita de que el bucket es exclusivo de pruebas")
	}
	bucketName := strings.TrimSpace(os.Getenv("R2_BUCKET_NAME"))
	if !strings.HasPrefix(bucketName, "rema-test-") {
		t.Fatal("R2 solo permite pruebas contra un bucket con nombre rema-test-*")
	}
	integrationObjectPrefix(t)
	cfg, err := storageconfig.FromEnv()
	if err != nil {
		t.Fatalf("configuración R2 inválida: %v", err)
	}
	provider, err := New(cfg.AccountID, cfg.AccessKeyID, cfg.SecretAccessKey, cfg.Endpoint, cfg.Region, cfg.BucketName)
	if err != nil {
		t.Fatalf("no se pudo inicializar el proveedor R2: %v", err)
	}
	return provider
}

func integrationObjectPrefix(t *testing.T) string {
	t.Helper()
	prefix := strings.TrimSpace(os.Getenv("R2_INTEGRATION_TEST_PREFIX"))
	if !strings.HasPrefix(prefix, "rema-integration/") || strings.HasSuffix(prefix, "/") || strings.ContainsAny(prefix, "\\\x00") {
		t.Fatal("R2_INTEGRATION_TEST_PREFIX debe ser un prefijo exclusivo bajo rema-integration/")
	}
	for _, segment := range strings.Split(prefix, "/") {
		if segment == "" || segment == "." || segment == ".." {
			t.Fatal("R2_INTEGRATION_TEST_PREFIX debe ser un prefijo exclusivo bajo rema-integration/")
		}
	}
	return prefix
}

func containsCORSValue(header, want string) bool {
	for _, value := range strings.Split(header, ",") {
		if strings.EqualFold(strings.TrimSpace(value), want) {
			return true
		}
	}
	return false
}
