package chatclient

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"sync"

	"proyecto-integrador/app-go/internal/models"
)

// UIApp implementa la interfaz de consola accesible (RNF-05) y compone a ClienteChat (UIApp --> ClienteChat).
type UIApp struct {
	cliente  *ClienteChat
	sinColor bool
	reader   *bufio.Reader
	muSalida sync.Mutex
}

// NuevaUIApp crea la interfaz de consola enlazando el callback de respuestas del ClienteChat.
func NuevaUIApp(cliente *ClienteChat) *UIApp {
	ui := &UIApp{
		cliente:  cliente,
		sinColor: strings.TrimSpace(os.Getenv("NO_COLOR")) != "",
		reader:   bufio.NewReader(os.Stdin),
	}
	ui.cliente.RegistrarManejador(ui.manejarRespuesta)
	return ui
}

// Ejecutar coordina conexion, autenticacion, menu y bucle interactivo sin cerrarse ante entradas invalidas.
func (u *UIApp) Ejecutar() error {
	fmt.Println("========================================================================")
	fmt.Println("   PLATAFORMA DE CHAT EMPRESARIAL UIDE - CLIENTE GO v1.0")
	fmt.Println("========================================================================")

	if err := u.cliente.Conectar(); err != nil {
		u.MostrarError(503, err.Error())
		return err
	}

	// Goroutine de recepcion asincrona (RF-SW-02.3)
	go func() {
		_ = u.cliente.EscucharServidor()
	}()

	// Bucle de inicio de sesion (no se cierra ante credenciales incorrectas)
	for {
		if !u.cliente.EstaConectado() {
			return nil
		}
		usuario, err := u.LeerEntradaUsuario("Usuario (o escriba /salir): ")
		if err != nil {
			return err
		}
		if strings.EqualFold(usuario, "/salir") {
			_ = u.cliente.CerrarSesion()
			return nil
		}
		password, err := u.LeerEntradaUsuario("Contrasena: ")
		if err != nil {
			return err
		}

		u.MostrarInfo("Validando credenciales con el servicio de autenticacion...")
		resp, err := u.cliente.IniciarSesion(usuario, password)
		// Descartar variable local de contrasena inmediatamente
		password = ""

		if err != nil {
			u.MostrarError(503, err.Error())
			continue
		}
		if resp.Codigo != 200 {
			u.MostrarError(resp.Codigo, resp.Detalle)
			continue
		}

		u.MostrarOK(resp.Detalle)
		break
	}

	u.MostrarMenu()

	// Bucle principal de comandos y mensajeria
	for {
		if !u.cliente.EstaConectado() {
			return nil
		}
		prompt := fmt.Sprintf("[%s] > ", u.cliente.ObtenerSalaActual())
		entrada, err := u.LeerEntradaUsuario(prompt)
		if err != nil {
			_ = u.cliente.CerrarSesion()
			return nil
		}

		if entrada == "" {
			u.MostrarError(400, "Entrada vacia. Escriba un mensaje o un comando (/ayuda).")
			continue
		}

		if strings.HasPrefix(entrada, "/") {
			salir := u.procesarComandoLocal(entrada)
			if salir {
				return nil
			}
			continue
		}

		// Envio de mensaje a la sala actual
		msg := models.Mensaje{
			SalaDestino: u.cliente.ObtenerSalaActual(),
			Contenido:   entrada,
		}
		if err := u.cliente.Enviar(msg); err != nil {
			u.MostrarError(500, "No se pudo enviar el mensaje: "+err.Error())
		}
	}
}

func (u *UIApp) procesarComandoLocal(entrada string) bool {
	partes := strings.Fields(entrada)
	if len(partes) == 0 {
		return false
	}
	comando := strings.ToLower(partes[0])

	switch comando {
	case "/ayuda":
		u.MostrarMenu()
	case "/salir":
		_ = u.cliente.CerrarSesion()
		u.MostrarInfo("Saliendo del cliente de chat...")
		return true
	case "/listar":
		if err := u.cliente.SolicitarListado(); err != nil {
			u.MostrarError(500, err.Error())
		}
	case "/historial":
		sala := u.cliente.ObtenerSalaActual()
		if len(partes) >= 2 {
			sala = partes[1]
		}
		if err := u.cliente.SolicitarHistorial(sala, 20); err != nil {
			u.MostrarError(500, err.Error())
		}
	case "/unirse":
		if len(partes) < 2 {
			u.MostrarError(400, "Uso correcto: /unirse <nombre_sala>")
			return false
		}
		if err := u.cliente.UnirseSala(partes[1]); err != nil {
			u.MostrarError(500, err.Error())
		}
	case "/crear-sala":
		if len(partes) < 2 {
			u.MostrarError(400, "Uso correcto: /crear-sala <nombre_sala>")
			return false
		}
		if err := u.cliente.CrearSala(partes[1]); err != nil {
			u.MostrarError(500, err.Error())
		}
	case "/expulsar":
		if len(partes) < 2 {
			u.MostrarError(400, "Uso correcto: /expulsar <usuario>")
			return false
		}
		if err := u.cliente.ExpulsarUsuario(partes[1]); err != nil {
			u.MostrarError(500, err.Error())
		}
	default:
		u.MostrarError(400, fmt.Sprintf("Comando no reconocido: '%s'. Use /ayuda para ver las opciones.", comando))
	}
	return false
}

