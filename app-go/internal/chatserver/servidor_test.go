package chatserver

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"proyecto-integrador/app-go/internal/auth"
	"proyecto-integrador/app-go/internal/models"
	"proyecto-integrador/app-go/internal/storage"
)

// mockAutenticador simula los cinco escenarios del diagrama de secuencia de FastAPI para pruebas repetibles.
type mockAutenticador struct {
	caido        bool
	tokensValido map[string]models.SesionUsuario
	mu           sync.RWMutex
}

func nuevoMockAuth() *mockAutenticador {
	return &mockAutenticador{
		tokensValido: make(map[string]models.SesionUsuario),
	}
}

func (m *mockAutenticador) ValidarCredenciales(u string, p string) (models.SesionUsuario, error) {
	m.mu.RLock()
	caido := m.caido
	m.mu.RUnlock()
	if caido {
		return models.SesionUsuario{}, auth.ErrServicioNoDisponible
	}
	if p != "DemoPassword2026!" {
		return models.SesionUsuario{}, auth.ErrCredencialesInvalidas
	}
	rol := "Empleado"
	if u == "admin_demo" {
		rol = "Administrador"
	}
	token := "tok_" + u
	sesion := models.NuevaSesion(u, rol, token, time.Now().Add(30*time.Minute))
	m.mu.Lock()
	m.tokensValido[token] = sesion
	m.mu.Unlock()
	return sesion, nil
}

func (m *mockAutenticador) VerificarToken(t string) (models.SesionUsuario, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.caido {
		return models.SesionUsuario{}, auth.ErrServicioNoDisponible
	}
	if t == "tok_vencido" {
		return models.SesionUsuario{}, auth.ErrSesionVencida
	}
	sesion, ok := m.tokensValido[t]
	if !ok {
		return models.SesionUsuario{}, auth.ErrSesionInvalida
	}
	return sesion, nil
}

func levantarServidorPrueba(t *testing.T) (*ServidorChat, *mockAutenticador, string) {
	t.Helper()
	mockAuth := nuevoMockAuth()
	repo := storage.NuevoRepositorioMemoria("", 50)
	srv := NuevoServidorChat("127.0.0.1", "0", 1024, false, "", "", mockAuth, repo)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("error abriendo puerto de prueba: %v", err)
	}
	go func() {
		_ = srv.IniciarEnListener(ln)
	}()
	t.Cleanup(func() {
		_ = srv.Detener()
	})
	return srv, mockAuth, ln.Addr().String()
}

func conectarYLeerBienvenida(t *testing.T, addr string) (net.Conn, *bufio.Scanner) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("error conectando cliente de prueba: %v", err)
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 4096), 65536)
	if !sc.Scan() {
		t.Fatalf("no se recibio bienvenida del servidor")
	}
	return conn, sc
}

func enviarYLeer(t *testing.T, conn net.Conn, sc *bufio.Scanner, cmd models.ComandoPeticion) models.RespuestaServidor {
	t.Helper()
	datos, err := json.Marshal(cmd)
	if err != nil {
		t.Fatalf("error marshal: %v", err)
	}
	if _, err := conn.Write(append(datos, '\n')); err != nil {
		t.Fatalf("error escribiendo comando: %v", err)
	}
	if !sc.Scan() {
		t.Fatalf("error leyendo respuesta del servidor")
	}
	var resp models.RespuestaServidor
	if err := json.Unmarshal(sc.Bytes(), &resp); err != nil {
		t.Fatalf("error unmarshal respuesta: %v", err)
	}
	return resp
}

func TestCP02_CP03_CP13_Autenticacion(t *testing.T) {
	_, mockAuth, addr := levantarServidorPrueba(t)
	conn, sc := conectarYLeerBienvenida(t, addr)
	defer conn.Close()

	// CP-02: Login valido -> 200
	rOK := enviarYLeer(t, conn, sc, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "admin_demo", Password: "DemoPassword2026!"})
	if rOK.Codigo != 200 || rOK.Rol != "Administrador" || rOK.Token == "" {
		t.Fatalf("CP-02 fallo: esperado 200 Administrador, obtenido %+v", rOK)
	}

	// CP-03: Contrasena incorrecta -> 401
	rErr := enviarYLeer(t, conn, sc, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "admin_demo", Password: "ClaveIncorrecta"})
	if rErr.Codigo != 401 {
		t.Fatalf("CP-03 fallo: esperado 401, obtenido %d", rErr.Codigo)
	}

	// CP-13: FastAPI caido -> 503 sin colapsar el servidor Go
	mockAuth.mu.Lock()
	mockAuth.caido = true
	mockAuth.mu.Unlock()
	rCaido := enviarYLeer(t, conn, sc, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "admin_demo", Password: "DemoPassword2026!"})
	if rCaido.Codigo != 503 {
		t.Fatalf("CP-13 fallo: esperado 503, obtenido %d", rCaido.Codigo)
	}
}

