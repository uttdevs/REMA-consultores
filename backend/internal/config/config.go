package config

// BASE COMPARTIDA: carga de variables de entorno desde .env y lectura con valores por defecto.

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Cargar lee uno o varios archivos .env (CLAVE=valor). Las variables que ya
// existen en el entorno no se sobreescriben. Si el archivo no existe, se ignora.
// Sin rutas, busca el .env junto al go.mod más cercano al directorio actual.
func Cargar(rutas ...string) error {
	if len(rutas) == 0 {
		ruta, err := rutaEnvDelModulo()
		if err != nil {
			return err
		}
		rutas = []string{ruta}
	}
	for _, ruta := range rutas {
		f, err := os.Open(ruta)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("no se pudo abrir el archivo de entorno %q: %w", filepath.Base(ruta), err)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			linea := strings.TrimSpace(sc.Text())
			if linea == "" || strings.HasPrefix(linea, "#") {
				continue
			}
			clave, valor, ok := strings.Cut(linea, "=")
			if !ok {
				continue
			}
			clave = strings.TrimSpace(clave)
			valor = strings.TrimSpace(valor)
			if len(valor) >= 2 {
				if (valor[0] == '"' && valor[len(valor)-1] == '"') ||
					(valor[0] == '\'' && valor[len(valor)-1] == '\'') {
					valor = valor[1 : len(valor)-1]
				}
			}
			if _, yaExiste := os.LookupEnv(clave); !yaExiste {
				_ = os.Setenv(clave, valor)
			}
		}
		scanErr := sc.Err()
		closeErr := f.Close()
		if scanErr != nil {
			return fmt.Errorf("no se pudo leer el archivo de entorno %q: %w", filepath.Base(ruta), scanErr)
		}
		if closeErr != nil {
			return fmt.Errorf("no se pudo cerrar el archivo de entorno %q: %w", filepath.Base(ruta), closeErr)
		}
	}
	return nil
}

func rutaEnvDelModulo() (string, error) {
	directorio, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("no se pudo determinar el directorio actual: %w", err)
	}
	actual := directorio
	for {
		if _, err := os.Stat(filepath.Join(actual, "go.mod")); err == nil {
			return filepath.Join(actual, ".env"), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("no se pudo localizar go.mod: %w", err)
		}
		padre := filepath.Dir(actual)
		if padre == actual {
			return filepath.Join(directorio, ".env"), nil
		}
		actual = padre
	}
}

// Get obtiene el valor de una variable de entorno o retorna defecto si está vacía.
func Get(clave, defecto string) string {
	if v := strings.TrimSpace(os.Getenv(clave)); v != "" {
		return v
	}
	return defecto
}
