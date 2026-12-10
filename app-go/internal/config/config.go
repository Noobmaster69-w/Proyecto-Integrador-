package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// Config agrupa los parametros de configuracion cargados desde variables de entorno o archivo .env.
type Config struct {
	ServerBindHost        string
	ChatServerHost        string
	ChatServerPort        string
	GUIAddr               string
	FastAPIURL            string
	AuthTimeoutMs         int
	MaxMsgBytes           int
	HistorialMax          int
	LogFile               string
	TLSEnabled            bool
	TLSCertFile           string
	TLSKeyFile            string
	TLSInsecureSkipVerify bool
}

// CargarArchivoEnv lee un archivo .env simple (CLAVE=VALOR) sin sobrescribir variables ya definidas en el SO.
func CargarArchivoEnv(ruta string) error {
	archivo, err := os.Open(ruta)
	if err != nil {
		return err
	}
	defer archivo.Close()

	scanner := bufio.NewScanner(archivo)
	for scanner.Scan() {
		linea := strings.TrimSpace(scanner.Text())
		// Ignorar lineas vacias y comentarios
		if linea == "" || strings.HasPrefix(linea, "#") {
			continue
		}
		partes := strings.SplitN(linea, "=", 2)
		if len(partes) != 2 {
			continue
		}
		clave := strings.TrimSpace(partes[0])
		valor := strings.Trim(strings.TrimSpace(partes[1]), `"'`)
		if clave != "" && os.Getenv(clave) == "" {
			_ = os.Setenv(clave, valor)
		}
	}
	return scanner.Err()
}

// CargarConfig busca el archivo .env en rutas comunes y construye la estructura Config.
func CargarConfig() Config {
	_ = CargarArchivoEnv(".env")
	_ = CargarArchivoEnv("../../.env")

	return Config{
		ServerBindHost:        obtenerEnvString("SERVER_BIND_HOST", "0.0.0.0"),
		ChatServerHost:        obtenerEnvString("CHAT_SERVER_HOST", "127.0.0.1"),
		ChatServerPort:        obtenerEnvString("CHAT_SERVER_PORT", "8080"),
		GUIAddr:               obtenerEnvString("GUI_ADDR", "127.0.0.1:8090"),
		FastAPIURL:            obtenerEnvString("FASTAPI_URL", "http://127.0.0.1:8000"),
		AuthTimeoutMs:         obtenerEnvInt("AUTH_TIMEOUT_MS", 1000),
		MaxMsgBytes:           obtenerEnvInt("MAX_MSG_BYTES", 1024),
		HistorialMax:          obtenerEnvInt("HISTORIAL_MAX", 50),
		LogFile:               obtenerEnvString("LOG_FILE", "eventos_chat.log"),
		TLSEnabled:            obtenerEnvBool("TLS_ENABLED", false),
		TLSCertFile:           obtenerEnvString("TLS_CERT_FILE", "certs/server.crt"),
		TLSKeyFile:            obtenerEnvString("TLS_KEY_FILE", "certs/server.key"),
		TLSInsecureSkipVerify: obtenerEnvBool("TLS_INSECURE_SKIP_VERIFY", true),
	}
}

func obtenerEnvString(clave string, defecto string) string {
	valor := strings.TrimSpace(os.Getenv(clave))
	if valor == "" {
		return defecto
	}
	return valor
}

func obtenerEnvInt(clave string, defecto int) int {
	valor := strings.TrimSpace(os.Getenv(clave))
	if valor == "" {
		return defecto
	}
	numero, err := strconv.Atoi(valor)
	if err != nil || numero <= 0 {
		return defecto
	}
	return numero
}

func obtenerEnvBool(clave string, defecto bool) bool {
	valor := strings.TrimSpace(os.Getenv(clave))
	if valor == "" {
		return defecto
	}
	b, err := strconv.ParseBool(valor)
	if err != nil {
		return defecto
	}
	return b
}
