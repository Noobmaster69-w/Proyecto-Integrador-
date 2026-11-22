import os
import sqlite3
from fastapi.testclient import TestClient

os.environ["DB_PATH"] = "test_users.db"
if os.path.exists("test_users.db"):
    os.remove("test_users.db")

from app.main import app, init_db

init_db()
client = TestClient(app)


def test_ps01_registro_y_hash_bcrypt():
    r1 = client.post("/api/v1/auth/register", json={"username": "admin_test", "password": "PasswordDemo2026!", "role": "Administrador"})
    r2 = client.post("/api/v1/auth/register", json={"username": "emp_test", "password": "PasswordDemo2026!", "role": "Empleado"})
    assert r1.status_code == 201
    assert r2.status_code == 201

    conn = sqlite3.connect("test_users.db")
    hashes = [row[0] for row in conn.execute("SELECT password_hash FROM users").fetchall()]
    conn.close()
    assert all(h.startswith("$2b$") and "PasswordDemo2026!" not in h for h in hashes)


def test_ps02_login_valido():
    r = client.post("/api/v1/auth/login", json={"username": "admin_test", "password": "PasswordDemo2026!"})
    assert r.status_code == 200
    assert "access_token" in r.json()


def test_ps03_login_invalido_rechazado():
    r = client.post("/api/v1/auth/login", json={"username": "admin_test", "password": "ClaveIncorrecta!"})
    assert r.status_code == 401


def test_ps04_bloqueo_inyeccion_sql():
    r = client.post("/api/v1/auth/login", json={"username": "admin_test' OR '1'='1", "password": "x"})
    assert r.status_code == 401


def test_ps05_autorizacion_admin_permitida():
    token = client.post("/api/v1/auth/login", json={"username": "admin_test", "password": "PasswordDemo2026!"}).json()["access_token"]
    r = client.post("/api/v1/admin/salas", json={"nombre_sala": "Seguridad"}, headers={"Authorization": f"Bearer {token}"})
    assert r.status_code == 200


def test_ps06_autorizacion_empleado_y_sin_token_denegada():
    token_emp = client.post("/api/v1/auth/login", json={"username": "emp_test", "password": "PasswordDemo2026!"}).json()["access_token"]
    r_emp = client.post("/api/v1/admin/salas", json={"nombre_sala": "Gerencia"}, headers={"Authorization": f"Bearer {token_emp}"})
    r_sin = client.post("/api/v1/admin/salas", json={"nombre_sala": "Gerencia"})
    assert r_emp.status_code == 403
    assert r_sin.status_code == 401
