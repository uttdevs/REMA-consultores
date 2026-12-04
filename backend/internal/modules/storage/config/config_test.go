package config

import (
	"strings"
	"testing"
	"time"
)

func TestFromLookupDefaultsAndValidatesR2Config(t *testing.T) {
	values := map[string]string{
		"R2_ACCOUNT_ID":        "0123456789abcdef0123456789abcdef",
		"R2_ACCESS_KEY_ID":     "EXAMPLEACCESSKEY",
		"R2_SECRET_ACCESS_KEY": "example-secret-value",
		"R2_BUCKET_NAME":       "rema-private",
	}
	cfg, err := fromLookup(func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Endpoint != "https://0123456789abcdef0123456789abcdef.r2.cloudflarestorage.com" {
		t.Fatalf("endpoint predeterminado inesperado: %s", cfg.Endpoint)
	}
	if cfg.Region != "auto" || cfg.UploadTTL != 15*time.Minute || cfg.DownloadTTL != 15*time.Minute {
		t.Fatalf("valores R2 predeterminados inesperados: %#v", cfg)
	}
	if cfg.ObjectKeyPrefix != "private" {
		t.Fatalf("prefijo de clave predeterminado inesperado: %q", cfg.ObjectKeyPrefix)
	}
}

func TestFromLookupSupportsSafeStorageObjectPrefix(t *testing.T) {
	values := map[string]string{
		"R2_ACCOUNT_ID":         "0123456789abcdef0123456789abcdef",
		"R2_ACCESS_KEY_ID":      "EXAMPLEACCESSKEY",
		"R2_SECRET_ACCESS_KEY":  "example-secret-value",
		"R2_BUCKET_NAME":        "rema-private",
		"STORAGE_OBJECT_PREFIX": "rema-integration/123/1/api",
	}
	cfg, err := fromLookup(func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ObjectKeyPrefix != values["STORAGE_OBJECT_PREFIX"] {
		t.Fatalf("prefijo de clave inesperado: %q", cfg.ObjectKeyPrefix)
	}
}

func TestFromLookupRejectsIncompleteAndInvalidR2Config(t *testing.T) {
	base := map[string]string{
		"R2_ACCOUNT_ID":        "0123456789abcdef0123456789abcdef",
		"R2_ACCESS_KEY_ID":     "EXAMPLEACCESSKEY",
		"R2_SECRET_ACCESS_KEY": "example-secret-value",
		"R2_BUCKET_NAME":       "rema-private",
	}
	tests := []struct {
		name   string
		change func(map[string]string)
	}{
		{name: "missing secret", change: func(values map[string]string) { delete(values, "R2_SECRET_ACCESS_KEY") }},
		{name: "placeholder", change: func(values map[string]string) { values["R2_ACCESS_KEY_ID"] = "REEMPLAZAR_CON_ACCESS_KEY_ID" }},
		{name: "wrong endpoint", change: func(values map[string]string) { values["R2_ENDPOINT"] = "https://s3.amazonaws.com" }},
		{name: "wrong region", change: func(values map[string]string) { values["R2_REGION"] = "us-east-1" }},
		{name: "empty region", change: func(values map[string]string) { values["R2_REGION"] = "" }},
		{name: "invalid upload duration", change: func(values map[string]string) { values["R2_PRESIGNED_UPLOAD_TTL_SECONDS"] = "abc" }},
		{name: "duration below minimum", change: func(values map[string]string) { values["R2_PRESIGNED_DOWNLOAD_TTL_SECONDS"] = "59" }},
		{name: "duration above maximum", change: func(values map[string]string) { values["R2_PRESIGNED_DOWNLOAD_TTL_SECONDS"] = "604801" }},
		{name: "empty bucket", change: func(values map[string]string) { values["R2_BUCKET_NAME"] = "" }},
		{name: "absolute storage prefix", change: func(values map[string]string) { values["STORAGE_OBJECT_PREFIX"] = "/private" }},
		{name: "parent storage prefix", change: func(values map[string]string) { values["STORAGE_OBJECT_PREFIX"] = "private/../other" }},
		{name: "empty storage prefix segment", change: func(values map[string]string) { values["STORAGE_OBJECT_PREFIX"] = "private//other" }},
		{name: "backslash storage prefix", change: func(values map[string]string) { values["STORAGE_OBJECT_PREFIX"] = "private\\other" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			values := make(map[string]string, len(base))
			for key, value := range base {
				values[key] = value
			}
			test.change(values)
			_, err := fromLookup(func(key string) (string, bool) {
				value, ok := values[key]
				return value, ok
			})
			if err == nil {
				t.Fatal("se esperaba un error de configuración")
			}
			if strings.Contains(err.Error(), "example-secret-value") {
				t.Fatal("el error expuso un secreto")
			}
		})
	}
}
