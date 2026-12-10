package gui

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"proyecto-integrador/app-go/internal/chatclient"
	"proyecto-integrador/app-go/internal/models"
)

//go:embed web/*
var webFiles embed.FS

// Notificacion representa un mensaje de estado o error visible en pantalla sin cerrar la aplicacion.
type Notificacion struct {
	Tipo    string `json:"tipo"`
	Codigo  int    `json:"codigo"`
	Detalle string `json:"detalle"`
	Hora    string `json:"hora"`
}

// EstadoGUI agrupa los datos de presentacion actuales para la interfaz grafica.
type EstadoGUI struct {
	Autenticado   bool             `json:"autenticado"`
	Conectado     bool             `json:"conectado"`
	ServidorAddr  string           `json:"servidor_addr"`
	Usuario       string           `json:"usuario"`
	Rol           string           `json:"rol"`
	SalaActual    string           `json:"sala_actual"`
	Mensajes      []models.Mensaje `json:"mensajes"`
	Historial     []models.Mensaje `json:"historial"`
	HistorialSala string           `json:"historial_sala"`
	Listado       string           `json:"listado"`
	Notificacion  *Notificacion    `json:"notificacion,omitempty"`
}

// AppGUI expone la interfaz grafica web servida por Go reutilizando chatclient.ClienteChat.
// No duplica la logica de red ni de autenticacion: delega todas las operaciones a ClienteChat.
type AppGUI struct {
	servidorAddr  string
	tlsEnabled    bool
	tlsSkipVerify bool
	maxMsgBytes   int

	mu            sync.RWMutex
	opMu          sync.Mutex
	cliente       *chatclient.ClienteChat
	autenticado   bool
	mensajes      []models.Mensaje
	historial     []models.Mensaje
	historialSala string
	listado       string
	notificacion  *Notificacion

	esperaAccion string
	respChan     chan models.RespuestaServidor
}

// NuevaAppGUI crea la capa de presentacion grafica enlazada a la direccion del servidor Go.
func NuevaAppGUI(servidorAddr string, tlsEnabled bool, tlsSkipVerify bool, maxMsgBytes int) *AppGUI {
	if maxMsgBytes <= 0 {
		maxMsgBytes = 1024
	}
	return &AppGUI{
		servidorAddr:  servidorAddr,
		tlsEnabled:    tlsEnabled,
		tlsSkipVerify: tlsSkipVerify,
		maxMsgBytes:   maxMsgBytes,
		mensajes:      make([]models.Mensaje, 0),
		historial:     make([]models.Mensaje, 0),
	}
}

// Handler construye el enrutador HTTP que sirve los archivos estaticos y los endpoints de la GUI.
func (a *AppGUI) Handler() http.Handler {
	mux := http.NewServeMux()

	subFS, err := fs.Sub(webFiles, "web")
	if err == nil {
		mux.Handle("/", http.FileServer(http.FS(subFS)))
	}

	mux.HandleFunc("/api/estado", a.handleEstado)
	mux.HandleFunc("/api/login", a.handleLogin)
	mux.HandleFunc("/api/enviar", a.handleEnviar)
	mux.HandleFunc("/api/unirse", a.handleUnirse)
	mux.HandleFunc("/api/listar", a.handleListar)
	mux.HandleFunc("/api/historial", a.handleHistorial)
	mux.HandleFunc("/api/crear-sala", a.handleCrearSala)
	mux.HandleFunc("/api/expulsar", a.handleExpulsar)
	mux.HandleFunc("/api/logout", a.handleLogout)

	return mux
}

