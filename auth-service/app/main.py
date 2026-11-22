import os
import sqlite3
from datetime import datetime, timedelta, timezone
import bcrypt
import jwt
from dotenv import load_dotenv
from fastapi import FastAPI, HTTPException, Depends, status
from fastapi.security import HTTPBearer, HTTPAuthorizationCredentials
from pydantic import BaseModel, Field

load_dotenv()

SECRET_KEY = os.getenv("JWT_SECRET_KEY", "dev_only_key")
ALGORITHM = "HS256"
EXPIRE_MINUTES = int(os.getenv("JWT_EXPIRE_MINUTES", "30"))
DB_PATH = os.getenv("DB_PATH", "users.db")

app = FastAPI(title="Auth Service - Chat Empresarial UIDE")
security = HTTPBearer(auto_error=False)


def init_db():
    conn = sqlite3.connect(DB_PATH)
    conn.execute("""
        CREATE TABLE IF NOT EXISTS users (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            username TEXT UNIQUE NOT NULL,
            password_hash TEXT NOT NULL,
            role TEXT NOT NULL
        )
    """)
    conn.commit()
    conn.close()


init_db()


class RegisterRequest(BaseModel):
    username: str = Field(..., min_length=3, max_length=30)
    password: str = Field(..., min_length=8, max_length=64)
    role: str = Field(default="Empleado")


class LoginRequest(BaseModel):
    username: str
    password: str


class SalaRequest(BaseModel):
    nombre_sala: str = Field(..., min_length=3, max_length=30)


def validar_sesion(credentials: HTTPAuthorizationCredentials = Depends(security)):
    if credentials is None:
        raise HTTPException(
            status_code=status.HTTP_401_UNAUTHORIZED,
            detail="Acceso denegado: token no proporcionado.",
        )
    try:
        return jwt.decode(credentials.credentials, SECRET_KEY, algorithms=[ALGORITHM])
    except jwt.ExpiredSignatureError:
        raise HTTPException(status_code=401, detail="Sesión vencida.")
    except jwt.InvalidTokenError:
        raise HTTPException(status_code=401, detail="Token inválido.")


@app.post("/api/v1/auth/register", status_code=status.HTTP_201_CREATED)
def register(data: RegisterRequest):
    if data.role not in ("Empleado", "Administrador"):
        raise HTTPException(status_code=400, detail="Rol inválido.")

    pw_hash = bcrypt.hashpw(data.password.encode("utf-8"), bcrypt.gensalt()).decode("utf-8")

    conn = sqlite3.connect(DB_PATH)
    try:
        conn.execute(
            "INSERT INTO users (username, password_hash, role) VALUES (?, ?, ?)",
            (data.username, pw_hash, data.role),
        )
        conn.commit()
    except sqlite3.IntegrityError:
        raise HTTPException(status_code=409, detail="El usuario ya existe.")
    finally:
        conn.close()

    return {"mensaje": "Usuario registrado", "username": data.username, "role": data.role}


@app.post("/api/v1/auth/login")
def login(data: LoginRequest):
    conn = sqlite3.connect(DB_PATH)
    row = conn.execute(
        "SELECT username, password_hash, role FROM users WHERE username = ?",
        (data.username,),
    ).fetchone()
    conn.close()

    if not row or not bcrypt.checkpw(data.password.encode("utf-8"), row[1].encode("utf-8")):
        raise HTTPException(status_code=401, detail="Credenciales inválidas.")

    exp = datetime.now(timezone.utc) + timedelta(minutes=EXPIRE_MINUTES)
    token = jwt.encode({"sub": row[0], "role": row[2], "exp": exp}, SECRET_KEY, algorithm=ALGORITHM)
    return {"access_token": token, "token_type": "bearer", "role": row[2]}


@app.get("/api/v1/auth/verify")
def verify(user=Depends(validar_sesion)):
    return {"estado": "Sesión válida", "usuario": user["sub"], "rol": user["role"]}


@app.post("/api/v1/admin/salas")
def crear_sala_admin(data: SalaRequest, user=Depends(validar_sesion)):
    if user.get("role") != "Administrador":
        raise HTTPException(
            status_code=status.HTTP_403_FORBIDDEN,
            detail="Acceso Denegado: se requiere rol Administrador.",
        )
    return {"estado": "Acceso permitido", "sala": data.nombre_sala, "autorizado_por": user["sub"]}
