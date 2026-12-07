package chatserver

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"sync"

	"proyecto-integrador/app-go/internal/models"
)

// ConexionCliente encapsula el socket TCP/TLS y la sesion activa de cada cliente conectado.
type ConexionCliente struct {
	ID         string
	Sesion     models.SesionUsuario
	SalaActual string
	socketConn net.Conn
	scanner    *bufio.Scanner
	writerMu   sync.Mutex
}

// NuevaConexionCliente inicializa la conexion y el lector de lineas JSON con buffer seguro.
func NuevaConexionCliente(id string, conn net.Conn) *ConexionCliente {
	scanner := bufio.NewScanner(conn)
	// Buffer de hasta 64 KB para poder leer y rechazar adecuadamente mensajes > 1024 bytes (CP-21)
	scanner.Buffer(make([]byte, 0, 4096), 65536)
	return &ConexionCliente{
		ID:         id,
		SalaActual: "General",
		socketConn: conn,
		scanner:    scanner,
	}
}

// Enviar implementa la interfaz models.MessageSender para transmitir un mensaje de chat al cliente.
func (c *ConexionCliente) Enviar(m models.Mensaje) error {
	resp := models.RespuestaServidor{
		Tipo:    "MENSAJE",
		Codigo:  200,
		Sala:    m.SalaDestino,
		Mensaje: &m,
	}
	return c.EnviarRespuesta(resp)
}

// EnviarRespuesta serializa una RespuestaServidor a JSON delimitado por salto de linea.
func (c *ConexionCliente) EnviarRespuesta(resp models.RespuestaServidor) error {
	datos, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	datos = append(datos, '\n')

	c.writerMu.Lock()
	defer c.writerMu.Unlock()
	_, err = c.socketConn.Write(datos)
	return err
}

// LeerComando lee la siguiente trama JSON del socket y la decodifica en ComandoPeticion.
func (c *ConexionCliente) LeerComando() (models.ComandoPeticion, error) {
	if !c.scanner.Scan() {
		if err := c.scanner.Err(); err != nil {
			return models.ComandoPeticion{}, err
		}
		return models.ComandoPeticion{}, errors.New("conexion cerrada por el cliente")
	}

	var cmd models.ComandoPeticion
	if err := json.Unmarshal(c.scanner.Bytes(), &cmd); err != nil {
		return models.ComandoPeticion{}, err
	}
	return cmd, nil
}

// TieneSesionValida comprueba en memoria si el cliente posee un token vigente.
func (c *ConexionCliente) TieneSesionValida() (bool, error) {
	if c.Sesion.EstaVencida() {
		return false, errors.New("sesion vencida o no iniciada")
	}
	return true, nil
}

// Cerrar libera el socket TCP/TLS del cliente.
func (c *ConexionCliente) Cerrar() error {
	if c.socketConn == nil {
		return nil
	}
	return c.socketConn.Close()
}