// Iniciar arranca el servidor HTTP local de la interfaz grafica.
func (a *AppGUI) Iniciar(direccionGUI string) error {
	srv := &http.Server{
		Addr:              direccionGUI,
		Handler:           a.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("[OK] Interfaz Grafica Go disponible en http://%s (Servidor Chat destino: %s)\n", direccionGUI, a.servidorAddr)
	return srv.ListenAndServe()
}

// manejarRespuesta recibe los eventos asincronos emitidos por chatclient.ClienteChat.
func (a *AppGUI) manejarRespuesta(cli *chatclient.ClienteChat, resp models.RespuestaServidor) {
	a.mu.Lock()
	// Ignorar callbacks tardios de conexiones cerradas previamente
	if a.cliente != cli {
		a.mu.Unlock()
		return
	}

	hora := time.Now().Format("15:04:05")

	switch resp.Tipo {
	case "MENSAJE":
		if resp.Mensaje != nil {
			a.mensajes = append(a.mensajes, *resp.Mensaje)
			if len(a.mensajes) > 200 {
				a.mensajes = a.mensajes[len(a.mensajes)-200:]
			}
		}
	case "HISTORIAL":
		a.historial = resp.Historial
		a.historialSala = resp.Sala
		a.notificacion = &Notificacion{
			Tipo:    "OK",
			Codigo:  resp.Codigo,
			Detalle: resp.Detalle,
			Hora:    hora,
		}
	case "OK":
		if strings.HasPrefix(resp.Detalle, "Salas activas:") {
			a.listado = resp.Detalle
		}
		a.notificacion = &Notificacion{
			Tipo:    "OK",
			Codigo:  resp.Codigo,
			Detalle: resp.Detalle,
			Hora:    hora,
		}
	case "ERROR":
		a.notificacion = &Notificacion{
			Tipo:    "ERROR",
			Codigo:  resp.Codigo,
			Detalle: resp.Detalle,
			Hora:    hora,
		}
		// Si la sesion vencio (401) o el usuario fue expulsado, volver a pantalla de inicio de sesion sin cerrar la app
		if resp.Codigo == 401 || strings.Contains(strings.ToLower(resp.Detalle), "expulsado") {
			a.autenticado = false
		}
	default:
		if resp.Codigo == 0 {
			// Desconexion inesperada del servidor Go
			if a.autenticado {
				a.autenticado = false
				a.notificacion = &Notificacion{
					Tipo:    "ERROR",
					Codigo:  503,
					Detalle: "El servidor de chat Go no responde o cerro la conexion. Verifique el servidor e inicie sesion nuevamente.",
					Hora:    hora,
				}
			}
		} else if resp.Detalle != "" {
			a.notificacion = &Notificacion{
				Tipo:    "INFO",
				Codigo:  resp.Codigo,
				Detalle: resp.Detalle,
				Hora:    hora,
			}
		}
	}

	// Entregar respuesta al handler sincronico que la espera (si corresponde)
	ch := a.respChan
	accion := a.esperaAccion
	entregar := false
	if ch != nil {
		if accion == models.AccionEnviar {
			if resp.Tipo == "MENSAJE" || resp.Tipo == "ERROR" || resp.Codigo == 0 {
				entregar = true
			}
		} else {
			if resp.Tipo != "MENSAJE" {
				entregar = true
			}
		}
	}
	a.mu.Unlock()

	if entregar && ch != nil {
		select {
		case ch <- resp:
		default:
		}
	}
}

func (a *AppGUI) registrarNotificacion(tipo string, codigo int, detalle string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.notificacion = &Notificacion{
		Tipo:    tipo,
		Codigo:  codigo,
		Detalle: detalle,
		Hora:    time.Now().Format("15:04:05"),
	}
}

func (a *AppGUI) obtenerEstado() EstadoGUI {
	a.mu.RLock()
	defer a.mu.RUnlock()

	est := EstadoGUI{
		Autenticado:   a.autenticado,
		ServidorAddr:  a.servidorAddr,
		SalaActual:    "General",
		Mensajes:      make([]models.Mensaje, len(a.mensajes)),
		Historial:     make([]models.Mensaje, len(a.historial)),
		HistorialSala: a.historialSala,
		Listado:       a.listado,
		Notificacion:  a.notificacion,
	}
	copy(est.Mensajes, a.mensajes)
	copy(est.Historial, a.historial)

	if a.cliente != nil {
		est.Conectado = a.cliente.EstaConectado()
		if a.autenticado {
			ses := a.cliente.ObtenerSesion()
			est.Usuario = ses.Usuario
			est.Rol = ses.Rol
			est.SalaActual = a.cliente.ObtenerSalaActual()
		}
	}
	return est
}

func escribirJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (a *AppGUI) handleEstado(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}
	escribirJSON(w, http.StatusOK, a.obtenerEstado())
}

type reqLogin struct {
	Usuario  string `json:"usuario"`
	Password string `json:"password"`
}

