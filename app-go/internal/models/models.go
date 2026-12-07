package models

import (
	"errors"
	"strings"
	"time"
)

// Constantes de acciones del protocolo JSON entre cliente y servidor.
const (
	AccionLogin     string = "LOGIN"
	AccionEnviar    string = "ENVIAR"
	AccionListar    string = "LISTAR"
	AccionHistorial string = "HISTORIAL"
	AccionCrearSala string = "CREAR_SALA"
	AccionUnirse    string = "UNIRSE"
	AccionExpulsar  string = "EXPULSAR"
	AccionSalir     string = "SALIR"
)

// Errores estandarizados de validacion de mensajes.
var (
	ErrMensajeVacio error = errors.New("el contenido del mensaje no puede estar vacio")
	ErrMensajeLargo error = errors.New("el mensaje supera el limite maximo de bytes permitido")
)

// MessageSender define el contrato polimorfico para enviar mensajes en Go.
type MessageSender interface {
	Enviar(m Mensaje) error
}

// Mensaje representa un mensaje de texto enviado a una sala de chat.
type Mensaje struct {
	Remitente   string    `json:"remitente"`
	SalaDestino string    `json:"sala_destino"`
	Contenido   string    `json:"contenido"`
	Token       string    `json:"token,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
}

// ValidarLongitud verifica que el mensaje no este vacio y no supere maxBytes (RNF-06).
func (m Mensaje) ValidarLongitud(maxBytes int) error {
	if strings.TrimSpace(m.Contenido) == "" {
		return ErrMensajeVacio
	}
	if maxBytes > 0 && len([]byte(m.Contenido)) > maxBytes {
		return ErrMensajeLargo
	}
	return nil
}

// SesionUsuario guarda los datos de la sesion activa en RAM (nunca almacena contrasenas).
type SesionUsuario struct {
	Usuario     string
	Rol         string
	tokenSesion string
	expiraEn    time.Time
}

// NuevaSesion crea una sesion con sus atributos privados encapsulados.
func NuevaSesion(usuario string, rol string, token string, expiraEn time.Time) SesionUsuario {
	return SesionUsuario{
		Usuario:     usuario,
		Rol:         rol,
		tokenSesion: token,
		expiraEn:    expiraEn,
	}
}

// ObtenerToken retorna el token de sesion encapsulado.
func (s SesionUsuario) ObtenerToken() string {
	return s.tokenSesion
}

// EstablecerToken actualiza el token de sesion en memoria.
func (s *SesionUsuario) EstablecerToken(token string) {
	s.tokenSesion = token
}

// EstaVencida indica si la sesion carece de token o supero su tiempo de expiracion.
func (s SesionUsuario) EstaVencida() bool {
	if strings.TrimSpace(s.tokenSesion) == "" {
		return true
	}
	if !s.expiraEn.IsZero() && time.Now().After(s.expiraEn) {
		return true
	}
	return false
}

// ComandoPeticion representa cada solicitud JSON enviada por el cliente al servidor.
type ComandoPeticion struct {
	Accion    string `json:"accion"`
	Usuario   string `json:"usuario,omitempty"`
	Password  string `json:"password,omitempty"`
	Token     string `json:"token,omitempty"`
	Sala      string `json:"sala,omitempty"`
	Contenido string `json:"contenido,omitempty"`
	Objetivo  string `json:"objetivo,omitempty"`
	Limite    int    `json:"limite,omitempty"`
}

// RespuestaServidor representa cada trama JSON devuelta por el servidor al cliente.
type RespuestaServidor struct {
	Tipo      string    `json:"tipo"`
	Codigo    int       `json:"codigo"`
	Detalle   string    `json:"detalle,omitempty"`
	Token     string    `json:"token,omitempty"`
	Rol       string    `json:"rol,omitempty"`
	Sala      string    `json:"sala,omitempty"`
	Mensaje   *Mensaje  `json:"mensaje,omitempty"`
	Historial []Mensaje `json:"historial,omitempty"`
}
