# Plataforma de Chat Empresarial Distribuido – UIDE (Grupo 3)

## 1. Descripción y Arquitectura

Proyecto Integrador de Tercer Nivel (Curso 3° B – UIDE) orientado al diseño e implementación de una plataforma de mensajería empresarial segura con arquitectura cliente-servidor distribuida. El sistema se estructura en dos servicios principales desplegados sobre la infraestructura de red del proyecto:

1. **Aplicación de Chat en Go (`app-go/`):**
   * **Servidor Central (`cmd/server`):** Atiende clientes concurrentes sobre TCP/TLS en el puerto `8080` usando goroutines y sincronización segura (`sync.RWMutex` y `sync.Mutex`). Administra salas departamentales, difusión de mensajes, historial básico en memoria (`internal/storage`), registro de auditoría (`eventos_chat.log`) y control de sesiones/roles.
   * **Cliente de Consola (`cmd/client`):** Interfaz CLI accesible (`UIApp` compone a `ClienteChat`) operable 100% por teclado, con recepción asíncrona de mensajes, soporte de `NO_COLOR=1` y manejo de errores sin cierre inesperado.
2. **Servicio de Autenticación en FastAPI (`auth-service/`):** API REST en Python (puerto `8000`) que gestiona el registro y validación de credenciales con hash `bcrypt` sobre SQLite y emite/verifica tokens JWT con control de roles (`Administrador` y `Empleado`). La aplicación en Go delega toda la autenticación a este servicio y nunca almacena contraseñas.

**Flujo de comunicación:** `UIApp` -> `ClienteChat` --(TCP/JSON `:8080`)--> `ServidorChat` --(HTTP/JSON `:8000`)--> `FastAPI Auth Service`.

---

## 2. Requisitos

* **Go:** 1.21 o superior (`app-go/` utiliza exclusivamente la biblioteca estándar, sin dependencias externas).
* **Python:** 3.11 o superior (con soporte de `venv` y `pip` para `auth-service/`).
* **Git:** Para clonar el repositorio.
* **Red:** Dos equipos en la misma red LAN o conectados mediante red virtual LAN con el puerto TCP `8080` permitido en el firewall del equipo servidor.

---

## 3. Estructura de Carpetas

```text
Proyecto-Integrador-/
├── app-go/
│   ├── cmd/
│   │   ├── server/main.go            # Punto de entrada del Servidor Go
│   │   └── client/main.go            # Punto de entrada del Cliente Go
│   ├── internal/
│   │   ├── config/config.go          # Carga de variables de entorno y archivo .env
│   │   ├── models/models.go          # Structs Mensaje, SesionUsuario, ComandoPeticion e interfaz MessageSender
│   │   ├── auth/auth.go              # ClienteAuth e interfaz Autenticador (integración HTTP con FastAPI)
│   │   ├── storage/storage.go        # RepositorioMemoria e interfaz RepositorioChat (salas, historial y log)
│   │   ├── chatserver/               # ServidorChat, ConexionCliente, SalaChat y servidor_test.go
│   │   └── chatclient/               # ClienteChat y UIApp (interfaz de consola accesible)
│   ├── .env.example
│   ├── go.mod
│   └── README.md
├── auth-service/
│   ├── app/main.py                   # API FastAPI (/register, /login, /verify y RBAC)
│   ├── tests/test_security.py        # Pruebas automatizadas de seguridad (PS-01 a PS-06)
│   ├── .env.example
│   └── requirements.txt
├── docs/                             # Informes PDF de todas las fases y diagramas UML editables (.drawio)
├── network/                          # Configuraciones de switches Cisco, routers OpenWrt, VLAN y OSPF
├── research/                         # Instrumentos, datos y análisis del componente estadístico
├── .gitignore
├── LICENSE
└── README.md
```

---

## 4. Variables de Entorno

Por seguridad, el repositorio no contiene archivos `.env`, contraseñas ni tokens reales. En cada equipo se deben crear los archivos locales copiando los `.env.example`.

