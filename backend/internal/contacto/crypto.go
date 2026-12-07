package contacto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	contactoKeyVersionActual uint8 = 1
	contactoKeyEnvVar              = "CONTACT_ENCRYPTION_KEY"
	contactoHashKeyEnvVar          = "CONTACT_HASH_KEY"
)

var (
	errClaveContactoFaltante = errors.New("falta la variable de entorno CONTACT_ENCRYPTION_KEY")
	errClaveContactoInvalida = errors.New("CONTACT_ENCRYPTION_KEY debe representar 32 bytes en base64 o 64 dígitos hexadecimales")
	errTextoCifradoInvalido  = errors.New("dato cifrado inválido o corrupto")
)

type contactoClaves struct {
	cifrado []byte
	hash    []byte
	version uint8
}

func contactoCargarClaves() (*contactoClaves, error) {
	maestra, err := decodificarClave32(os.Getenv(contactoKeyEnvVar))
	if err != nil {
		if errors.Is(err, errClaveContactoFaltante) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", errClaveContactoInvalida, err)
	}

	encKey := derivarSubclave(maestra, "rema-contacto-aes-256-gcm-v1")

	var hashKey []byte
	if rawHash := strings.TrimSpace(os.Getenv(contactoHashKeyEnvVar)); rawHash != "" {
		hashKey, err = decodificarClave32(rawHash)
		if err != nil {
			return nil, fmt.Errorf("CONTACT_HASH_KEY inválida: %v", err)
		}
	} else {
		hashKey = derivarSubclave(maestra, "rema-contacto-correo-hash-v1")
	}

	return &contactoClaves{
		cifrado: encKey,
		hash:    hashKey,
		version: contactoKeyVersionActual,
	}, nil
}

func decodificarClave32(valor string) ([]byte, error) {
	limpio := strings.TrimSpace(valor)
	if limpio == "" {
		return nil, errClaveContactoFaltante
	}
	if len(limpio) == 64 {
		if b, err := hex.DecodeString(limpio); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(limpio); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	return nil, errClaveContactoInvalida
}

func derivarSubclave(maestra []byte, contexto string) []byte {
	mac := hmac.New(sha256.New, maestra)
	_, _ = mac.Write([]byte(contexto))
	return mac.Sum(nil)
}

func (c *contactoClaves) cifrar(texto string) ([]byte, error) {
	bloque, err := aes.NewCipher(c.cifrado)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloque)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(texto), nil), nil
}

func (c *contactoClaves) cifrarOpcional(texto string) ([]byte, error) {
	if texto == "" {
		return nil, nil
	}
	return c.cifrar(texto)
}

func (c *contactoClaves) descifrar(blob []byte) (string, error) {
	bloque, err := aes.NewCipher(c.cifrado)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(bloque)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(blob) < nonceSize+gcm.Overhead() {
		return "", errTextoCifradoInvalido
	}
	plano, err := gcm.Open(nil, blob[:nonceSize], blob[nonceSize:], nil)
	if err != nil {
		return "", errTextoCifradoInvalido
	}
	return string(plano), nil
}

// hashCorreo calcula un blind index HMAC-SHA256 (64 caracteres hex) sobre el
// correo normalizado (sin espacios y en minúsculas).
func (c *contactoClaves) hashCorreo(correo string) string {
	normalizado := strings.ToLower(strings.TrimSpace(correo))
	mac := hmac.New(sha256.New, c.hash)
	_, _ = mac.Write([]byte(normalizado))
	return hex.EncodeToString(mac.Sum(nil))
}
