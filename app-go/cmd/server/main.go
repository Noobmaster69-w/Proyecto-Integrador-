package main

import (
	"fmt"
	"os"

	"proyecto-integrador/app-go/internal/auth"
	"proyecto-integrador/app-go/internal/chatserver"
	"proyecto-integrador/app-go/internal/config"
	"proyecto-integrador/app-go/internal/storage"
)

func main() {
	// Cargar configuracion desde variables de entorno o archivo .env
	cfg := config.CargarConfig()

	// Composicion de dependencias: Autenticador (FastAPI) y RepositorioChat (RAM + log)
	clienteAuth := auth.NuevoClienteAuth(cfg.FastAPIURL, cfg.AuthTimeoutMs)
	repositorio := storage.NuevoRepositorioMemoria(cfg.LogFile, cfg.HistorialMax)

	servidor := chatserver.NuevoServidorChat(
		cfg.ServerBindHost,
		cfg.ChatServerPort,
		cfg.MaxMsgBytes,
		cfg.TLSEnabled,
		cfg.TLSCertFile,
		cfg.TLSKeyFile,
		clienteAuth,
		repositorio,
	)

	fmt.Printf("[INFO] Servicio FastAPI configurado en: %s (timeout %d ms)\n", cfg.FastAPIURL, cfg.AuthTimeoutMs)
	if err := servidor.Iniciar(); err != nil {
		fmt.Fprintf(os.Stderr, "[ERROR 500] Fallo al iniciar el servidor: %v\n", err)
		os.Exit(1)
	}
}