func (a *AppGUI) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}

	var req reqLogin
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.registrarNotificacion("ERROR", 400, "Formato de solicitud invalido.")
		escribirJSON(w, http.StatusBadRequest, a.obtenerEstado())
		return
	}

	usuario := strings.TrimSpace(req.Usuario)
	password := req.Password
	req.Password = ""

	if usuario == "" || strings.TrimSpace(password) == "" {
		a.registrarNotificacion("ERROR", 400, "Debe ingresar usuario y contrasena.")
		escribirJSON(w, http.StatusBadRequest, a.obtenerEstado())
		return
	}

	a.opMu.Lock()
	defer a.opMu.Unlock()

	// Cerrar conexion previa si existia antes de crear un nuevo ClienteChat
	a.mu.Lock()
	cliAnterior := a.cliente
	a.cliente = nil
	a.autenticado = false
	a.mu.Unlock()
	if cliAnterior != nil {
		_ = cliAnterior.CerrarSesion()
	}

	cli := chatclient.NuevoClienteChat(a.servidorAddr, a.tlsEnabled, a.tlsSkipVerify)
	cli.RegistrarManejador(func(resp models.RespuestaServidor) {
		a.manejarRespuesta(cli, resp)
	})

	if err := cli.Conectar(); err != nil {
		password = ""
		a.registrarNotificacion("ERROR", 503, fmt.Sprintf("No se pudo conectar con el servidor de chat Go (%s). Verifique que el servidor este encendido.", a.servidorAddr))
		escribirJSON(w, http.StatusServiceUnavailable, a.obtenerEstado())
		return
	}

	a.mu.Lock()
	a.cliente = cli
	a.mensajes = make([]models.Mensaje, 0)
	a.historial = make([]models.Mensaje, 0)
	a.historialSala = ""
	a.listado = ""
	a.mu.Unlock()

	go func() {
		_ = cli.EscucharServidor()
	}()

	resp, err := cli.IniciarSesion(usuario, password)
	// Descartar contrasena en memoria inmediatamente
	password = ""

	if err != nil {
		_ = cli.CerrarSesion()
		a.registrarNotificacion("ERROR", 503, "El servidor o el servicio FastAPI no respondio a tiempo.")
		escribirJSON(w, http.StatusServiceUnavailable, a.obtenerEstado())
		return
	}

	if resp.Codigo != 200 {
		_ = cli.CerrarSesion()
		a.mu.Lock()
		a.cliente = nil
		a.autenticado = false
		a.mu.Unlock()
		a.registrarNotificacion("ERROR", resp.Codigo, resp.Detalle)
		statusHTTP := http.StatusUnauthorized
		if resp.Codigo == 503 {
			statusHTTP = http.StatusServiceUnavailable
		}
		escribirJSON(w, statusHTTP, a.obtenerEstado())
		return
	}

	a.mu.Lock()
	a.autenticado = true
	a.notificacion = &Notificacion{
		Tipo:    "OK",
		Codigo:  200,
		Detalle: resp.Detalle,
		Hora:    time.Now().Format("15:04:05"),
	}
	a.mu.Unlock()

	escribirJSON(w, http.StatusOK, a.obtenerEstado())
}

// ejecutarOperacionProtegida delega una operacion al ClienteChat activo y espera la respuesta del servidor Go.
func (a *AppGUI) ejecutarOperacionProtegida(accion string, fn func(*chatclient.ClienteChat) error) (models.RespuestaServidor, int) {
	a.opMu.Lock()
	defer a.opMu.Unlock()

	a.mu.Lock()
	cli := a.cliente
	authOK := a.autenticado
	if !authOK || cli == nil || !cli.EstaConectado() {
		a.autenticado = false
		a.mu.Unlock()
		a.registrarNotificacion("ERROR", 401, "Sesion no iniciada o conexion cerrada. Inicie sesion nuevamente.")
		return models.RespuestaServidor{Tipo: "ERROR", Codigo: 401, Detalle: "Sesion no iniciada."}, http.StatusUnauthorized
	}

	ch := make(chan models.RespuestaServidor, 1)
	a.respChan = ch
	a.esperaAccion = accion
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.respChan = nil
		a.esperaAccion = ""
		a.mu.Unlock()
	}()

	if err := fn(cli); err != nil {
		a.registrarNotificacion("ERROR", 503, "No se pudo enviar la solicitud al servidor Go: "+err.Error())
		return models.RespuestaServidor{Tipo: "ERROR", Codigo: 503, Detalle: err.Error()}, http.StatusServiceUnavailable
	}

	select {
	case resp := <-ch:
		if resp.Codigo == 0 {
			return resp, http.StatusServiceUnavailable
		}
		if resp.Tipo == "ERROR" {
			return resp, resp.Codigo
		}
		if accion == models.AccionEnviar && resp.Tipo == "MENSAJE" {
			a.registrarNotificacion("OK", 200, "Mensaje enviado correctamente.")
		}
		return resp, http.StatusOK
	case <-time.After(3 * time.Second):
		a.registrarNotificacion("ERROR", 503, "El servidor Go o FastAPI no respondio dentro del tiempo esperado.")
		return models.RespuestaServidor{Tipo: "ERROR", Codigo: 503, Detalle: "Tiempo de espera agotado."}, http.StatusServiceUnavailable
	}
}

