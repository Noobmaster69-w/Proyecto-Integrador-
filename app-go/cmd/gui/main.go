package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"time"

	"proyecto-integrador/app-go/internal/config"
	"proyecto-integrador/app-go/internal/gui"
)

func abrirNavegador(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func main() {
	// Cargar configuracion desde variables de entorno o archivo .env (sin direcciones fijas en codigo)
	cfg := config.CargarConfig()
	direccionServidor := net.JoinHostPort(cfg.ChatServerHost, cfg.ChatServerPort)

	app := gui.NuevaAppGUI(
		direccionServidor,
		cfg.TLSEnabled,
		cfg.TLSInsecureSkipVerify,
		cfg.MaxMsgBytes,
	)

	urlLocal := "http://" + cfg.GUIAddr
	go func() {
		time.Sleep(400 * time.Millisecond)
		abrirNavegador(urlLocal)
	}()

	if err := app.Iniciar(cfg.GUIAddr); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR 500] Fallo al iniciar la interfaz grafica: %v\n", err)
		os.Exit(1)
	}
}
