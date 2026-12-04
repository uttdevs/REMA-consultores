package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidarUsuarioGestionMantieneRolYProfesionIndependientes(t *testing.T) {
	roles := []string{RolAdmin, RolEditor, RolEmpleado}
	for _, role := range roles {
		for _, lawyer := range []bool{false, true} {
			t.Run(role+"/lawyer="+map[bool]string{true: "yes", false: "no"}[lawyer], func(t *testing.T) {
				input := usuarioGestionEntrada{
					Nombre:          "Ana",
					ApellidoPaterno: "García",
					Email:           "ana@example.com",
					Rol:             role,
					EsAbogado:       lawyer,
				}
				if lawyer {
					input.PerfilProfesional = &PerfilProfesional{
						CedulaProfesional: "12345678",
						Especialidad:      "Derecho civil",
						AreaPractica:      "Litigio",
					}
				}
				if message := validarUsuarioGestion(&input); message != "" {
					t.Fatalf("combinación %s/abogado=%t rechazada: %s", role, lawyer, message)
				}
			})
		}
	}
}

func TestValidarUsuarioGestionRequierePerfilSoloParaAbogados(t *testing.T) {
	input := usuarioGestionEntrada{
		Nombre:          "Ana",
		ApellidoPaterno: "García",
		Email:           "ana@example.com",
		Rol:             RolAdmin,
		EsAbogado:       true,
	}
	if message := validarUsuarioGestion(&input); message == "" {
		t.Fatal("se esperaba exigir datos profesionales cuando es_abogado es true")
	}

	input.EsAbogado = false
	if message := validarUsuarioGestion(&input); message != "" {
		t.Fatalf("un usuario no abogado no debe requerir perfil: %s", message)
	}
}

func TestValidarPerfilProfesionalValidaEstructuraBasicaDeCedula(t *testing.T) {
	profile := PerfilProfesional{
		CedulaProfesional: "AB-123456",
		Especialidad:      "Derecho laboral",
		AreaPractica:      "Consultoría",
	}
	if message := validarPerfil(profile); message != "" {
		t.Fatalf("cédula alfanumérica válida rechazada: %s", message)
	}

	profile.CedulaProfesional = "123 456"
	if message := validarPerfil(profile); message == "" {
		t.Fatal("se esperaba rechazar espacios en la estructura de cédula")
	}
}

func TestUsuarioGestionNoExponeCredenciales(t *testing.T) {
	encoded, err := json.Marshal(UsuarioGestion{ID: "user-1", Nombre: "Ana", Email: "ana@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "hash") {
		t.Fatalf("la respuesta no debe incluir datos de credenciales: %s", encoded)
	}
}

func TestRutasGestionUsuariosExistenYRequierenAutenticacion(t *testing.T) {
	mux := http.NewServeMux()
	registrarRutasGestionUsuarios(mux, nil)

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req := httptest.NewRequest(method, "/api/v1/admin/users", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		if response.Code != http.StatusUnauthorized {
			t.Errorf("%s /api/v1/admin/users: se esperaba 401 (ruta protegida), se obtuvo %d", method, response.Code)
		}
	}
}

func TestProtegerEscriturasAdminValidaOrigenYContentType(t *testing.T) {
	t.Setenv("CORS_ORIGINS", "https://admin.example")

	tests := []struct {
		name          string
		contentType   string
		origin        string
		cookie        bool
		authorization string
		wantStatus    int
	}{
		{name: "rechaza texto plano", contentType: "text/plain", origin: "https://admin.example", wantStatus: http.StatusUnsupportedMediaType},
		{name: "rechaza tipo JSON no exacto", contentType: "application/jsonp", origin: "https://admin.example", wantStatus: http.StatusUnsupportedMediaType},
		{name: "rechaza origen no permitido", contentType: "application/json", origin: "https://attacker.example", wantStatus: http.StatusForbidden},
		{name: "rechaza cookie sin origen", contentType: "application/json", cookie: true, wantStatus: http.StatusForbidden},
		{name: "permite origen confiable", contentType: "application/json; charset=utf-8", origin: "https://admin.example", wantStatus: http.StatusNoContent},
		{name: "permite cliente bearer sin origen", contentType: "application/json", authorization: "Bearer token", wantStatus: http.StatusNoContent},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			nextCalled := false
			handler := protegerEscriturasAdmin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				nextCalled = true
				w.WriteHeader(http.StatusNoContent)
			}))
			request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users", strings.NewReader("{}"))
			request.Header.Set("Content-Type", test.contentType)
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			if test.cookie {
				request.AddCookie(&http.Cookie{Name: nombreCookie, Value: "session"})
			}
			if test.authorization != "" {
				request.Header.Set("Authorization", test.authorization)
			}
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("se esperaba status %d, se obtuvo %d: %s", test.wantStatus, response.Code, response.Body.String())
			}
			if nextCalled != (test.wantStatus == http.StatusNoContent) {
				t.Fatalf("siguiente handler ejecutado=%t para status %d", nextCalled, test.wantStatus)
			}
		})
	}
}
