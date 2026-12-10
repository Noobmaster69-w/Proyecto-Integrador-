(function () {
  "use strict";

  const vistasAutenticadas = [
    "vista-chat",
    "vista-listar",
    "vista-historial",
    "vista-crear-sala",
    "vista-expulsar",
    "vista-cerrar-sesion"
  ];

  let vistaActiva = "vista-chat";
  let ultimoTotalMensajes = -1;
  let ultimaNotifClave = "";

  const elEstadoServidor = document.getElementById("estado-servidor");
  const elBadgeUsuario = document.getElementById("badge-usuario");
  const elNavPrincipal = document.getElementById("nav-principal");
  const elAlerta = document.getElementById("alerta-global");
  const elVistaLogin = document.getElementById("vista-login");
  const elNombreSala = document.getElementById("nombre-sala-actual");
  const elListaMensajes = document.getElementById("lista-mensajes");
  const elResultadoListado = document.getElementById("resultado-listado");
  const elResultadoHistorial = document.getElementById("resultado-historial");
  const elMensajeContenido = document.getElementById("mensaje-contenido");
  const elContadorBytes = document.getElementById("contador-bytes");

  function formatearHora(ts) {
    if (!ts) return "";
    const d = new Date(ts);
    if (isNaN(d.getTime())) return "";
    return d.toLocaleTimeString("es-EC", { hour12: false });
  }

  function mostrarAlerta(notif) {
    if (!notif || !notif.detalle) {
      elAlerta.className = "alerta oculto";
      elAlerta.textContent = "";
      return;
    }
    const clave = notif.tipo + "|" + notif.codigo + "|" + notif.detalle + "|" + notif.hora;
    if (clave === ultimaNotifClave) {
      return;
    }
    ultimaNotifClave = clave;

    let clase = "info";
    let prefijo = "[INFO]";
    if (notif.tipo === "OK") {
      clase = "ok";
      prefijo = "[OK]";
    } else if (notif.tipo === "ERROR") {
      clase = "error";
      prefijo = "[ERROR " + notif.codigo + "]";
    }
    elAlerta.className = "alerta " + clase;
    elAlerta.textContent = prefijo + " " + notif.detalle + (notif.hora ? " (" + notif.hora + ")" : "");
  }

  function cambiarVista(idVista) {
    vistaActiva = idVista;
    vistasAutenticadas.forEach((id) => {
      const sec = document.getElementById(id);
      if (sec) {
        sec.classList.toggle("oculto", id !== idVista);
      }
    });
    document.querySelectorAll(".nav-btn").forEach((btn) => {
      const esActiva = btn.getAttribute("data-vista") === idVista;
      btn.classList.toggle("activo", esActiva);
      if (esActiva) {
        btn.setAttribute("aria-current", "page");
      } else {
        btn.removeAttribute("aria-current");
      }
    });
  }

  function renderMensajes(mensajes) {
    if (!Array.isArray(mensajes)) return;
    if (mensajes.length === ultimoTotalMensajes) return;
    ultimoTotalMensajes = mensajes.length;

    elListaMensajes.innerHTML = "";
    if (mensajes.length === 0) {
      const p = document.createElement("p");
      p.className = "vacio";
      p.textContent = "Aún no hay mensajes en esta sesión.";
      elListaMensajes.appendChild(p);
      return;
    }

    mensajes.forEach((m) => {
      const item = document.createElement("div");
      item.className = "mensaje-item";

      const meta = document.createElement("div");
      meta.className = "mensaje-meta";
      meta.textContent = "[" + formatearHora(m.timestamp) + "] [" + m.sala_destino + "] " + m.remitente;

      const txt = document.createElement("p");
      txt.className = "mensaje-texto";
      txt.textContent = m.contenido;

      item.appendChild(meta);
      item.appendChild(txt);
      elListaMensajes.appendChild(item);
    });
    elListaMensajes.scrollTop = elListaMensajes.scrollHeight;
  }

  function renderHistorial(sala, historial) {
    elResultadoHistorial.innerHTML = "";
    if (!sala && (!historial || historial.length === 0)) {
      elResultadoHistorial.textContent = 'Ingrese la sala y presione "Consultar historial".';
      return;
    }

    const titulo = document.createElement("p");
    titulo.style.fontWeight = "700";
    titulo.style.marginTop = "0";
    titulo.textContent = "Historial de sala '" + sala + "' (" + historial.length + " mensajes)";
    elResultadoHistorial.appendChild(titulo);

    if (historial.length === 0) {
      const p = document.createElement("p");
      p.className = "vacio";
      p.textContent = "No existen mensajes previos registrados en esta sala.";
      elResultadoHistorial.appendChild(p);
      return;
    }

    const tabla = document.createElement("table");
    tabla.className = "tabla-historial";

    const thead = document.createElement("thead");
    thead.innerHTML = "<tr><th>Hora</th><th>Remitente</th><th>Mensaje</th></tr>";
    tabla.appendChild(thead);

    const tbody = document.createElement("tbody");
    historial.forEach((m) => {
      const tr = document.createElement("tr");
      const tdHora = document.createElement("td");
      tdHora.textContent = formatearHora(m.timestamp);
      const tdRem = document.createElement("td");
      tdRem.textContent = m.remitente;
      const tdMsg = document.createElement("td");
      tdMsg.textContent = m.contenido;
      tr.appendChild(tdHora);
      tr.appendChild(tdRem);
      tr.appendChild(tdMsg);
      tbody.appendChild(tr);
    });
    tabla.appendChild(tbody);
    elResultadoHistorial.appendChild(tabla);
  }

  function aplicarEstado(est) {
    if (!est) return;
    const estadoConn = est.conectado ? "Conectado" : "Sin conexión activa";
    elEstadoServidor.textContent = "Servidor Go: " + est.servidor_addr + " (" + estadoConn + ")";

    if (est.notificacion) {
      mostrarAlerta(est.notificacion);
    }

    if (est.autenticado) {
      elVistaLogin.classList.add("oculto");
      elNavPrincipal.classList.remove("oculto");
      elBadgeUsuario.classList.remove("oculto");
      elBadgeUsuario.textContent = "Usuario: " + est.usuario + " | Rol: " + est.rol + " | Sala: " + est.sala_actual;
      elNombreSala.textContent = est.sala_actual || "General";

      const inputHistSala = document.getElementById("historial-sala");
      if (inputHistSala && !inputHistSala.value) {
        inputHistSala.value = est.sala_actual || "General";
      }

      cambiarVista(vistaActiva);
      renderMensajes(est.mensajes);
      if (est.listado) {
        elResultadoListado.textContent = est.listado;
      }
      if (est.historial_sala) {
        renderHistorial(est.historial_sala, est.historial || []);
      }
    } else {
      elVistaLogin.classList.remove("oculto");
      elNavPrincipal.classList.add("oculto");
      elBadgeUsuario.classList.add("oculto");
      vistasAutenticadas.forEach((id) => {
        const sec = document.getElementById(id);
        if (sec) sec.classList.add("oculto");
      });
      ultimoTotalMensajes = -1;
    }
  }

  async function llamarAPI(url, metodo, cuerpo) {
    try {
      const opciones = { method: metodo, headers: {} };
      if (cuerpo !== undefined) {
        opciones.headers["Content-Type"] = "application/json";
        opciones.body = JSON.stringify(cuerpo);
      }
      const res = await fetch(url, opciones);
      const data = await res.json();
      aplicarEstado(data);
      return { ok: res.ok, status: res.status, data };
    } catch (err) {
      mostrarAlerta({
        tipo: "ERROR",
        codigo: 503,
        detalle: "No se pudo comunicar con el programa local de la interfaz Go.",
        hora: new Date().toLocaleTimeString("es-EC", { hour12: false })
      });
      return { ok: false, status: 503, data: null };
    }
  }

  // Navegacion entre pantallas
  document.querySelectorAll(".nav-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const destino = btn.getAttribute("data-vista");
      cambiarVista(destino);
      if (destino === "vista-listar") {
        llamarAPI("/api/listar", "POST");
      }
    });
  });

  // Alternar entre Modo Claro (Blanco / Naranja KTM) y Modo Oscuro (Negro / Naranja KTM)
  const btnTema = document.getElementById("btn-tema");
  function aplicarTemaOscuro(oscuro) {
    document.body.classList.toggle("modo-oscuro", oscuro);
    btnTema.setAttribute("aria-pressed", oscuro ? "true" : "false");
    btnTema.textContent = oscuro ? "Modo claro" : "Modo oscuro";
    try {
      localStorage.setItem("chat_tema_oscuro", oscuro ? "1" : "0");
    } catch (e) {}
  }

  let temaGuardado = false;
  try {
    temaGuardado = localStorage.getItem("chat_tema_oscuro") === "1";
  } catch (e) {}
  aplicarTemaOscuro(temaGuardado);

  btnTema.addEventListener("click", () => {
    aplicarTemaOscuro(!document.body.classList.contains("modo-oscuro"));
  });

  // Contador de bytes para RNF-06
  elMensajeContenido.addEventListener("input", () => {
    const bytes = new TextEncoder().encode(elMensajeContenido.value).length;
    elContadorBytes.textContent = bytes + " / 1024 bytes";
  });

  document.getElementById("btn-limpiar-mensaje").addEventListener("click", () => {
    elMensajeContenido.value = "";
    elContadorBytes.textContent = "0 / 1024 bytes";
    elMensajeContenido.focus();
  });

  // Formulario 1: Inicio de sesion
  document.getElementById("form-login").addEventListener("submit", async (e) => {
    e.preventDefault();
    const u = document.getElementById("login-usuario").value;
    const p = document.getElementById("login-password").value;
    vistaActiva = "vista-chat";
    const r = await llamarAPI("/api/login", "POST", { usuario: u, password: p });
    document.getElementById("login-password").value = "";
    if (r.ok) {
      elMensajeContenido.focus();
    }
  });

  // Formulario 2: Enviar mensaje
  document.getElementById("form-enviar").addEventListener("submit", async (e) => {
    e.preventDefault();
    const contenido = elMensajeContenido.value;
    const r = await llamarAPI("/api/enviar", "POST", { contenido });
    if (r.ok) {
      elMensajeContenido.value = "";
      elContadorBytes.textContent = "0 / 1024 bytes";
    }
    elMensajeContenido.focus();
  });

  // Formulario 2b: Unirse a sala
  document.getElementById("form-unirse").addEventListener("submit", async (e) => {
    e.preventDefault();
    const sala = document.getElementById("unirse-sala").value;
    const r = await llamarAPI("/api/unirse", "POST", { sala });
    if (r.ok) {
      document.getElementById("unirse-sala").value = "";
    }
  });

  // Pantalla 3: Listar salas y usuarios
  document.getElementById("btn-actualizar-listado").addEventListener("click", () => {
    llamarAPI("/api/listar", "POST");
  });

  // Pantalla 4: Consultar historial
  document.getElementById("form-historial").addEventListener("submit", (e) => {
    e.preventDefault();
    const sala = document.getElementById("historial-sala").value;
    const limite = parseInt(document.getElementById("historial-limite").value, 10) || 20;
    llamarAPI("/api/historial", "POST", { sala, limite });
  });

  // Pantalla 5: Crear sala
  document.getElementById("form-crear-sala").addEventListener("submit", async (e) => {
    e.preventDefault();
    const sala = document.getElementById("crear-sala-nombre").value;
    const r = await llamarAPI("/api/crear-sala", "POST", { sala });
    if (r.ok) {
      document.getElementById("crear-sala-nombre").value = "";
    }
  });

  // Pantalla 6: Expulsar usuario
  document.getElementById("form-expulsar").addEventListener("submit", async (e) => {
    e.preventDefault();
    const objetivo = document.getElementById("expulsar-usuario").value;
    const r = await llamarAPI("/api/expulsar", "POST", { objetivo });
    if (r.ok) {
      document.getElementById("expulsar-usuario").value = "";
    }
  });

  // Pantalla 7: Cierre de sesion
  document.getElementById("btn-confirmar-logout").addEventListener("click", () => {
    llamarAPI("/api/logout", "POST");
  });

  document.getElementById("btn-cancelar-logout").addEventListener("click", () => {
    cambiarVista("vista-chat");
  });

  // Sincronizacion periodica para recibir mensajes entrantes en tiempo real (RF-SW-02.3)
  llamarAPI("/api/estado", "GET");
  setInterval(() => {
    fetch("/api/estado")
      .then((r) => r.json())
      .then((est) => aplicarEstado(est))
      .catch(() => {});
  }, 1000);
})();
