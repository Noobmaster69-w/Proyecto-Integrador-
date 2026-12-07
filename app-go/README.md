# Aplicación de Chat Empresarial Distribuido en Go (`app-go`)

Implementación cliente-servidor en Go sin dependencias externas (100% biblioteca estándar), integrada con el servicio de autenticación FastAPI (`auth-service`).

## Compilación y pruebas

```powershell
cd app-go
go build ./...
go test -v ./...
```

## Configuración (`.env`)

Copie `.env.example` a `.env` y ajuste `CHAT_SERVER_HOST` (IP LAN del servidor) y `FASTAPI_URL` (IP/puerto del servicio FastAPI).

## Ejecución

**Equipo A (Servidor):**
```powershell
go run ./cmd/server
```

**Equipo B (Cliente):**
```powershell
go run ./cmd/client
```
