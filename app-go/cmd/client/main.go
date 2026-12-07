package main

import (
	"fmt"
	"net"
	"os"

	"proyecto-integrador/app-go/internal/chatclient"
	"proyecto-integrador/app-go/internal/config"
)

func main() {
	// Cargar direccion del servidor desde variables de entorno o archivo .env (sin IPs fijas en codigo)
	cfg := config.CargarConfig()
	direccionServidor := net.JoinHostPort(cfg.ChatServerHost, cfg.ChatServerPort)

	// UIApp compone a ClienteChat (direccion coherente con Diagrama de Componentes y Clases)
	cliente := chatclient.NuevoClienteChat(direccionServidor, cfg.TLSEnabled, cfg.TLSInsecureSkipVerify)
	ui := chatclient.NuevaUIApp(cliente)

	if err := ui.Ejecutar(); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR] El cliente finalizo con error: %v\n", err)
		os.Exit(1)
	}
}
