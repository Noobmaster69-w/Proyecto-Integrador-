package chatclient

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"proyecto-integrador/app-go/internal/models"
)

// ClienteChat gestiona la conexion TCP/TLS, el token en RAM y el envio/recepcion JSON.
type ClienteChat struct {
	servidorAddr  string
	tlsEnabled    bool
	tlsSkipVerify bool
	sesion        models.SesionUsuario
	salaActual    string
	socketConn    net.Conn
	writerMu      sync.Mutex
	mu            sync.RWMutex
	conectado     bool
	onRespuesta   func(models.RespuestaServidor)
	loginChan     chan models.RespuestaServidor
}

// NuevoClienteChat instancia un cliente desacoplado de la interfaz de usuario (UIApp depende de ClienteChat).
func NuevoClienteChat(servidorAddr string, tlsEnabled bool, tlsSkipVerify bool) *ClienteChat {
	return &ClienteChat{
		servidorAddr:  servidorAddr,
		tlsEnabled:    tlsEnabled,
		tlsSkipVerify: tlsSkipVerify,
		salaActual:    "General",
		loginChan:     make(chan models.RespuestaServidor, 1),
	}
}

// RegistrarManejador permite a UIApp suscribirse a los mensajes y respuestas del servidor.
func (c *ClienteChat) RegistrarManejador(fn func(models.RespuestaServidor)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onRespuesta = fn
}

// Conectar abre el socket TCP o TLS hacia el servidor central de chat.
func (c *ClienteChat) Conectar() error {
	var conn net.Conn
	var err error

	if c.tlsEnabled {
		cfg := &tls.Config{InsecureSkipVerify: c.tlsSkipVerify}
		conn, err = tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", c.servidorAddr, cfg)
	} else {
		conn, err = net.DialTimeout("tcp", c.servidorAddr, 5*time.Second)
	}
	if err != nil {
		return fmt.Errorf("no se pudo conectar a %s: %w", c.servidorAddr, err)
	}

	c.mu.Lock()
	c.socketConn = conn
	c.conectado = true
	c.mu.Unlock()
	return nil
}

// EstaConectado indica si el socket con el servidor sigue abierto.
func (c *ClienteChat) EstaConectado() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.conectado
}

// ObtenerSalaActual retorna el nombre de la sala en la que participa el usuario.
func (c *ClienteChat) ObtenerSalaActual() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.salaActual
}

// ObtenerSesion retorna una copia de la sesion activa en memoria.
func (c *ClienteChat) ObtenerSesion() models.SesionUsuario {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sesion
}

func (c *ClienteChat) enviarComando(cmd models.ComandoPeticion) error {
	c.mu.RLock()
	conn := c.socketConn
	activo := c.conectado
	c.mu.RUnlock()

	if !activo || conn == nil {
		return errors.New("no hay conexion activa con el servidor")
	}

	datos, err := json.Marshal(cmd)
	if err != nil {
		return err
	}
	datos = append(datos, '\n')

	c.writerMu.Lock()
	defer c.writerMu.Unlock()
	_, err = conn.Write(datos)
	return err
}

// IniciarSesion envia las credenciales al servidor Go para validacion en FastAPI (nunca guarda la clave).
func (c *ClienteChat) IniciarSesion(u string, p string) (models.RespuestaServidor, error) {
	cmd := models.ComandoPeticion{
		Accion:   models.AccionLogin,
		Usuario:  u,
		Password: p,
	}
	if err := c.enviarComando(cmd); err != nil {
		return models.RespuestaServidor{}, err
	}

	select {
	case resp := <-c.loginChan:
		if resp.Codigo == 200 {
			c.mu.Lock()
			c.sesion = models.NuevaSesion(u, resp.Rol, resp.Token, time.Now().Add(30*time.Minute))
			if resp.Sala != "" {
				c.salaActual = resp.Sala
			}
			c.mu.Unlock()
		}
		return resp, nil
	case <-time.After(5 * time.Second):
		return models.RespuestaServidor{}, errors.New("tiempo de espera agotado al iniciar sesion")
	}
}

