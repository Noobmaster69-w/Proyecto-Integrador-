# Plataforma de Chat Empresarial Distribuido – UIDE (Grupo 1)

## 1. Descripción y Arquitectura

Proyecto Integrador de Tercer Nivel (Curso 3° B – UIDE) orientado al diseño e implementación de una plataforma de mensajería empresarial segura con arquitectura cliente-servidor distribuida. El sistema se estructura en tres módulos integrados:

1. **Servidor Central de Chat en Go (`app-go/cmd/server` e `internal/chatserver`):** Atiende clientes concurrentes sobre TCP/TLS en el puerto `8080` mediante goroutines y sincronización segura (`sync.RWMutex` y `sync.Mutex`). Administra salas departamentales, difusión de mensajes, historial básico en memoria (`internal/storage`), registro de auditoría (`eventos_chat.log`) y control de sesiones/roles.
2. **Interfaz Gráfica en Go (`app-go/cmd/gui` e `internal/gui`):** Interfaz gráfica web servida directamente por un programa en Go (`net/http` + `embed`) que reutiliza la clase `chatclient.ClienteChat` sin duplicar la lógica de red ni de autenticación. Ofrece pantallas dedicadas para inicio de sesión con contraseña oculta, mensajes en tiempo real, cambio de sala, listado de salas y usuarios, historial básico, creación de salas, expulsión de usuarios y cierre de sesión, cumpliendo criterios de accesibilidad `RNF-05`. *(El cliente de consola `app-go/cmd/client` se conserva en el repositorio como referencia de la Fase 4.)*
3. **Servicio de Autenticación en FastAPI (`auth-service/`):** API REST en Python (puerto `8000`) que gestiona el registro y validación de credenciales con hash `bcrypt` sobre SQLite y emite/verifica tokens JWT con control de roles (`Administrador` y `Empleado`). La aplicación en Go delega toda la autenticación a este servicio y nunca almacena contraseñas.

**Flujo de comunicación:** `AppGUI (internal/gui)` -> `ClienteChat (internal/chatclient)` --(TCP/JSON `:8080`)--> `ServidorChat (internal/chatserver)` --(HTTP/JSON `:8000`)--> `FastAPI Auth Service`.

---

## 2. Requisitos

* **Go:** 1.21 o superior (`app-go/` utiliza exclusivamente la biblioteca estándar de Go, sin dependencias externas ni compilador C/CGO).
* **Python:** 3.11 o superior (con soporte de `venv` y `pip` para `auth-service/`).
* **Navegador web moderno:** Edge, Chrome o Firefox (para visualizar la interfaz gráfica servida localmente por `cmd/gui`).
* **Git:** Para clonar el repositorio.
* **Red:** Dos equipos en la misma red LAN o conectados mediante red virtual LAN (LogMeIn Hamachi) con el puerto TCP `8080` permitido en el firewall del equipo servidor.

---

## 3. Estructura de Carpetas

```text
Proyecto-Integrador-/
├── app-go/
│   ├── cmd/
│   │   ├── server/main.go            # Punto de entrada del Servidor Go
│   │   ├── gui/main.go               # Punto de entrada de la Interfaz Gráfica Go
│   │   └── client/main.go            # Cliente de consola (Fase 4)
│   ├── internal/
│   │   ├── config/config.go          # Carga de variables de entorno y archivo .env
│   │   ├── models/models.go          # Structs Mensaje, SesionUsuario, ComandoPeticion e interfaz MessageSender
│   │   ├── auth/auth.go              # ClienteAuth e interfaz Autenticador (integración HTTP con FastAPI)
│   │   ├── storage/storage.go        # RepositorioMemoria e interfaz RepositorioChat (salas, historial y log)
│   │   ├── chatserver/               # ServidorChat, ConexionCliente, SalaChat y servidor_test.go
│   │   ├── chatclient/               # ClienteChat y UIApp (reutilizado por internal/gui)
│   │   └── gui/                      # AppGUI, pruebas gui_test.go y recursos web embebidos (HTML/CSS/JS)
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
| `CHAT_SERVER_HOST` | `127.0.0.1` | En el equipo cliente/GUI, reemplazar por la IP LAN/Hamachi del equipo servidor. |
| `CHAT_SERVER_PORT` | `8080` | Puerto TCP/TLS del servidor de chat. |
| `GUI_ADDR` | `127.0.0.1:8090` | Dirección y puerto HTTP local donde se sirve la interfaz gráfica Go (`cmd/gui`). |
| `FASTAPI_URL` | `http://127.0.0.1:8000` | URL base del servicio de autenticación FastAPI. |
| `AUTH_TIMEOUT_MS` | `1000` | Tiempo máximo de espera (ms) al consultar FastAPI (`RNF-03`). |
| `MAX_MSG_BYTES` | `1024` | Longitud máxima permitida por mensaje en bytes (`RNF-06`). |
| `HISTORIAL_MAX` | `50` | Cantidad máxima de mensajes retenidos en historial básico por sala. |
| `LOG_FILE` | `eventos_chat.log` | Archivo local donde el servidor registra eventos y latencias. |
| `TLS_ENABLED` | `false` | Activa cifrado TLS (`true`) cuando se proveen `TLS_CERT_FILE` y `TLS_KEY_FILE`. |

---

## 5. Usuarios de Prueba Ficticios