### Servicio FastAPI (`auth-service/.env`)
| Variable | Ejemplo | Descripción |
| :--- | :--- | :--- |
| `JWT_SECRET_KEY` | `clave_local_de_prueba_2026` | Clave secreta para firmar tokens JWT (solo entorno local). |
| `JWT_EXPIRE_MINUTES` | `30` | Tiempo de vigencia del token de sesión en minutos. |

### Aplicación Go (`app-go/.env`)
| Variable | Valor por defecto | Descripción |
| :--- | :--- | :--- |
| `SERVER_BIND_HOST` | `0.0.0.0` | Interfaz de escucha del servidor Go (`0.0.0.0` permite conexiones desde otros equipos). |
| `CHAT_SERVER_HOST` | `127.0.0.1` | En el equipo cliente, reemplazar por la IP LAN/Hamachi del equipo servidor. |
| `CHAT_SERVER_PORT` | `8080` | Puerto TCP/TLS del servidor de chat. |
| `FASTAPI_URL` | `http://127.0.0.1:8000` | URL base del servicio de autenticación FastAPI. |
| `AUTH_TIMEOUT_MS` | `1000` | Tiempo máximo de espera (ms) al consultar FastAPI (`RNF-03`). |
| `MAX_MSG_BYTES` | `1024` | Longitud máxima permitida por mensaje en bytes (`RNF-06`). |
| `HISTORIAL_MAX` | `50` | Cantidad máxima de mensajes retenidos en historial básico por sala. |
| `LOG_FILE` | `eventos_chat.log` | Archivo local donde el servidor registra eventos y latencias. |
| `TLS_ENABLED` | `false` | Activa cifrado TLS (`true`) cuando se proveen `TLS_CERT_FILE` y `TLS_KEY_FILE`. |

---

## 5. Usuarios de Prueba Ficticios

Estos usuarios ficticios se utilizan exclusivamente para pruebas locales y deben registrarse en el endpoint `POST /api/v1/auth/register` desde `http://127.0.0.1:8000/docs` al iniciar `auth-service` por primera vez:

| Usuario | Contraseña de prueba | Rol |
| :--- | :--- | :--- |
| `Andres` | `12345678` | `Administrador` |
| `Bryan` | `12345678` | `Empleado` |

---

## 6. Instalación y Ejecución (Servidor y Cliente)

### Paso 1: Clonar el repositorio
```powershell
git clone [https://github.com/Noobmaster69-w/Proyecto-Integrador-.git](https://github.com/Noobmaster69-w/Proyecto-Integrador-.git)
cd Proyecto-Integrador-
```

### Paso 2: Iniciar el servicio de autenticación FastAPI (Equipo A – Servidor)
```powershell
cd auth-service
python -m venv .venv
.\.venv\Scripts\Activate.ps1
python -m pip install -r requirements.txt
copy .env.example .env
python -m uvicorn app.main:app --host 0.0.0.0 --port 8000
```
Abrir `http://127.0.0.1:8000/docs` en el navegador y registrar los usuarios de prueba ficticios (`admin_demo` y `empleado_demo`) mediante `POST /api/v1/auth/register`.

### Paso 3: Compilar y ejecutar el Servidor Go (Equipo A – Servidor)
En una nueva terminal:
```powershell
cd app-go
copy .env.example .env
go build ./...
go run ./cmd/server
```
*(En Windows, permitir el puerto TCP `8080` en el Firewall para recibir conexiones desde otro equipo.)*

### Paso 4: Ejecutar el Cliente Go (Equipo B – Cliente)
En el segundo equipo, clonar el repositorio, crear `app-go/.env` a partir de `.env.example` y colocar en `CHAT_SERVER_HOST` la dirección IP del Equipo A (por ejemplo `CHAT_SERVER_HOST=25.1.157.133`). Luego ejecutar:
```powershell
cd app-go
go run ./cmd/client
```
Para probar el modo accesible sin color (`RNF-05`):
```powershell
$env:NO_COLOR="1"
go run ./cmd/client
```

**Comandos disponibles en el cliente:** `<texto>` (enviar mensaje), `/historial [sala]`, `/listar`, `/unirse <sala>`, `/crear-sala <sala>` (solo Administrador), `/expulsar <usuario>` (solo Administrador), `/ayuda` y `/salir`.

---

## 7. Cómo Ejecutar las Pruebas

