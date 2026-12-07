package chatserver

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"proyecto-integrador/app-go/internal/auth"
	"proyecto-integrador/app-go/internal/models"
	"proyecto-integrador/app-go/internal/storage"
)

// Errores de autorizacion y operacion del servidor.
var (
	ErrPermisoDenegado     error = errors.New("acceso denegado: se requiere rol Administrador")
	ErrUsuarioNoEncontrado error = errors.New("el usuario indicado no esta conectado")
)

// ServidorChat administra conexiones TCP/TLS concurrentes, sesiones, salas e historial.
type ServidorChat struct {
	host        string
	puerto      string
	maxBytes    int
	tlsEnabled  bool
	tlsCertFile string
	tlsKeyFile  string
	clientes    map[string]*ConexionCliente
	salas       map[string]*SalaChat
	auth        auth.Autenticador
	repo        storage.RepositorioChat
	mu          sync.RWMutex
	listener    net.Listener
	seqID       int
}

// NuevoServidorChat compone el servidor con su Autenticador y su RepositorioChat (sin herencia).
func NuevoServidorChat(
	host string,
	puerto string,
	maxBytes int,
	tlsEnabled bool,
	tlsCertFile string,
	tlsKeyFile string,
	autenticador auth.Autenticador,
	repositorio storage.RepositorioChat,
) *ServidorChat {
	if maxBytes <= 0 {
		maxBytes = 1024
	}
	srv := &ServidorChat{
		host:        host,
		puerto:      puerto,
		maxBytes:    maxBytes,
		tlsEnabled:  tlsEnabled,
		tlsCertFile: tlsCertFile,
		tlsKeyFile:  tlsKeyFile,
		clientes:    make(map[string]*ConexionCliente),
		salas:       make(map[string]*SalaChat),
		auth:        autenticador,
		repo:        repositorio,
	}
	// Crear la sala predeterminada "General" al arrancar
	_ = srv.repo.GuardarSala("General")
	srv.salas["General"] = NuevaSalaChat("General")
	return srv
}

// Iniciar abre el puerto TCP (o TLS si esta habilitado) y acepta clientes concurrentes.
func (s *ServidorChat) Iniciar() error {
	direccion := net.JoinHostPort(s.host, s.puerto)
	var ln net.Listener
	var err error

	if s.tlsEnabled {
		cert, certErr := tls.LoadX509KeyPair(s.tlsCertFile, s.tlsKeyFile)
		if certErr != nil {
			return fmt.Errorf("error cargando certificados TLS: %w", certErr)
		}
		cfgTLS := &tls.Config{Certificates: []tls.Certificate{cert}}
		ln, err = tls.Listen("tcp", direccion, cfgTLS)
	} else {
		ln, err = net.Listen("tcp", direccion)
	}

	if err != nil {
		return fmt.Errorf("error iniciando servidor en %s: %w", direccion, err)
	}
	return s.IniciarEnListener(ln)
}

// IniciarEnListener acepta conexiones sobre un net.Listener existente (facilita pruebas automatizadas).
func (s *ServidorChat) IniciarEnListener(ln net.Listener) error {
	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()

	modo := "TCP"
	if s.tlsEnabled {
		modo = "TCP+TLS"
	}
	fmt.Printf("[OK] Servidor de Chat Go escuchando en %s (%s)\n", ln.Addr().String(), modo)
	_ = s.repo.RegistrarEvento(fmt.Sprintf("Servidor iniciado en %s (%s)", ln.Addr().String(), modo))

	for {
		conn, err := ln.Accept()
		if err != nil {
			// Salida controlada cuando se cierra el listener
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			continue
		}

		s.mu.Lock()
		s.seqID++
		idCliente := fmt.Sprintf("cli-%d", s.seqID)
		cliente := NuevaConexionCliente(idCliente, conn)
		s.clientes[idCliente] = cliente
		s.mu.Unlock()

		// Cada cliente se atiende en su propia goroutine concurrente (RNF-02)
		go s.manejarCliente(cliente)
	}
}