Estos usuarios ficticios se utilizan exclusivamente para pruebas locales y deben registrarse en el endpoint `POST /api/v1/auth/register` desde `http://127.0.0.1:8000/docs` al iniciar `auth-service` por primera vez:

## Credenciales de prueba
| Usuario | Contraseña de prueba | Rol |
| :--- | :--- | :--- |
| `Andres` | `12345678` | `Administrador` |
| `Bryan` | `12345678` | `Empleado` |
| `Juan` | `12345678` | `Empleado` |
---

## 6. Instalación y Ejecución (Servidor e Interfaz Gráfica)

### Paso 1: Clonar el repositorio
```powershell
git clone https://github.com/itsAndy35/Proyecto-Integrador-.git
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

### Paso 4: Ejecutar la Interfaz Gráfica Go (Equipo B – Cliente)
En el segundo equipo, clonar el repositorio, crear `app-go/.env` a partir de `.env.example` y colocar en `CHAT_SERVER_HOST` la dirección IP del Equipo A (por ejemplo `CHAT_SERVER_HOST=25.1.157.133`). Luego ejecutar:
```powershell
cd app-go
go build ./...
go run ./cmd/gui
```
El programa abrirá automáticamente el navegador en `http://127.0.0.1:8090` (o la dirección configurada en `GUI_ADDR`). Desde la interfaz gráfica se puede navegar 100% con teclado (`Tab` y `Enter`), alternar entre **Modo claro (Blanco y Naranja KTM)** y **Modo oscuro (Negro y Naranja KTM)** y ejecutar todas las operaciones de `RF-SW-02`.

*(Opcional: para ejecutar la versión de consola de la Fase 4, utilice `go run ./cmd/client`.)*

---

## 7. Cómo Ejecutar las Pruebas

### Pruebas automatizadas de la aplicación Go (servidor, GUI y RNF-01, RNF-02, RNF-06, RNF-07)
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
* **Especificación de Requisitos y Casos de Uso (PDF):** [Fase2_POO_Grupo1.pdf](./docs/Fase2_POO_Grupo1.pdf)
* **Tecnología y Sociedad (PDF):** [Fase2_Tecnologia_y_Sociedad_Grupo1.pdf](./docs/Fase2_Tecnologia_y_Sociedad_Grupo1.pdf)

### Fase 3
* **Documento de Diseño POO (PDF):** [Fase3_POO_Grupo1.pdf](./docs/Fase3_POO_Grupo1.pdf)
* **Fundamentos de Seguridad (PDF):** [Fase3_Fundamentos_Seguridad_Grupo1.pdf](./docs/Fase3_Fundamentos_Seguridad_Grupo1.pdf)
* **Diagramas Editables (`.drawio`):** Disponibles en la carpeta [docs/](./docs/)

### Fase 4
* **Informe Final de Implementación, Pruebas y Cierre de Observaciones (PDF):** [Fase4_POO_Grupo1.pdf](./docs/Fase4_POO_Grupo1.pdf)
* **Diagrama de Clases Actualizado (editable `.drawio`):** [clases_fase4.drawio](./docs/clases_fase4.drawio)

### Interfaz gráfica
* **Informe de Interfaz Gráfica, Accesibilidad, Usabilidad y Correcciones de Fase 4 (PDF):** [Interfaz_POO_Grupo1.pdf](./docs/Interfaz_POO_Grupo1.pdf)

---

## 9. Licencia y Créditos

* **Licencia:** Este proyecto se distribuye bajo la licencia **MIT**. Consultar el texto completo en [LICENSE](./LICENSE).
* **Librerías y herramientas:** Biblioteca estándar de Go (`net`, `crypto/tls`, `encoding/json`, `net/http`, `embed`, `io/fs`, `sync`, `bufio`), HTML5/CSS3/JavaScript estándar (sin frameworks externos para la interfaz gráfica), FastAPI, Uvicorn, bcrypt, PyJWT, python-dotenv, pytest, Draw.io y LogMeIn Hamachi.
* **Código ajeno:** No se incorporó código fuente copiado de terceros; la totalidad de los paquetes de `app-go/` (incluyendo `internal/gui` y `cmd/gui`) y `auth-service/` fue desarrollada para este proyecto.
* **Uso de Inteligencia Artificial:** Se utilizó **Google Gemini** únicamente como apoyo auxiliar para resolver dudas puntuales de sintaxis en Go (`embed`, concurrencia con `net/http`), verificar criterios de contraste y accesibilidad WCAG (`RNF-05`) y revisar la redacción técnica de las tablas del informe. Toda la compilación, ejecución en dos equipos, pruebas con usuarios y commits en el repositorio fueron realizados por los integrantes.

---

## 10. Autores y Contribuciones

* **Andrés Guaminga (`itsAndy35`):** Implementación del servidor concurrente (`app-go/internal/chatserver`, `cmd/server`), integración HTTP con FastAPI (`app-go/internal/auth`), coordinación del paquete `internal/gui` y pruebas de despliegue en dos equipos.
* **Bryan Merino:** Implementación de los modelos compartidos (`app-go/internal/models`), capa de almacenamiento concurrente en RAM e historial básico (`app-go/internal/storage`), pruebas funcionales y validación en el equipo cliente.
* **Juan Pindo:** Implementación del cliente TCP/TLS (`app-go/internal/chatclient`), carga de configuración externa (`app-go/internal/config`), vistas accesibles de la interfaz gráfica (`internal/gui/web`), documentación del `README.md` y evaluación de usabilidad (`RNF-05`).