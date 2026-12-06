// Package cloudflare_r2 implementa StorageProvider mediante AWS SDK v2 y el endpoint S3 de Cloudflare R2.
package cloudflare_r2

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"rema-backend/internal/modules/storage/domain"
	"rema-backend/internal/modules/storage/providers"
)

// Provider comunica el modulo con Cloudflare R2 sin exponer el SDK al resto de la aplicacion.
type Provider struct {
	client  s3API
	presign *s3.PresignClient
	bucket  string
}

type s3API interface {
	HeadBucket(context.Context, *s3.HeadBucketInput, ...func(*s3.Options)) (*s3.HeadBucketOutput, error)
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

type operationError struct {
	operation  string
	code       string
	statusCode int
	cause      error
}

func (e *operationError) Error() string {
	return "R2 operation failed (" + e.SafeDiagnostic() + ")"
}

func (e *operationError) Unwrap() error { return e.cause }

func (e *operationError) SafeDiagnostic() string {
	if e.statusCode > 0 {
		return fmt.Sprintf("operation=%s status=%d code=%s", e.operation, e.statusCode, e.code)
	}
	return fmt.Sprintf("operation=%s code=%s", e.operation, e.code)
}

func wrapOperationError(operation string, err error) error {
	code := "provider_error"
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "AccessDenied", "Forbidden", "InvalidAccessKeyId", "SignatureDoesNotMatch",
			"RequestExpired", "ExpiredToken", "RequestTimeTooSkewed", "InvalidRequest",
			"NoSuchBucket", "NoSuchKey", "NotFound", "404", "InternalError", "SlowDown",
			"ServiceUnavailable":
			code = apiErr.ErrorCode()
		}
	}
	statusCode := 0
	var responseErr interface{ HTTPStatusCode() int }
	if errors.As(err, &responseErr) {
		statusCode = responseErr.HTTPStatusCode()
	}
	return &operationError{operation: operation, code: code, statusCode: statusCode, cause: err}
}

// UnavailableProvider mantiene la API funcional con una respuesta controlada si R2 no esta configurado.
type UnavailableProvider struct{}

// GenerateUploadURL informa que el proveedor no esta disponible.
func (p *UnavailableProvider) GenerateUploadURL(ctx context.Context, key, contentType string, ttl time.Duration) (string, error) {
	return "", errors.New("Cloudflare R2 no esta configurado")
}

// GenerateDownloadURL informa que el proveedor no esta disponible.
func (p *UnavailableProvider) GenerateDownloadURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	return "", errors.New("Cloudflare R2 no esta configurado")
}

func (p *UnavailableProvider) GenerateDownloadURLWithOptions(ctx context.Context, key string, ttl time.Duration, options providers.DownloadOptions) (string, error) {
	return "", errors.New("Cloudflare R2 no esta configurado")
}

// GetObjectMetadata informa que el proveedor no esta disponible.
func (p *UnavailableProvider) GetObjectMetadata(ctx context.Context, key string) (domain.ObjectMetadata, error) {
	return domain.ObjectMetadata{}, errors.New("Cloudflare R2 no esta configurado")
}

// ObjectExists informa que el proveedor no esta disponible.
func (p *UnavailableProvider) ObjectExists(ctx context.Context, key string) (bool, error) {
	return false, errors.New("Cloudflare R2 no esta configurado")
}

// DeleteObject informa que el proveedor no esta disponible.
func (p *UnavailableProvider) DeleteObject(ctx context.Context, key string) error {
	return errors.New("Cloudflare R2 no esta configurado")
}

// New crea un proveedor R2 con el endpoint especifico de la cuenta.
func New(accountID, accessKey, secretKey, endpoint, region, bucket string) (*Provider, error) {
	accountID = strings.TrimSpace(accountID)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	bucket = strings.TrimSpace(bucket)
	region = strings.TrimSpace(region)
	if accountID == "" || accessKey == "" || secretKey == "" || bucket == "" {
		return nil, fmt.Errorf("faltan valores obligatorios de Cloudflare R2")
	}
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://%s.r2.cloudflarestorage.com", accountID)
	}
	if region != "auto" {
		return nil, fmt.Errorf("la region de Cloudflare R2 debe ser auto")
	}
	if err := validarEndpoint(accountID, endpoint); err != nil {
		return nil, err
	}
	baseEndpoint := strings.TrimSpace(endpoint)
	cfg := aws.Config{
		Region:       region,
		Credentials:  credentials.NewStaticCredentialsProvider(accessKey, secretKey, ""),
		BaseEndpoint: aws.String(baseEndpoint),
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.UsePathStyle = true
		o.BaseEndpoint = aws.String(baseEndpoint)
	})
	return &Provider{client: client, presign: s3.NewPresignClient(client), bucket: bucket}, nil
}

func validarEndpoint(accountID, endpoint string) error {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Scheme != "https" || parsed.Host != strings.ToLower(accountID)+".r2.cloudflarestorage.com" ||
		parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("endpoint de Cloudflare R2 invalido o no coincide con el Account ID")
	}
	return nil
}