// Detener cierra el listener y desconecta a todos los clientes activos.
func (s *ServidorChat) Detener() error {
	s.mu.Lock()
	ln := s.listener
	ids := make([]string, 0, len(s.clientes))
	for id := range s.clientes {
		ids = append(ids, id)
	}
	s.mu.Unlock()

	for _, id := range ids {
		_ = s.EliminarCliente(id)
	}
	if ln != nil {
		return ln.Close()
	}
	return nil
}

// manejarCliente procesa el ciclo de vida de cada conexion y valida la sesion en cada accion protegida.
func (s *ServidorChat) manejarCliente(c *ConexionCliente) {
	defer func() {
		_ = s.EliminarCliente(c.ID)
	}()

	_ = c.EnviarRespuesta(models.RespuestaServidor{
		Tipo:    "INFO",
		Codigo:  200,
		Detalle: "Conectado al Servidor Central de Chat Go. Inicie sesion para continuar.",
	})

	for {
		cmd, err := c.LeerComando()
		if err != nil {
			// Desconexion normal o abrupta (RNF-07)
			return
		}

		accion := strings.ToUpper(strings.TrimSpace(cmd.Accion))
		if accion == models.AccionSalir {
			_ = c.EnviarRespuesta(models.RespuestaServidor{
				Tipo:    "OK",
				Codigo:  200,
				Detalle: "Sesion cerrada correctamente.",
			})
			return
		}

		if accion == models.AccionLogin {
			s.procesarLogin(c, cmd)
			continue
		}

		// Control obligatorio de sesion para toda operacion protegida (RF-SW-03)
		token := strings.TrimSpace(cmd.Token)
		if token == "" {
			token = c.Sesion.ObtenerToken()
		}
		if token == "" {
			_ = c.EnviarRespuesta(models.RespuestaServidor{
				Tipo:    "ERROR",
				Codigo:  401,
				Detalle: "Sesion no iniciada. Debe autenticarse primero.",
			})
			continue
		}

		if ok, _ := c.TieneSesionValida(); !ok && cmd.Token == "" {
			_ = c.EnviarRespuesta(models.RespuestaServidor{
				Tipo:    "ERROR",
				Codigo:  401,
				Detalle: "Sesion vencida, inicie sesion nuevamente.",
			})
			continue
		}

		sesionVerificada, errAuth := s.auth.VerificarToken(token)
		if errAuth != nil {
			if errors.Is(errAuth, auth.ErrServicioNoDisponible) {
				_ = c.EnviarRespuesta(models.RespuestaServidor{
					Tipo:    "ERROR",
					Codigo:  503,
					Detalle: "Servicio de autenticacion FastAPI no disponible.",
				})
			} else {
				_ = c.EnviarRespuesta(models.RespuestaServidor{
					Tipo:    "ERROR",
					Codigo:  401,
					Detalle: "Sesion vencida o token invalido, inicie sesion nuevamente.",
				})
			}
			continue
		}
		c.Sesion = sesionVerificada

		switch accion {
		case models.AccionEnviar:
			s.procesarEnvioMensaje(c, cmd)
		case models.AccionListar:
			listado, errList := s.ListarSalasYUsuarios()
			if errList != nil {
				_ = c.EnviarRespuesta(models.RespuestaServidor{Tipo: "ERROR", Codigo: 500, Detalle: errList.Error()})
			} else {
				_ = c.EnviarRespuesta(models.RespuestaServidor{Tipo: "OK", Codigo: 200, Detalle: listado})
			}
		case models.AccionHistorial:
			salaObj := strings.TrimSpace(cmd.Sala)
			if salaObj == "" {
				salaObj = c.SalaActual
			}
			historial, errHist := s.ConsultarHistorial(salaObj, cmd.Limite)
			if errHist != nil {
				_ = c.EnviarRespuesta(models.RespuestaServidor{Tipo: "ERROR", Codigo: 404, Detalle: errHist.Error()})
			} else {
				_ = c.EnviarRespuesta(models.RespuestaServidor{
					Tipo:      "HISTORIAL",
					Codigo:    200,
					Sala:      salaObj,
					Historial: historial,
					Detalle:   fmt.Sprintf("Historial basico de sala '%s' (%d mensajes).", salaObj, len(historial)),
				})
			}
		case models.AccionCrearSala:
			errCrear := s.CrearSala(c, cmd.Sala)
			if errCrear != nil {
				codigo := 400
				if errors.Is(errCrear, ErrPermisoDenegado) {
					codigo = 403
				} else if errors.Is(errCrear, storage.ErrSalaDuplicada) {
					codigo = 409
				}
				_ = c.EnviarRespuesta(models.RespuestaServidor{Tipo: "ERROR", Codigo: codigo, Detalle: errCrear.Error()})
			} else {
				_ = c.EnviarRespuesta(models.RespuestaServidor{
					Tipo:    "OK",
					Codigo:  200,
					Detalle: fmt.Sprintf("Sala '%s' creada correctamente.", strings.TrimSpace(cmd.Sala)),
				})
			}
		case models.AccionUnirse:
			errUnir := s.unirseASala(c, cmd.Sala)
			if errUnir != nil {
				_ = c.EnviarRespuesta(models.RespuestaServidor{Tipo: "ERROR", Codigo: 404, Detalle: errUnir.Error()})
			} else {
				_ = c.EnviarRespuesta(models.RespuestaServidor{
					Tipo:    "OK",
					Codigo:  200,
					Sala:    c.SalaActual,
					Detalle: fmt.Sprintf("Te uniste a la sala '%s'.", c.SalaActual),
				})
			}
		case models.AccionExpulsar:
			errExp := s.ExpulsarCliente(c, cmd.Objetivo)
			if errExp != nil {
				codigo := 404
				if errors.Is(errExp, ErrPermisoDenegado) {
					codigo = 403
				}
				_ = c.EnviarRespuesta(models.RespuestaServidor{Tipo: "ERROR", Codigo: codigo, Detalle: errExp.Error()})
			} else {
				_ = c.EnviarRespuesta(models.RespuestaServidor{
					Tipo:    "OK",
					Codigo:  200,
					Detalle: fmt.Sprintf("El usuario '%s' ha sido desconectado del servidor.", cmd.Objetivo),
				})
			}
		default:
			_ = c.EnviarRespuesta(models.RespuestaServidor{
				Tipo:    "ERROR",
				Codigo:  400,
				Detalle: fmt.Sprintf("Accion desconocida: '%s'.", cmd.Accion),
			})
		}
	}
}

