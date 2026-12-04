package cloudflare_r2

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

const (
	testAccountID = "0123456789abcdef0123456789abcdef"
	testAccessKey = "EXAMPLEACCESSKEY"
	testSecret    = "example-secret-value"
)

type mockS3API struct {
	headBucketErr error
	deleteErr     error
	bucket        string
	deleteCalls   int
}

func (m *mockS3API) HeadBucket(_ context.Context, input *s3.HeadBucketInput, _ ...func(*s3.Options)) (*s3.HeadBucketOutput, error) {
	if input.Bucket != nil {
		m.bucket = *input.Bucket
	}
	return &s3.HeadBucketOutput{}, m.headBucketErr
}

func (*mockS3API) HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	return &s3.HeadObjectOutput{}, nil
}

func (m *mockS3API) DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	m.deleteCalls++
	return &s3.DeleteObjectOutput{}, m.deleteErr
}

type mockAPIError string

func (e mockAPIError) Error() string               { return string(e) }
func (e mockAPIError) ErrorCode() string           { return string(e) }
func (e mockAPIError) ErrorMessage() string        { return string(e) }
func (mockAPIError) ErrorFault() smithy.ErrorFault { return smithy.FaultClient }

func TestNewAndGeneratePresignedURLs(t *testing.T) {
	provider, err := New(testAccountID, testAccessKey, testSecret, "", "auto", "rema-private")
	if err != nil {
		t.Fatal(err)
	}
	uploadURL, err := provider.GenerateUploadURL(context.Background(), "private/u1/file-id", "application/pdf", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(uploadURL)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != testAccountID+".r2.cloudflarestorage.com" || parsed.Path != "/rema-private/private/u1/file-id" {
		t.Fatalf("URL firmada apunta a destino inesperado: %s", parsed.Host+parsed.Path)
	}
	if !strings.Contains(parsed.Query().Get("X-Amz-SignedHeaders"), "content-type") {
		t.Fatal("la URL PUT no firma Content-Type")
	}
	if parsed.Query().Get("X-Amz-Expires") != "900" {
		t.Fatal("la URL PUT no conserva la duración configurada")
	}

	downloadURL, err := provider.GenerateDownloadURL(context.Background(), "private/u1/file-id", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := url.Parse(downloadURL); err != nil || parsed.Query().Get("X-Amz-Expires") != "900" {
		t.Fatal("no se pudo generar la URL GET temporal")
	}
}

func TestNewRejectsEndpointMismatchWithoutExposingCredentials(t *testing.T) {
	provider, err := New(testAccountID, testAccessKey, testSecret, "https://s3.amazonaws.com", "auto", "rema-private")
	if provider != nil || err == nil {
		t.Fatal("se esperaba rechazar el endpoint de AWS")
	}
	if strings.Contains(err.Error(), testSecret) {
		t.Fatal("el error expuso el secreto")
	}
}

func TestCheckConnectionReportsOnlySanitizedResults(t *testing.T) {
	tests := []struct {
		name      string
		apiErr    error
		wantError bool
		contains  string
	}{
		{name: "success"},
		{name: "access denied", apiErr: mockAPIError("AccessDenied"), wantError: true, contains: "permisos"},
		{name: "invalid credentials", apiErr: mockAPIError("InvalidAccessKeyId"), wantError: true, contains: "autenticacion"},
		{name: "missing bucket", apiErr: mockAPIError("NoSuchBucket"), wantError: true, contains: "bucket"},
		{name: "network error", apiErr: errors.New(testSecret), wantError: true, contains: "conectividad"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &mockS3API{headBucketErr: test.apiErr}
			provider := &Provider{client: client, bucket: "rema-private"}
			err := provider.CheckConnection(context.Background())
			if client.bucket != "rema-private" {
				t.Fatal("la comprobación no utilizó el bucket configurado")
			}
			if (err != nil) != test.wantError {
				t.Fatalf("error inesperado: %v", err)
			}
			if err != nil && (!strings.Contains(err.Error(), test.contains) || strings.Contains(err.Error(), testSecret)) {
				t.Fatalf("error de diagnóstico no sanitizado: %v", err)
			}
		})
	}
}

func TestDeleteObjectTreatsOnlyMissingObjectCodesAsSuccess(t *testing.T) {
	for _, code := range []string{"NoSuchKey", "NotFound", "404"} {
		t.Run(code, func(t *testing.T) {
			client := &mockS3API{deleteErr: mockAPIError(code)}
			provider := &Provider{client: client, bucket: "rema-private"}
			if err := provider.DeleteObject(context.Background(), "private/u1/missing"); err != nil {
				t.Fatalf("el objeto inexistente debe ser idempotente: %v", err)
			}
			if client.deleteCalls != 1 {
				t.Fatalf("se esperaba una llamada DELETE, recibidas %d", client.deleteCalls)
			}
		})
	}

	client := &mockS3API{deleteErr: mockAPIError("NoSuchBucket")}
	provider := &Provider{client: client, bucket: "rema-private"}
	if err := provider.DeleteObject(context.Background(), "private/u1/file"); err == nil {
		t.Fatal("NoSuchBucket no debe ocultarse como una eliminación idempotente")
	}
}

func TestOperationErrorShowsSafeHTTPDiagnostic(t *testing.T) {
	cause := &smithyhttp.ResponseError{
		Response: &smithyhttp.Response{Response: &http.Response{StatusCode: http.StatusForbidden}},
		Err:      errors.New(testSecret),
	}
	err := wrapOperationError("put_object", cause)
	diagnostic, ok := err.(interface{ SafeDiagnostic() string })
	if !ok {
		t.Fatal("el error no expone diagnóstico seguro")
	}
	if got := diagnostic.SafeDiagnostic(); !strings.Contains(got, "status=403") || strings.Contains(got, testSecret) {
		t.Fatalf("diagnóstico inesperado o no sanitizado: %s", got)
	}
}

func TestUnavailableProviderReturnsErrors(t *testing.T) {
	provider := &UnavailableProvider{}
	if _, err := provider.GenerateUploadURL(context.Background(), "key", "text/plain", time.Minute); err == nil {
		t.Fatal("se esperaba error al generar URL sin proveedor")
	}
	if _, err := provider.GenerateDownloadURL(context.Background(), "key", time.Minute); err == nil {
		t.Fatal("se esperaba error al descargar sin proveedor")
	}
	if _, err := provider.GetObjectMetadata(context.Background(), "key"); err == nil {
		t.Fatal("se esperaba error al consultar metadatos sin proveedor")
	}
	if _, err := provider.ObjectExists(context.Background(), "key"); err == nil {
		t.Fatal("se esperaba error al comprobar objetos sin proveedor")
	}
	if err := provider.DeleteObject(context.Background(), "key"); err == nil {
		t.Fatal("se esperaba error al eliminar sin proveedor")
	}
}
