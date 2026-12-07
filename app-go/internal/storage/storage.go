package storage

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"proyecto-integrador/app-go/internal/models"
)

// Errores estandarizados de la capa de almacenamiento.
var (
	ErrNombreSalaInvalido error = errors.New("el nombre de la sala no es valido")
	ErrSalaDuplicada      error = errors.New("ya existe una sala con ese nombre")
	ErrSalaInexistente    error = errors.New("la sala solicitada no existe")
)

// RepositorioChat define el contrato para gestionar salas, historial basico y bitacora de eventos.
type RepositorioChat interface {
	GuardarSala(nombre string) error
	ExisteSala(nombre string) bool
	ListarSalas() ([]string, error)
	GuardarMensaje(m models.Mensaje) error
	ObtenerHistorial(sala string, lim int) ([]models.Mensaje, error)
	RegistrarEvento(linea string) error
}

// RepositorioMemoria almacena salas e historial reciente en RAM con sync.RWMutex y registra logs en disco.
type RepositorioMemoria struct {
	salas          map[string]bool
	historial      map[string][]models.Mensaje
	maxHistorial   int
	rutaArchivoLog string
	mu             sync.RWMutex
}

// NuevoRepositorioMemoria inicializa el almacenamiento concurrente en memoria y la ruta de auditoria.
func NuevoRepositorioMemoria(rutaArchivoLog string, maxHistorial int) *RepositorioMemoria {
	if maxHistorial <= 0 {
		maxHistorial = 50
	}
	return &RepositorioMemoria{
		salas:          make(map[string]bool),
		historial:      make(map[string][]models.Mensaje),
		maxHistorial:   maxHistorial,
		rutaArchivoLog: rutaArchivoLog,
	}
}

// GuardarSala registra una nueva sala validando que no este vacia ni duplicada.
func (r *RepositorioMemoria) GuardarSala(nombre string) error {
	nombreLimpio := strings.TrimSpace(nombre)
	if len(nombreLimpio) < 2 || len(nombreLimpio) > 30 || strings.Contains(nombreLimpio, " ") {
		return ErrNombreSalaInvalido
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.salas[nombreLimpio] {
		return ErrSalaDuplicada
	}
	r.salas[nombreLimpio] = true
	r.historial[nombreLimpio] = make([]models.Mensaje, 0)
	return nil
}

// ExisteSala verifica de forma concurrente si una sala esta registrada.
func (r *RepositorioMemoria) ExisteSala(nombre string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.salas[nombre]
}

// ListarSalas devuelve los nombres de todas las salas activas ordenados alfabeticamente.
func (r *RepositorioMemoria) ListarSalas() ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	resultado := make([]string, 0, len(r.salas))
	for nombre := range r.salas {
		resultado = append(resultado, nombre)
	}
	sort.Strings(resultado)
	return resultado, nil
}

// GuardarMensaje agrega un mensaje al historial basico de su sala respetando maxHistorial.
func (r *RepositorioMemoria) GuardarMensaje(m models.Mensaje) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.salas[m.SalaDestino] {
		return ErrSalaInexistente
	}
	lista := append(r.historial[m.SalaDestino], m)
	if len(lista) > r.maxHistorial {
		lista = lista[len(lista)-r.maxHistorial:]
	}
	r.historial[m.SalaDestino] = lista
	return nil
}

// ObtenerHistorial retorna los ultimos 'lim' mensajes de la sala solicitada (RF-SW-02.7).
func (r *RepositorioMemoria) ObtenerHistorial(sala string, lim int) ([]models.Mensaje, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if !r.salas[sala] {
		return nil, ErrSalaInexistente
	}
	mensajes := r.historial[sala]
	if lim <= 0 || lim > len(mensajes) {
		lim = len(mensajes)
	}
	inicio := len(mensajes) - lim
	copia := make([]models.Mensaje, lim)
	copy(copia, mensajes[inicio:])
	return copia, nil
}

// RegistrarEvento escribe una linea con marca de tiempo en el archivo de auditoria en disco.
func (r *RepositorioMemoria) RegistrarEvento(linea string) error {
	if strings.TrimSpace(r.rutaArchivoLog) == "" {
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	archivo, err := os.OpenFile(r.rutaArchivoLog, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("error abriendo archivo de log: %w", err)
	}
	defer archivo.Close()

	registro := fmt.Sprintf("[%s] %s\n", time.Now().Format("2006-01-02 15:04:05.000"), linea)
	if _, err := archivo.WriteString(registro); err != nil {
		return fmt.Errorf("error escribiendo en archivo de log: %w", err)
	}
	return nil
}