func (s *ServidorChat) procesarLogin(c *ConexionCliente, cmd models.ComandoPeticion) {
	inicio := time.Now()
	sesion, err := s.AutenticarCliente(cmd.Usuario, cmd.Password)
	// Descartar la contrasena inmediatamente tras la llamada (nunca se guarda en Go)
	cmd.Password = ""
	latenciaMs := time.Since(inicio).Milliseconds()

	if err != nil {
		codigo := 401
		detalle := "Credenciales invalidas. Verifique su usuario y contrasena."
		if errors.Is(err, auth.ErrServicioNoDisponible) {
			codigo = 503
			detalle = "Servicio de autenticacion FastAPI sin respuesta."
		}
		_ = s.repo.RegistrarEvento(fmt.Sprintf("Login fallido usuario=%s codigo=%d latencia=%dms", cmd.Usuario, codigo, latenciaMs))
		_ = c.EnviarRespuesta(models.RespuestaServidor{Tipo: "ERROR", Codigo: codigo, Detalle: detalle})
		return
	}

	c.Sesion = sesion
	c.SalaActual = "General"

	s.mu.RLock()
	salaGeneral := s.salas["General"]
	s.mu.RUnlock()
	if salaGeneral != nil {
		_ = salaGeneral.AgregarMiembro(c)
	}

	_ = s.repo.RegistrarEvento(fmt.Sprintf("Login exitoso usuario=%s rol=%s latencia=%dms", sesion.Usuario, sesion.Rol, latenciaMs))
	_ = c.EnviarRespuesta(models.RespuestaServidor{
		Tipo:    "OK",
		Codigo:  200,
		Token:   sesion.ObtenerToken(),
		Rol:     sesion.Rol,
		Sala:    c.SalaActual,
		Detalle: fmt.Sprintf("Sesion iniciada correctamente. Usuario: %s | Rol: %s | Sala: %s", sesion.Usuario, sesion.Rol, c.SalaActual),
	})
}