func TestCP04_CP07_CP11_MensajesYHistorial(t *testing.T) {
	_, _, addr := levantarServidorPrueba(t)
	c1, sc1 := conectarYLeerBienvenida(t, addr)
	defer c1.Close()

	login := enviarYLeer(t, c1, sc1, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "empleado_demo", Password: "DemoPassword2026!"})

	// CP-04: Enviar mensaje valido
	rMsg := enviarYLeer(t, c1, sc1, models.ComandoPeticion{Accion: models.AccionEnviar, Token: login.Token, Sala: "General", Contenido: "Hola equipo"})
	if rMsg.Tipo != "MENSAJE" || rMsg.Mensaje == nil || rMsg.Mensaje.Contenido != "Hola equipo" {
		t.Fatalf("CP-04 fallo: respuesta inesperada %+v", rMsg)
	}

	// CP-07: Consultar historial basico (RF-SW-02.7)
	rHist := enviarYLeer(t, c1, sc1, models.ComandoPeticion{Accion: models.AccionHistorial, Token: login.Token, Sala: "General", Limite: 10})
	if rHist.Codigo != 200 || len(rHist.Historial) != 1 || rHist.Historial[0].Contenido != "Hola equipo" {
		t.Fatalf("CP-07 fallo: historial esperado con 1 mensaje, obtenido %+v", rHist)
	}

	// CP-11: Mensaje vacio y sala inexistente -> 400
	rVacio := enviarYLeer(t, c1, sc1, models.ComandoPeticion{Accion: models.AccionEnviar, Token: login.Token, Sala: "General", Contenido: "   "})
	rNoSala := enviarYLeer(t, c1, sc1, models.ComandoPeticion{Accion: models.AccionEnviar, Token: login.Token, Sala: "NoExiste", Contenido: "Hola"})
	if rVacio.Codigo != 400 || rNoSala.Codigo != 400 {
		t.Fatalf("CP-11 fallo: esperado 400 en ambos, obtenido vacio=%d noSala=%d", rVacio.Codigo, rNoSala.Codigo)
	}
}

func TestCP06_CP08_CP09_CP12_SalasYRoles(t *testing.T) {
	_, _, addr := levantarServidorPrueba(t)
	cAdmin, scAdmin := conectarYLeerBienvenida(t, addr)
	defer cAdmin.Close()
	cEmp, scEmp := conectarYLeerBienvenida(t, addr)
	defer cEmp.Close()

	lAdmin := enviarYLeer(t, cAdmin, scAdmin, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "admin_demo", Password: "DemoPassword2026!"})
	lEmp := enviarYLeer(t, cEmp, scEmp, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "empleado_demo", Password: "DemoPassword2026!"})

	// CP-12: Empleado intenta crear sala -> 403
	r403 := enviarYLeer(t, cEmp, scEmp, models.ComandoPeticion{Accion: models.AccionCrearSala, Token: lEmp.Token, Sala: "Finanzas"})
	if r403.Codigo != 403 {
		t.Fatalf("CP-12 fallo: esperado 403 para Empleado, obtenido %d", r403.Codigo)
	}

	// CP-08: Administrador crea sala -> 200; duplicada -> 409
	rCrear := enviarYLeer(t, cAdmin, scAdmin, models.ComandoPeticion{Accion: models.AccionCrearSala, Token: lAdmin.Token, Sala: "Redes"})
	rDup := enviarYLeer(t, cAdmin, scAdmin, models.ComandoPeticion{Accion: models.AccionCrearSala, Token: lAdmin.Token, Sala: "Redes"})
	if rCrear.Codigo != 200 || rDup.Codigo != 409 {
		t.Fatalf("CP-08/CP-12 fallo: crear=%d dup=%d", rCrear.Codigo, rDup.Codigo)
	}

	// CP-06: Listar salas y usuarios -> 200
	rList := enviarYLeer(t, cAdmin, scAdmin, models.ComandoPeticion{Accion: models.AccionListar, Token: lAdmin.Token})
	if rList.Codigo != 200 || !strings.Contains(rList.Detalle, "Redes") {
		t.Fatalf("CP-06 fallo: listado inesperado %+v", rList)
	}

	// CP-09: Administrador expulsa a empleado_demo -> 200
	rExp := enviarYLeer(t, cAdmin, scAdmin, models.ComandoPeticion{Accion: models.AccionExpulsar, Token: lAdmin.Token, Objetivo: "empleado_demo"})
	if rExp.Codigo != 200 {
		t.Fatalf("CP-09 fallo: esperado 200, obtenido %d", rExp.Codigo)
	}
}

func TestCP10_CP14_ControlSesion(t *testing.T) {
	_, _, addr := levantarServidorPrueba(t)
	conn, sc := conectarYLeerBienvenida(t, addr)
	defer conn.Close()

	// CP-10: Operacion sin sesion -> 401
	rSin := enviarYLeer(t, conn, sc, models.ComandoPeticion{Accion: models.AccionListar})
	if rSin.Codigo != 401 {
		t.Fatalf("CP-10 fallo: esperado 401 sin token, obtenido %d", rSin.Codigo)
	}

	// CP-14: Operacion con token vencido -> 401
	rVenc := enviarYLeer(t, conn, sc, models.ComandoPeticion{Accion: models.AccionHistorial, Token: "tok_vencido", Sala: "General"})
	if rVenc.Codigo != 401 {
		t.Fatalf("CP-14 fallo: esperado 401 con token vencido, obtenido %d", rVenc.Codigo)
	}
}