// Enviar implementa models.MessageSender para enviar un mensaje de chat a la sala actual.
func (c *ClienteChat) Enviar(m models.Mensaje) error {
	c.mu.RLock()
	token := c.sesion.ObtenerToken()
	sala := m.SalaDestino
	if sala == "" {
		sala = c.salaActual
	}
	c.mu.RUnlock()

	return c.enviarComando(models.ComandoPeticion{
		Accion:    models.AccionEnviar,
		Token:     token,
		Sala:      sala,
		Contenido: m.Contenido,
	})
}

// SolicitarHistorial pide al servidor los ultimos mensajes de la sala indicada (RF-SW-02.7).
func (c *ClienteChat) SolicitarHistorial(sala string, lim int) error {
	c.mu.RLock()
	token := c.sesion.ObtenerToken()
	if sala == "" {
		sala = c.salaActual
	}
	c.mu.RUnlock()

	return c.enviarComando(models.ComandoPeticion{
		Accion: models.AccionHistorial,
		Token:  token,
		Sala:   sala,
		Limite: lim,
	})
}

// SolicitarListado solicita el listado de salas activas y usuarios conectados.
func (c *ClienteChat) SolicitarListado() error {
	c.mu.RLock()
	token := c.sesion.ObtenerToken()
	c.mu.RUnlock()

	return c.enviarComando(models.ComandoPeticion{
		Accion: models.AccionListar,
		Token:  token,
	})
}

// UnirseSala cambia la sala activa del cliente.
func (c *ClienteChat) UnirseSala(sala string) error {
	c.mu.RLock()
	token := c.sesion.ObtenerToken()
	c.mu.RUnlock()

	return c.enviarComando(models.ComandoPeticion{
		Accion: models.AccionUnirse,
		Token:  token,
		Sala:   sala,
	})
}

// CrearSala envia el comando administrativo para registrar una nueva sala.
func (c *ClienteChat) CrearSala(nombre string) error {
	c.mu.RLock()
	token := c.sesion.ObtenerToken()
	c.mu.RUnlock()

	return c.enviarComando(models.ComandoPeticion{
		Accion: models.AccionCrearSala,
		Token:  token,
		Sala:   nombre,
	})
}

// ExpulsarUsuario envia el comando administrativo para desconectar a otro usuario.
func (c *ClienteChat) ExpulsarUsuario(objetivo string) error {
	c.mu.RLock()
	token := c.sesion.ObtenerToken()
	c.mu.RUnlock()

	return c.enviarComando(models.ComandoPeticion{
		Accion:   models.AccionExpulsar,
		Token:    token,
		Objetivo: objetivo,
	})
}

// CerrarSesion envia SALIR y cierra ordenadamente el socket TCP/TLS.
func (c *ClienteChat) CerrarSesion() error {
	_ = c.enviarComando(models.ComandoPeticion{Accion: models.AccionSalir})
	c.mu.Lock()
	c.conectado = false
	conn := c.socketConn
	c.mu.Unlock()
	if conn != nil {
		return conn.Close()
	}
	return nil
}

// EscucharServidor corre en una goroutine leyendo tramas JSON del servidor sin bloquear el teclado.
func (c *ClienteChat) EscucharServidor() error {
	c.mu.RLock()
	conn := c.socketConn
	c.mu.RUnlock()
	if conn == nil {
		return errors.New("socket no inicializado")
	}

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 4096), 65536)

	for scanner.Scan() {
		var resp models.RespuestaServidor
		if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
			continue
		}

		// Si estamos esperando respuesta de login (sin sesion activa aun)
		c.mu.RLock()
		sinSesion := c.sesion.ObtenerToken() == ""
		cb := c.onRespuesta
		c.mu.RUnlock()

		if sinSesion && (resp.Token != "" || resp.Tipo == "ERROR") {
			select {
			case c.loginChan <- resp:
				continue
			default:
			}
		}

		if resp.Tipo == "OK" && resp.Sala != "" {
			c.mu.Lock()
			c.salaActual = resp.Sala
			c.mu.Unlock()
		}

		if cb != nil {
			cb(resp)
		}
	}

	c.mu.Lock()
	c.conectado = false
	cb := c.onRespuesta
	c.mu.Unlock()

	if cb != nil {
		cb(models.RespuestaServidor{
			Tipo:    "INFO",
			Codigo:  0,
			Detalle: "Conexion finalizada con el servidor.",
		})
	}
	return scanner.Err()
}