type reqMensaje struct {
	Contenido string `json:"contenido"`
}

func (a *AppGUI) handleEnviar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}
	var req reqMensaje
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.registrarNotificacion("ERROR", 400, "Dato invalido en el mensaje.")
		escribirJSON(w, http.StatusBadRequest, a.obtenerEstado())
		return
	}

	_, status := a.ejecutarOperacionProtegida(models.AccionEnviar, func(cli *chatclient.ClienteChat) error {
		return cli.Enviar(models.Mensaje{
			SalaDestino: cli.ObtenerSalaActual(),
			Contenido:   req.Contenido,
		})
	})
	escribirJSON(w, status, a.obtenerEstado())
}

type reqSala struct {
	Sala string `json:"sala"`
}

func (a *AppGUI) handleUnirse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}
	var req reqSala
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.registrarNotificacion("ERROR", 400, "Nombre de sala invalido.")
		escribirJSON(w, http.StatusBadRequest, a.obtenerEstado())
		return
	}

	_, status := a.ejecutarOperacionProtegida(models.AccionUnirse, func(cli *chatclient.ClienteChat) error {
		return cli.UnirseSala(req.Sala)
	})
	escribirJSON(w, status, a.obtenerEstado())
}

func (a *AppGUI) handleListar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}

	_, status := a.ejecutarOperacionProtegida(models.AccionListar, func(cli *chatclient.ClienteChat) error {
		return cli.SolicitarListado()
	})
	escribirJSON(w, status, a.obtenerEstado())
}

type reqHistorial struct {
	Sala   string `json:"sala"`
	Limite int    `json:"limite"`
}

func (a *AppGUI) handleHistorial(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}
	var req reqHistorial
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.registrarNotificacion("ERROR", 400, "Parametros de historial invalidos.")
		escribirJSON(w, http.StatusBadRequest, a.obtenerEstado())
		return
	}
	if req.Limite <= 0 {
		req.Limite = 20
	}

	_, status := a.ejecutarOperacionProtegida(models.AccionHistorial, func(cli *chatclient.ClienteChat) error {
		return cli.SolicitarHistorial(req.Sala, req.Limite)
	})
	escribirJSON(w, status, a.obtenerEstado())
}

func (a *AppGUI) handleCrearSala(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}
	var req reqSala
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.registrarNotificacion("ERROR", 400, "Nombre de sala invalido.")
		escribirJSON(w, http.StatusBadRequest, a.obtenerEstado())
		return
	}

	_, status := a.ejecutarOperacionProtegida(models.AccionCrearSala, func(cli *chatclient.ClienteChat) error {
		return cli.CrearSala(req.Sala)
	})
	escribirJSON(w, status, a.obtenerEstado())
}

type reqExpulsar struct {
	Objetivo string `json:"objetivo"`
}

func (a *AppGUI) handleExpulsar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}
	var req reqExpulsar
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		a.registrarNotificacion("ERROR", 400, "Nombre de usuario invalido.")
		escribirJSON(w, http.StatusBadRequest, a.obtenerEstado())
		return
	}

	_, status := a.ejecutarOperacionProtegida(models.AccionExpulsar, func(cli *chatclient.ClienteChat) error {
		return cli.ExpulsarUsuario(req.Objetivo)
	})
	escribirJSON(w, status, a.obtenerEstado())
}

func (a *AppGUI) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		escribirJSON(w, http.StatusMethodNotAllowed, map[string]string{"detalle": "Metodo no permitido"})
		return
	}

	a.opMu.Lock()
	defer a.opMu.Unlock()

	a.mu.Lock()
	cli := a.cliente
	a.cliente = nil
	a.autenticado = false
	a.mensajes = make([]models.Mensaje, 0)
	a.historial = make([]models.Mensaje, 0)
	a.historialSala = ""
	a.listado = ""
	a.notificacion = &Notificacion{
		Tipo:    "OK",
		Codigo:  200,
		Detalle: "Sesion cerrada correctamente.",
		Hora:    time.Now().Format("15:04:05"),
	}
	a.mu.Unlock()

	if cli != nil {
		_ = cli.CerrarSesion()
	}

	escribirJSON(w, http.StatusOK, a.obtenerEstado())
}