func (s *ServidorChat) procesarEnvioMensaje(c *ConexionCliente, cmd models.ComandoPeticion) {
	salaDestino := strings.TrimSpace(cmd.Sala)
	if salaDestino == "" {
		salaDestino = c.SalaActual
	}

	msg := models.Mensaje{
		Remitente:   c.Sesion.Usuario,
		SalaDestino: salaDestino,
		Contenido:   cmd.Contenido,
		Timestamp:   time.Now(),
	}

	if err := msg.ValidarLongitud(s.maxBytes); err != nil {
		if errors.Is(err, models.ErrMensajeLargo) {
			_ = c.EnviarRespuesta(models.RespuestaServidor{
				Tipo:    "ERROR",
				Codigo:  413,
				Detalle: fmt.Sprintf("Mensaje supera el limite maximo de %d bytes.", s.maxBytes),
			})
			return
		}
		_ = c.EnviarRespuesta(models.RespuestaServidor{
			Tipo:    "ERROR",
			Codigo:  400,
			Detalle: "El mensaje no puede estar vacio.",
		})
		return
	}

	s.mu.RLock()
	sala, existe := s.salas[salaDestino]
	s.mu.RUnlock()
	if !existe {
		_ = c.EnviarRespuesta(models.RespuestaServidor{
			Tipo:    "ERROR",
			Codigo:  400,
			Detalle: fmt.Sprintf("La sala '%s' no existe.", salaDestino),
		})
		return
	}

	inicio := time.Now()
	_ = s.repo.GuardarMensaje(msg)
	_ = sala.DifundirMensaje(msg)
	latenciaMs := time.Since(inicio).Milliseconds()

	_ = s.repo.RegistrarEvento(fmt.Sprintf("Mensaje difundido sala=%s remitente=%s bytes=%d latencia=%dms", salaDestino, msg.Remitente, len([]byte(msg.Contenido)), latenciaMs))
}

func (s *ServidorChat) unirseASala(c *ConexionCliente, nuevaSala string) error {
	nombre := strings.TrimSpace(nuevaSala)
	s.mu.RLock()
	salaDestino, existe := s.salas[nombre]
	salaAnterior := s.salas[c.SalaActual]
	s.mu.RUnlock()

	if !existe {
		return storage.ErrSalaInexistente
	}
	if salaAnterior != nil {
		_ = salaAnterior.RemoverMiembro(c.ID)
	}
	c.SalaActual = nombre
	return salaDestino.AgregarMiembro(c)
}

// AutenticarCliente delega la validacion de credenciales a la interfaz Autenticador (FastAPI).
func (s *ServidorChat) AutenticarCliente(u string, p string) (models.SesionUsuario, error) {
	return s.auth.ValidarCredenciales(u, p)
}

