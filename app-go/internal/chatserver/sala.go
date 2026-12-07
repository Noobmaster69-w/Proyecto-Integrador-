package chatserver

import (
	"errors"
	"sync"

	"proyecto-integrador/app-go/internal/models"
)

// SalaChat agrupa a los clientes conectados a una sala departamental y mantiene su buffer de mensajes.
type SalaChat struct {
	Nombre   string
	miembros map[string]*ConexionCliente
	mensajes []models.Mensaje
	mu       sync.RWMutex
}

// NuevaSalaChat crea una sala vacia lista para admitir miembros.
func NuevaSalaChat(nombre string) *SalaChat {
	return &SalaChat{
		Nombre:   nombre,
		miembros: make(map[string]*ConexionCliente),
		mensajes: make([]models.Mensaje, 0),
	}
}

// AgregarMiembro incorpora una conexion de cliente a la sala.
func (s *SalaChat) AgregarMiembro(c *ConexionCliente) error {
	if c == nil {
		return errors.New("conexion de cliente nula")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.miembros[c.ID] = c
	return nil
}

// RemoverMiembro elimina al cliente indicado de la sala.
func (s *SalaChat) RemoverMiembro(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.miembros, id)
	return nil
}

// CantidadMiembros retorna el numero de usuarios activos actualmente en la sala.
func (s *SalaChat) CantidadMiembros() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.miembros)
}

// DifundirMensaje transmite el mensaje a todos los miembros activos usando la interfaz MessageSender.
func (s *SalaChat) DifundirMensaje(m models.Mensaje) error {
	s.mu.Lock()
	s.mensajes = append(s.mensajes, m)
	destinatarios := make([]models.MessageSender, 0, len(s.miembros))
	for _, miembro := range s.miembros {
		destinatarios = append(destinatarios, miembro)
	}
	s.mu.Unlock()

	var ultimoError error
	for _, destino := range destinatarios {
		if err := destino.Enviar(m); err != nil {
			ultimoError = err
		}
	}
	return ultimoError
}

// ObtenerHistorial devuelve los ultimos 'lim' mensajes almacenados en la sala.
func (s *SalaChat) ObtenerHistorial(lim int) ([]models.Mensaje, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if lim <= 0 || lim > len(s.mensajes) {
		lim = len(s.mensajes)
	}
	inicio := len(s.mensajes) - lim
	copia := make([]models.Mensaje, lim)
	copy(copia, s.mensajes[inicio:])
	return copia, nil
}
