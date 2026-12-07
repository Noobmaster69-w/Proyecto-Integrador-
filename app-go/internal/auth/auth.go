package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"proyecto-integrador/app-go/internal/models"
)

// Errores estandarizados del servicio de autenticacion.
var (
	ErrCredencialesInvalidas error = errors.New("credenciales invalidas")
	ErrServicioNoDisponible  error = errors.New("servicio de autenticacion FastAPI no disponible")
	ErrSesionInvalida        error = errors.New("sesion no iniciada o token invalido")
	ErrSesionVencida         error = errors.New("sesion vencida, inicie sesion nuevamente")
)

// Autenticador define la interfaz de validacion de identidad y sesion.
type Autenticador interface {
	ValidarCredenciales(u string, p string) (models.SesionUsuario, error)
	VerificarToken(t string) (models.SesionUsuario, error)
}

// ClienteAuth implementa Autenticador consumiendo el microservicio FastAPI via HTTP/JSON.
type ClienteAuth struct {
	urlServicio string
	timeoutMs   int
	httpClient  *http.Client
}

type loginPayload struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginRespuesta struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	Role        string `json:"role"`
}

type verifyRespuesta struct {
	Estado  string `json:"estado"`
	Usuario string `json:"usuario"`
	Rol     string `json:"rol"`
}

// NuevoClienteAuth construye un cliente HTTP con el timeout configurado (RNF-03: 1000 ms).
func NuevoClienteAuth(urlServicio string, timeoutMs int) *ClienteAuth {
	if timeoutMs <= 0 {
		timeoutMs = 1000
	}
	return &ClienteAuth{
		urlServicio: strings.TrimRight(urlServicio, "/"),
		timeoutMs:   timeoutMs,
		httpClient: &http.Client{
			Timeout: time.Duration(timeoutMs) * time.Millisecond,
		},
	}
}

// ValidarCredenciales envia usuario y contrasena a POST /api/v1/auth/login sin almacenar la clave.
func (c *ClienteAuth) ValidarCredenciales(u string, p string) (models.SesionUsuario, error) {
	if strings.TrimSpace(u) == "" || strings.TrimSpace(p) == "" {
		return models.SesionUsuario{}, ErrCredencialesInvalidas
	}

	cuerpoBytes, err := json.Marshal(loginPayload{
		Username: u,
		Password: p,
	})
	if err != nil {
		return models.SesionUsuario{}, fmt.Errorf("error serializando credenciales: %w", err)
	}

	endpoint := c.urlServicio + "/api/v1/auth/login"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewBuffer(cuerpoBytes))
	if err != nil {
		return models.SesionUsuario{}, fmt.Errorf("error creando solicitud HTTP: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		// Caso 3 del diagrama de secuencia: FastAPI caido o timeout > 1000 ms
		return models.SesionUsuario{}, ErrServicioNoDisponible
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized ||
		resp.StatusCode == http.StatusBadRequest ||
		resp.StatusCode == http.StatusUnprocessableEntity {
		// Caso 2 del diagrama de secuencia: credenciales incorrectas
		return models.SesionUsuario{}, ErrCredencialesInvalidas
	}

	if resp.StatusCode != http.StatusOK {
		return models.SesionUsuario{}, ErrServicioNoDisponible
	}

	var datos loginRespuesta
	if err := json.NewDecoder(resp.Body).Decode(&datos); err != nil {
		return models.SesionUsuario{}, fmt.Errorf("error leyendo respuesta de FastAPI: %w", err)
	}

	if strings.TrimSpace(datos.AccessToken) == "" {
		return models.SesionUsuario{}, ErrCredencialesInvalidas
	}

	// Caso 1 del diagrama de secuencia: sesion valida (expiracion de 30 minutos)
	sesion := models.NuevaSesion(u, datos.Role, datos.AccessToken, time.Now().Add(30*time.Minute))
	return sesion, nil
}

// VerificarToken valida la vigencia del JWT en GET /api/v1/auth/verify antes de operaciones protegidas.
func (c *ClienteAuth) VerificarToken(t string) (models.SesionUsuario, error) {
	if strings.TrimSpace(t) == "" {
		return models.SesionUsuario{}, ErrSesionInvalida
	}

	endpoint := c.urlServicio + "/api/v1/auth/verify"
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return models.SesionUsuario{}, fmt.Errorf("error creando solicitud de verificacion: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+t)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return models.SesionUsuario{}, ErrServicioNoDisponible
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		// Caso 5 del diagrama de secuencia: token vencido o invalido
		return models.SesionUsuario{}, ErrSesionVencida
	}
	if resp.StatusCode != http.StatusOK {
		return models.SesionUsuario{}, ErrServicioNoDisponible
	}

	var datos verifyRespuesta
	if err := json.NewDecoder(resp.Body).Decode(&datos); err != nil {
		return models.SesionUsuario{}, fmt.Errorf("error leyendo verificacion de FastAPI: %w", err)
	}

	// Caso 4 del diagrama de secuencia: sesion vigente y verificada
	sesion := models.NuevaSesion(datos.Usuario, datos.Rol, t, time.Now().Add(30*time.Minute))
	return sesion, nil
}
