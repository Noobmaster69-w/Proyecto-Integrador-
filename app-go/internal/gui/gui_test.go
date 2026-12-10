package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGUISirvePaginaPrincipalAccesible(t *testing.T) {
	app := NuevaAppGUI("127.0.0.1:59999", false, true, 1024)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200 al cargar index.html, obtenido %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `type="password"`) {
		t.Fatalf("la pantalla de inicio de sesion debe ocultar la contrasena con type=password")
	}
	if !strings.Contains(body, `for="login-usuario"`) {
		t.Fatalf("los campos deben contar con etiquetas label explicitas (RNF-05)")
	}
}

func TestGUILoginDatoInvalidoYServidorSinRespuesta(t *testing.T) {
	app := NuevaAppGUI("127.0.0.1:59999", false, true, 1024)

	// Dato invalido (usuario vacio) -> 400 sin cerrar la app
	reqVacio := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"usuario":"","password":""}`))
	recVacio := httptest.NewRecorder()
	app.Handler().ServeHTTP(recVacio, reqVacio)
	if recVacio.Code != http.StatusBadRequest {
		t.Fatalf("esperado 400 ante credenciales vacias, obtenido %d", recVacio.Code)
	}

	// Servidor Go apagado -> 503 con mensaje claro y sin colapsar
	reqCaido := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"usuario":"admin_demo","password":"DemoPassword2026!"}`))
	recCaido := httptest.NewRecorder()
	app.Handler().ServeHTTP(recCaido, reqCaido)
	if recCaido.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperado 503 cuando el servidor Go no responde, obtenido %d", recCaido.Code)
	}

	var est EstadoGUI
	if err := json.NewDecoder(recCaido.Body).Decode(&est); err != nil {
		t.Fatalf("error decodificando respuesta JSON: %v", err)
	}
	if est.Notificacion == nil || est.Notificacion.Codigo != 503 {
		t.Fatalf("esperada notificacion 503 en pantalla, obtenido %+v", est.Notificacion)
	}
}