// GenerateUploadURL genera una URL PUT prefirmada y firma el Content-Type solicitado.
func (p *Provider) GenerateUploadURL(ctx context.Context, key, contentType string, ttl time.Duration) (string, error) {
	if err := validarTTL(ttl); err != nil {
		return "", err
	}
	input := &s3.PutObjectInput{Bucket: aws.String(p.bucket), Key: aws.String(key), ContentType: aws.String(contentType)}
	out, err := p.presign.PresignPutObject(ctx, input, func(o *s3.PresignOptions) {
		o.Expires = ttl
	})
	if err != nil {
		return "", wrapOperationError("presign_put", err)
	}
	return out.URL, nil
}

// GenerateDownloadURL genera una URL GET prefirmada limitada por tiempo.
func (p *Provider) GenerateDownloadURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if err := validarTTL(ttl); err != nil {
		return "", err
	}
	out, err := p.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(p.bucket), Key: aws.String(key)}, func(o *s3.PresignOptions) {
		o.Expires = ttl
	})
	if err != nil {
		return "", wrapOperationError("presign_get", err)
	}
	return out.URL, nil
}

// GenerateDownloadURLWithOptions firma Content-Disposition y Content-Type como
// parámetros de respuesta de S3/R2. No descarga el objeto ni cambia el bucket.
func (p *Provider) GenerateDownloadURLWithOptions(ctx context.Context, key string, ttl time.Duration, options providers.DownloadOptions) (string, error) {
	if err := validarTTL(ttl); err != nil {
		return "", err
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": options.FileName})
	if disposition == "" {
		return "", fmt.Errorf("nombre de archivo invalido para Content-Disposition")
	}
	input := &s3.GetObjectInput{
		Bucket:                     aws.String(p.bucket),
		Key:                        aws.String(key),
		ResponseContentDisposition: aws.String(disposition),
	}
	if options.ContentType != "" {
		input.ResponseContentType = aws.String(options.ContentType)
	}
	out, err := p.presign.PresignGetObject(ctx, input, func(o *s3.PresignOptions) {
		o.Expires = ttl
	})
	if err != nil {
		return "", wrapOperationError("presign_get_attachment", err)
	}
	return out.URL, nil
}

func validarTTL(ttl time.Duration) error {
	if ttl < time.Minute || ttl > 7*24*time.Hour {
		return fmt.Errorf("la duracion de la URL prefirmada debe estar entre 60 segundos y 7 dias")
	}
	return nil
}

// CheckConnection verifica acceso al bucket con HeadBucket sin modificar objetos.
func (p *Provider) CheckConnection(ctx context.Context) error {
	_, err := p.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(p.bucket)})
	if err == nil {
		return nil
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "InvalidAccessKeyId", "SignatureDoesNotMatch", "Unauthorized":
			return errors.New("Cloudflare R2 rechazo la autenticacion; verifica Access Key ID y Secret Access Key")
		case "AccessDenied", "Forbidden":
			return errors.New("el token no tiene permisos suficientes para consultar el bucket")
		case "NoSuchBucket", "NotFound", "404":
			return errors.New("el bucket de Cloudflare R2 no existe o no esta disponible")
		}
	}
	return errors.New("no se pudo comunicar con Cloudflare R2; verifica endpoint, cuenta y conectividad")
}

// GetObjectMetadata obtiene existencia, tamaño y tipo de contenido mediante HEAD.
func (p *Provider) GetObjectMetadata(ctx context.Context, key string) (domain.ObjectMetadata, error) {
	out, err := p.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(p.bucket), Key: aws.String(key)})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) {
			code := apiErr.ErrorCode()
			if code == "NotFound" || code == "NoSuchKey" || code == "404" {
				return domain.ObjectMetadata{}, nil
			}
		}
		return domain.ObjectMetadata{}, wrapOperationError("head_object", err)
	}
	size := int64(0)
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	contentType := ""
	if out.ContentType != nil {
		contentType = *out.ContentType
	}
	return domain.ObjectMetadata{Size: size, ContentType: contentType, Exists: true}, nil
}

// ObjectExists verifica que el objeto exista sin exponer detalles del almacenamiento.
func (p *Provider) ObjectExists(ctx context.Context, key string) (bool, error) {
	meta, err := p.GetObjectMetadata(ctx, key)
	if err != nil {
		return false, err
	}
	return meta.Exists, nil
}

// DeleteObject elimina el objeto de R2; S3 reporta el mismo resultado en eliminaciones repetidas.
func (p *Provider) DeleteObject(ctx context.Context, key string) error {
	_, err := p.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(p.bucket), Key: aws.String(key)})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) {
			switch apiErr.ErrorCode() {
			case "NoSuchKey", "NotFound", "404":
				return nil
			}
		}
		return wrapOperationError("delete_object", err)
	}
	return nil
}