func (u *UIApp) manejarRespuesta(resp models.RespuestaServidor) {
	switch resp.Tipo {
	case "MENSAJE":
		if resp.Mensaje != nil {
			u.MostrarMensaje(*resp.Mensaje)
		}
	case "HISTORIAL":
		u.MostrarHistorial(resp.Sala, resp.Historial)
	case "OK":
		u.MostrarOK(resp.Detalle)
	case "ERROR":
		u.MostrarError(resp.Codigo, resp.Detalle)
	default:
		u.MostrarInfo(resp.Detalle)
	}
}

// MostrarMenu despliega los comandos operables 100% por teclado (RNF-05).
func (u *UIApp) MostrarMenu() {
	u.muSalida.Lock()
	defer u.muSalida.Unlock()
	fmt.Println("------------------------------------------------------------------------")
	fmt.Println("COMANDOS DISPONIBLES (Operacion 100% por teclado):")
	fmt.Println("  <texto> + [ENTER]         -> Enviar mensaje a la sala actual")
	fmt.Println("  /historial [sala]         -> Consultar historial basico de la sala")
	fmt.Println("  /listar                   -> Listar salas activas y usuarios conectados")
	fmt.Println("  /unirse <nombre_sala>     -> Cambiar de sala departamental")
	fmt.Println("  /crear-sala <nombre_sala> -> [Solo Admin] Crear nueva sala")
	fmt.Println("  /expulsar <usuario>       -> [Solo Admin] Desconectar usuario")
	fmt.Println("  /ayuda                    -> Mostrar este menu nuevamente")
	fmt.Println("  /salir                    -> Cerrar sesion de forma segura")
	fmt.Println("------------------------------------------------------------------------")
}

// LeerEntradaUsuario captura una linea desde teclado eliminando saltos de linea de Windows/Linux.
func (u *UIApp) LeerEntradaUsuario(prompt string) (string, error) {
	u.muSalida.Lock()
	fmt.Print(prompt)
	u.muSalida.Unlock()

	linea, err := u.reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(linea), nil
}

// MostrarMensaje presenta un mensaje entrante con prefijo textual accesible (independiente del color).
func (u *UIApp) MostrarMensaje(m models.Mensaje) {
	u.muSalida.Lock()
	defer u.muSalida.Unlock()
	hora := m.Timestamp.Format("15:04:05")
	fmt.Printf("\n[%s] [MENSAJE] [%s] %s: %s\n", hora, m.SalaDestino, m.Remitente, m.Contenido)
}

// MostrarHistorial presenta los mensajes recuperados del historial basico de la sala (RF-SW-02.7).
func (u *UIApp) MostrarHistorial(sala string, msgs []models.Mensaje) {
	u.muSalida.Lock()
	defer u.muSalida.Unlock()
	fmt.Printf("\n+----------------------------------------------------------------------+\n")
	fmt.Printf("| HISTORIAL BASICO DE MENSAJES - SALA: %s (%d mensajes)\n", sala, len(msgs))
	if len(msgs) == 0 {
		fmt.Println("| [INFO] No existen mensajes previos registrados en esta sala.")
	} else {
		for _, m := range msgs {
			fmt.Printf("| [%s] %s: %s\n", m.Timestamp.Format("15:04:05"), m.Remitente, m.Contenido)
		}
	}
	fmt.Println("+----------------------------------------------------------------------+")
}

// MostrarError presenta cualquier error con codigo y etiqueta textual [ERROR <cod>] (RNF-05).
func (u *UIApp) MostrarError(cod int, msg string) {
	u.muSalida.Lock()
	defer u.muSalida.Unlock()
	fmt.Printf("\n[ERROR %d] %s\n", cod, msg)
}

// MostrarOK presenta confirmaciones con etiqueta textual [OK].
func (u *UIApp) MostrarOK(msg string) {
	u.muSalida.Lock()
	defer u.muSalida.Unlock()
	fmt.Printf("\n[OK] %s\n", msg)
}

// MostrarInfo presenta avisos informativos con etiqueta textual [INFO].
func (u *UIApp) MostrarInfo(msg string) {
	u.muSalida.Lock()
	defer u.muSalida.Unlock()
	fmt.Printf("\n[INFO] %s\n", msg)
}
