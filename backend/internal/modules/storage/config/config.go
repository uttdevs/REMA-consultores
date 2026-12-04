// Package config carga la configuracion del modulo privado de almacenamiento.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config contiene la configuracion independiente del proveedor utilizada por el modulo.
type Config struct {
	Provider        string
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	BucketName      string
	Endpoint        string
	Region          string
	ObjectKeyPrefix string
	UploadTTL       time.Duration
	DownloadTTL     time.Duration
	MaxFileBytes    int64
	AllowedMIME     []string
}

// FromEnv construye la configuración desde el entorno y valida los valores requeridos por R2.
func FromEnv() (Config, error) {
	return fromLookup(os.LookupEnv)
}

func fromLookup(lookup func(string) (string, bool)) (Config, error) {
	provider := envOrDefault(lookup, "STORAGE_PROVIDER", "cloudflare_r2")
	region, regionSet := lookup("R2_REGION")
	if !regionSet {
		region = "auto"
	}

	cfg := Config{
		Provider:        provider,
		AccountID:       envValue(lookup, "R2_ACCOUNT_ID"),
		AccessKeyID:     envValue(lookup, "R2_ACCESS_KEY_ID"),
		SecretAccessKey: envValue(lookup, "R2_SECRET_ACCESS_KEY"),
		BucketName:      envValue(lookup, "R2_BUCKET_NAME"),
		Endpoint:        envValue(lookup, "R2_ENDPOINT"),
		Region:          strings.TrimSpace(region),
	}
	if cfg.Provider != "cloudflare_r2" {
		return cfg, fmt.Errorf("proveedor de almacenamiento no soportado: %s", cfg.Provider)
	}
	if cfg.AccountID == "" || cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" || cfg.BucketName == "" {
		return cfg, fmt.Errorf("faltan variables obligatorias de Cloudflare R2: R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY y R2_BUCKET_NAME")
	}
	for _, value := range []string{cfg.AccountID, cfg.AccessKeyID, cfg.SecretAccessKey, cfg.BucketName} {
		if esMarcador(value) {
			return cfg, fmt.Errorf("reemplaza los valores de ejemplo por valores reales de Cloudflare R2")
		}
	}
	if cfg.Region == "" || cfg.Region != "auto" {
		return cfg, fmt.Errorf("R2_REGION debe ser auto para Cloudflare R2")
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = fmt.Sprintf("https://%s.r2.cloudflarestorage.com", cfg.AccountID)
	}
	if err := validarEndpoint(cfg.AccountID, cfg.Endpoint); err != nil {
		return cfg, err
	}
	objectKeyPrefix, err := storageObjectKeyPrefix(lookup)
	if err != nil {
		return cfg, err
	}
	cfg.ObjectKeyPrefix = objectKeyPrefix
	uploadTTL, err := durationEnv(lookup, "R2_PRESIGNED_UPLOAD_TTL_SECONDS", 900)
	if err != nil {
		return cfg, err
	}
	downloadTTL, err := durationEnv(lookup, "R2_PRESIGNED_DOWNLOAD_TTL_SECONDS", 900)
	if err != nil {
		return cfg, err
	}
	cfg.UploadTTL, cfg.DownloadTTL = uploadTTL, downloadTTL
	cfg.MaxFileBytes, err = int64Env(lookup, "STORAGE_MAX_FILE_BYTES", 100<<20)
	if err != nil {
		return cfg, err
	}
	if cfg.MaxFileBytes <= 0 {
		return cfg, fmt.Errorf("STORAGE_MAX_FILE_BYTES debe ser mayor que cero")
	}
	cfg.AllowedMIME = mimeListEnv(lookup, "STORAGE_ALLOWED_MIME", "application/pdf,image/jpeg,image/png,image/webp,text/plain,application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	return cfg, nil
}

func storageObjectKeyPrefix(lookup func(string) (string, bool)) (string, error) {
	prefix := envOrDefault(lookup, "STORAGE_OBJECT_PREFIX", "private")
	if strings.HasPrefix(prefix, "/") || strings.HasSuffix(prefix, "/") || strings.ContainsAny(prefix, "\\\x00") {
		return "", fmt.Errorf("STORAGE_OBJECT_PREFIX debe ser una ruta relativa válida")
	}
	for _, segment := range strings.Split(prefix, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf("STORAGE_OBJECT_PREFIX debe ser una ruta relativa válida")
		}
	}
	return prefix, nil
}

func validarEndpoint(accountID, endpoint string) error {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Scheme != "https" || parsed.Host != strings.ToLower(strings.TrimSpace(accountID))+".r2.cloudflarestorage.com" ||
		parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("R2_ENDPOINT debe ser https://<ACCOUNT_ID>.r2.cloudflarestorage.com y coincidir con R2_ACCOUNT_ID")
	}
	return nil
}

func durationEnv(lookup func(string) (string, bool), key string, fallback int64) (time.Duration, error) {
	seconds, err := int64Env(lookup, key, fallback)
	if err != nil {
		return 0, err
	}
	if seconds < 60 || seconds > 604800 {
		return 0, fmt.Errorf("%s debe estar entre 60 y 604800 segundos", key)
	}
	return time.Duration(seconds) * time.Second, nil
}

func int64Env(lookup func(string) (string, bool), key string, fallback int64) (int64, error) {
	value, exists := lookup(key)
	if !exists || strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s debe ser un numero entero", key)
	}
	return n, nil
}

func mimeListEnv(lookup func(string) (string, bool), key, fallback string) []string {
	value := envOrDefault(lookup, key, fallback)
	result := make([]string, 0)
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func envValue(lookup func(string) (string, bool), key string) string {
	value, _ := lookup(key)
	return strings.TrimSpace(value)
}

func envOrDefault(lookup func(string) (string, bool), key, fallback string) string {
	value, exists := lookup(key)
	if !exists || strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func esMarcador(value string) bool {
	value = strings.ToUpper(strings.TrimSpace(value))
	return strings.HasPrefix(value, "REEMPLAZAR") || strings.Contains(value, "<")
}