// CrearSala permite a un Administrador crear una nueva sala departamental (RF-SW-02.5).
func (s *ServidorChat) CrearSala(admin *ConexionCliente, nombre string) error {
	if admin == nil || admin.Sesion.Rol != "Administrador" {
		return ErrPermisoDenegado
	}
	nombreLimpio := strings.TrimSpace(nombre)
	if err := s.repo.GuardarSala(nombreLimpio); err != nil {
		return err
	}

	s.mu.Lock()
	s.salas[nombreLimpio] = NuevaSalaChat(nombreLimpio)
	s.mu.Unlock()

	_ = s.repo.RegistrarEvento(fmt.Sprintf("Sala creada nombre=%s admin=%s", nombreLimpio, admin.Sesion.Usuario))
	return nil
}

// ListarSalasYUsuarios construye el resumen de salas activas y usuarios conectados (RF-SW-02.4).
func (s *ServidorChat) ListarSalasYUsuarios() (string, error) {
	nombresSalas, err := s.repo.ListarSalas()
	if err != nil {
		return "", err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	partesSalas := make([]string, 0, len(nombresSalas))
	for _, nom := range nombresSalas {
		cant := 0
		if sala, ok := s.salas[nom]; ok {
			cant = sala.CantidadMiembros()
		}
		partesSalas = append(partesSalas, fmt.Sprintf("%s (%d usuarios)", nom, cant))
	}

	usuarios := make([]string, 0, len(s.clientes))
	for _, cli := range s.clientes {
		if cli.Sesion.Usuario != "" {
			usuarios = append(usuarios, cli.Sesion.Usuario)
		}
	}
	sort.Strings(usuarios)

	return fmt.Sprintf("Salas activas: %s | Conectados (%d): %s",
		strings.Join(partesSalas, ", "),
		len(usuarios),
		strings.Join(usuarios, ", "),
	), nil
}

// ConsultarHistorial retorna los ultimos mensajes registrados en una sala (RF-SW-02.7).
func (s *ServidorChat) ConsultarHistorial(sala string, lim int) ([]models.Mensaje, error) {
	return s.repo.ObtenerHistorial(sala, lim)
}

// ExpulsarCliente desconecta a un usuario objetivo si el solicitante tiene rol Administrador (RF-SW-02.6).
func (s *ServidorChat) ExpulsarCliente(admin *ConexionCliente, nombreUsuario string) error {
	if admin == nil || admin.Sesion.Rol != "Administrador" {
		return ErrPermisoDenegado
	}
	objetivo := strings.TrimSpace(nombreUsuario)
	if objetivo == "" {
		return ErrUsuarioNoEncontrado
	}

	s.mu.RLock()
	var clienteObjetivo *ConexionCliente
	for _, cli := range s.clientes {
		if cli.Sesion.Usuario == objetivo {
			clienteObjetivo = cli
			break
		}
	}
	s.mu.RUnlock()

	if clienteObjetivo == nil {
		return ErrUsuarioNoEncontrado
	}

	_ = clienteObjetivo.EnviarRespuesta(models.RespuestaServidor{
		Tipo:    "ERROR",
		Codigo:  403,
		Detalle: fmt.Sprintf("Has sido expulsado del servidor por el Administrador '%s'.", admin.Sesion.Usuario),
	})
	_ = s.EliminarCliente(clienteObjetivo.ID)
	_ = s.repo.RegistrarEvento(fmt.Sprintf("Usuario expulsado objetivo=%s admin=%s", objetivo, admin.Sesion.Usuario))
	return nil
}

// EliminarCliente retira la conexion del mapa global y de su sala activa liberando el socket (RNF-07).
func (s *ServidorChat) EliminarCliente(id string) error {
	s.mu.Lock()
	cli, existe := s.clientes[id]
	if !existe {
		s.mu.Unlock()
		return nil
	}
	delete(s.clientes, id)
	sala := s.salas[cli.SalaActual]
	usuario := cli.Sesion.Usuario
	s.mu.Unlock()

	if sala != nil {
		_ = sala.RemoverMiembro(id)
	}
	errCerrar := cli.Cerrar()
	_ = s.repo.RegistrarEvento(fmt.Sprintf("Cliente eliminado id=%s usuario=%s", id, usuario))
	return errCerrar
}
