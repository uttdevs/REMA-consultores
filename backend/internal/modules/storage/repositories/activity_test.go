package repositories

import "testing"

func TestActivityUserDisplayName(t *testing.T) {
	tests := []struct {
		name            string
		nombre          string
		apellidoPaterno string
		apellidoMaterno string
		want            string
	}{
		{name: "full name", nombre: "  Ana ", apellidoPaterno: " López ", apellidoMaterno: "Ruiz", want: "Ana López Ruiz"},
		{name: "missing surnames", nombre: "Ana", want: "Ana"},
		{name: "missing name", want: "Nombre no disponible"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := activityUserDisplayName(test.nombre, test.apellidoPaterno, test.apellidoMaterno); got != test.want {
				t.Fatalf("activityUserDisplayName() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestActivityFileDisplayName(t *testing.T) {
	tests := []struct {
		name     string
		action   string
		fileName string
		want     string
	}{
		{name: "preserves real filename", action: "descarga", fileName: "  contrato.pdf  ", want: "  contrato.pdf  "},
		{name: "missing filename", action: "subida", fileName: " \t ", want: "Nombre no disponible"},
		{name: "deleted file without filename", action: "eliminacion", want: "Archivo eliminado (nombre no disponible)"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := activityFileDisplayName(test.action, test.fileName); got != test.want {
				t.Fatalf("activityFileDisplayName() = %q, want %q", got, test.want)
			}
		})
	}
}