### Pruebas automatizadas de la aplicación Go (funcionales, seguridad y RNF-01, RNF-02, RNF-06, RNF-07)
```powershell
cd app-go
go test -v ./...
```

### Pruebas automatizadas del servicio de autenticación FastAPI (PS-01 a PS-06)
```powershell
cd auth-service
.\.venv\Scripts\Activate.ps1
$env:PYTHONPATH="."
python -m pytest -v
```

---

## 8. Entregables por Fase y Enlaces del Proyecto

* **Tablero de Tareas (Kanban):** https://github.com/users/itsAndy35/projects/1

### Fase 1
* **Documento de Contexto y Planificación (PDF):** [Fase_1_Contexto_y_Planificacion.pdf](./docs/Fase_1_Contexto_y_Planificacion.pdf)
* **Video de Presentación:** https://drive.google.com/file/d/1PorpYnaaEdJFoHKHZBURUW5P05MF2tj_/view?usp=sharing

### Fase 2
* **Especificación de Requisitos y Casos de Uso (PDF):** [Fase2_POO_Grupo3.pdf](./docs/Fase2_POO_Grupo3.pdf)
* **Tecnología y Sociedad (PDF):** [Fase2_Tecnologia_y_Sociedad_Grupo3.pdf](./docs/Fase2_Tecnologia_y_Sociedad_Grupo3.pdf)

### Fase 3
* **Documento de Diseño POO (PDF):** [Fase3_POO_Grupo3.pdf](./docs/Fase3_POO_Grupo3.pdf)
* **Fundamentos de Seguridad (PDF):** [Fase3_Fundamentos_Seguridad_Grupo3.pdf](./docs/Fase3_Fundamentos_Seguridad_Grupo3.pdf)
* **Diagramas Editables (`.drawio`):** Disponibles en la carpeta [docs/](./docs/)

### Fase 4
* **Informe Final de Implementación, Pruebas y Cierre de Observaciones (PDF):** [Fase4_POO_Grupo3.pdf](./docs/Fase4_POO_Grupo3.pdf)
* **Diagrama de Clases Actualizado (editable `.drawio`):** [clases_fase4.drawio](./docs/clases_fase4.drawio)

---

## 9. Licencia y Créditos

* **Licencia:** Este proyecto se distribuye bajo la licencia **MIT**. Consultar el texto completo en [LICENSE](./LICENSE).
* **Librerías y herramientas:** Biblioteca estándar de Go (`net`, `crypto/tls`, `encoding/json`, `net/http`, `sync`, `bufio`), FastAPI, Uvicorn, bcrypt, PyJWT, python-dotenv, pytest, Draw.io y LogMeIn Hamachi (para pruebas entre equipos remotos).
* **Código ajeno:** No se incorporó código fuente copiado de terceros; la totalidad de los paquetes de `app-go/` y `auth-service/` fue desarrollada para este proyecto.
* **Uso de Inteligencia Artificial:** Se utilizó **Google Gemini** únicamente como apoyo auxiliar para resolver dudas puntuales de sintaxis en Go (concurrencia con mapas y manejo de errores), revisar la redacción técnica de las tablas de trazabilidad y validar la estructura de los diagramas UML en Mermaid. Toda la compilación, ejecución de pruebas en dos equipos y commits en el repositorio fueron realizados por los integrantes.

---

## 10. Autores y Contribuciones

* **Andrés Guaminga (`itsAndy35`):** Implementación del servidor concurrente (`app-go/internal/chatserver`, `cmd/server`), integración HTTP con FastAPI (`app-go/internal/auth`), despliegue del servicio `auth-service` y pruebas de integración en dos equipos.
* **Bryan Merino:** Implementación de los modelos compartidos (`app-go/internal/models`), capa de almacenamiento concurrente en RAM, historial básico y registro de auditoría (`app-go/internal/storage`), y pruebas cliente-servidor remotas.
* **Juan Pindo:** Implementación del cliente TCP/TLS asíncrono y la interfaz de consola accesible (`app-go/internal/chatclient`, `cmd/client`), carga de configuración externa (`app-go/internal/config`), documentación del `README.md` y pruebas de accesibilidad (`RNF-05`).