func TestCP16_LatenciaRNF01(t *testing.T) {
	_, _, addr := levantarServidorPrueba(t)
	conn, sc := conectarYLeerBienvenida(t, addr)
	defer conn.Close()

	login := enviarYLeer(t, conn, sc, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "empleado_demo", Password: "DemoPassword2026!"})

	const total int = 100
	var sumaMs float64
	dentroUmbral := 0
	for i := 0; i < total; i++ {
		inicio := time.Now()
		resp := enviarYLeer(t, conn, sc, models.ComandoPeticion{
			Accion:    models.AccionEnviar,
			Token:     login.Token,
			Sala:      "General",
			Contenido: fmt.Sprintf("Mensaje de rendimiento #%d", i+1),
		})
		durMs := float64(time.Since(inicio).Microseconds()) / 1000.0
		sumaMs += durMs
		if resp.Codigo == 200 && durMs <= 200.0 {
			dentroUmbral++
		}
	}
	promedio := sumaMs / float64(total)
	t.Logf("[MEDICION RNF-01 / CP-16] 100 mensajes enviados | Promedio: %.2f ms | Cumplen <= 200 ms: %d/100", promedio, dentroUmbral)
	if dentroUmbral < 95 {
		t.Fatalf("RNF-01 incumplido: solo %d/100 mensajes <= 200 ms", dentroUmbral)
	}
}

func TestCP17_ConcurrenciaRNF02(t *testing.T) {
	_, _, addr := levantarServidorPrueba(t)
	const clientesN int = 50
	var wg sync.WaitGroup
	errores := make(chan error, clientesN)

	for i := 0; i < clientesN; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
			if err != nil {
				errores <- err
				return
			}
			defer conn.Close()
			sc := bufio.NewScanner(conn)
			sc.Buffer(make([]byte, 0, 4096), 65536)
			if !sc.Scan() {
				errores <- fmt.Errorf("cliente %d sin bienvenida", idx)
				return
			}
			user := fmt.Sprintf("user_%d", idx)
			cmdLogin, _ := json.Marshal(models.ComandoPeticion{Accion: models.AccionLogin, Usuario: user, Password: "DemoPassword2026!"})
			_, _ = conn.Write(append(cmdLogin, '\n'))
			if !sc.Scan() {
				errores <- fmt.Errorf("cliente %d sin respuesta login", idx)
				return
			}
		}(i)
	}
	wg.Wait()
	close(errores)

	fallos := 0
	for range errores {
		fallos++
	}
	t.Logf("[MEDICION RNF-02 / CP-17] %d clientes concurrentes atendidos | Fallos: %d", clientesN, fallos)
	if fallos > 0 {
		t.Fatalf("RNF-02 fallo: %d errores con 50 clientes concurrentes", fallos)
	}
}

func TestCP21_LimiteBytesRNF06(t *testing.T) {
	_, _, addr := levantarServidorPrueba(t)
	conn, sc := conectarYLeerBienvenida(t, addr)
	defer conn.Close()

	login := enviarYLeer(t, conn, sc, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "empleado_demo", Password: "DemoPassword2026!"})
	cadenaLarga := strings.Repeat("A", 1500)
	resp := enviarYLeer(t, conn, sc, models.ComandoPeticion{
		Accion:    models.AccionEnviar,
		Token:     login.Token,
		Sala:      "General",
		Contenido: cadenaLarga,
	})
	t.Logf("[MEDICION RNF-06 / CP-21] Enviados %d bytes (umbral 1024 bytes) -> Codigo devuelto: %d", len(cadenaLarga), resp.Codigo)
	if resp.Codigo != 413 {
		t.Fatalf("CP-21 fallo: esperado 413, obtenido %d", resp.Codigo)
	}
}

func TestCP22_DesconexionAbruptaRNF07(t *testing.T) {
	srv, _, addr := levantarServidorPrueba(t)
	conn, sc := conectarYLeerBienvenida(t, addr)
	_ = enviarYLeer(t, conn, sc, models.ComandoPeticion{Accion: models.AccionLogin, Usuario: "bmerino", Password: "DemoPassword2026!"})

	inicio := time.Now()
	_ = conn.Close()

	eliminado := false
	var duracion time.Duration
	for time.Since(inicio) < 5*time.Second {
		srv.mu.RLock()
		activos := len(srv.clientes)
		srv.mu.RUnlock()
		if activos == 0 {
			eliminado = true
			duracion = time.Since(inicio)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("[MEDICION RNF-07 / CP-22] Liberacion de socket tras cierre abrupto: %.2f ms (umbral <= 5000 ms)", float64(duracion.Microseconds())/1000.0)
	if !eliminado {
		t.Fatalf("CP-22 fallo: el servidor no libero al cliente en <= 5 segundos")
	}
}
