"""Revisa que los casos de prueba cumplan comun/formato.md.

Uso: python comun/casos/verificar.py

No vuelve a calcular cada número: eso les toca a los dos agentes. Revisa que las claves, los
tipos, el orden, los estados y las sumas sean posibles según el contrato.
"""
import json
import re
import struct
import sys
from pathlib import Path

CARPETA = Path(__file__).parent
ESTADOS = ("activo", "apagado", "incompleto", "falla")
LLAVES_CASO = {"descripcion", "base", "comun", "antes", "entre", "despues", "historial", "esperado"}
PRIVADOS = ("/cmdline", "/environ")


class Campo:
    """Un dato suelto: su tipo y si puede ir en null."""

    def __init__(self, *tipos, nulo=True):
        self.tipos, self.nulo = tipos, nulo

    def acepta(self, valor):
        if valor is None:
            return self.nulo
        return type(valor) in self.tipos


class Porcentaje(Campo):
    def __init__(self):
        super().__init__(int, float)


ENTERO, NUMERO, TEXTO, LOGICO, PCT = Campo(int), Campo(int, float), Campo(str), Campo(bool), Porcentaje()
FIJO, NOMBRE = Campo(int, nulo=False), Campo(str, nulo=False)

PARTE = {"nombre": NOMBRE, "tipo": NOMBRE, "estado": NOMBRE, "cpu_pct": PCT, "ram_kb": ENTERO}
ESTADO = {
    "v": FIJO,
    "hora": FIJO,
    "agente": {"lenguaje": NOMBRE, "version": NOMBRE},
    "equipo": {"nombre": TEXTO, "modelo": TEXTO, "encendido_s": ENTERO, "nucleos": ENTERO},
    "cpu": {"pct": PCT, "nucleos_pct": [PCT], "mhz": ENTERO, "carga": [NUMERO]},
    "ram": {"total_kb": ENTERO, "usada_kb": ENTERO, "disponible_kb": ENTERO, "swap_usada_kb": ENTERO},
    "temperatura": {"cpu_c": NUMERO, "nvme_c": NUMERO},
    "ventilador_rpm": ENTERO,
    "voltaje_bajo": LOGICO,
    "discos": [{"montaje": NOMBRE, "total_kb": ENTERO, "usado_kb": ENTERO}],
    "disco_bps": {"lee": ENTERO, "escribe": ENTERO},
    "red_bps": {"recibe": ENTERO, "envia": ENTERO},
    "capacidad": {"reserva_kb": ENTERO, "libre_ahora_kb": ENTERO, "pico_kb": ENTERO, "tipico_kb": ENTERO,
                  "caben": ENTERO, "limita": TEXTO, "dias_medidos": FIJO},
    "inventario_s": ENTERO,
    "sistema": {"cpu_pct": PCT, "ram_kb": ENTERO, "partes": [PARTE]},
    "proyectos": [{"id": NOMBRE, "nombre": NOMBRE, "orden": ENTERO, "estado": NOMBRE, "cpu_pct": PCT,
                   "ram_kb": ENTERO, "cache_kb": ENTERO, "limite_kb": ENTERO, "partes": [PARTE]}],
}

PROCESO = {"pid": FIJO, "nombre": NOMBRE, "proyecto": TEXTO, "cpu_pct": PCT, "ram_kb": FIJO}
PASO = {"estado": NOMBRE, "cpu": TEXTO, "atenuado": Campo(bool, nulo=False), "aviso": TEXTO, "espera_s": FIJO}
REGISTRO = struct.Struct("<IHHHHIIHH")
SECCIONES = {
    "procesos": ("lectura", "seleccion"),
    "historial": ("registro", "minuto", "archivo", "consulta"),
    "capacidad": ("casos",),
    "textos": ("porcentaje", "kb", "temperatura", "velocidad", "encendido", "caben"),
    "ventana": ("casos", "avisos", "ejemplo"),
    "red": ("host",),
}
AVISOS = (
    r"Voltaje bajo: revisa la fuente de la Pi",
    r"La CPU está a \d+ °C",
    r"Queda menos del 20 % de la RAM",
    r"La lista de proyectos puede estar desactualizada",
)
FORMA_TEXTO = {
    "porcentaje": r"(<0\.1|\d{1,3}\.\d) %",
    "kb": r"(<1|[1-9]?\d{1,2}|10[01]\d|102[0-3]) MB|\d+\.\d GB",
    "temperatura": r"\d+ °C",
    "velocidad": r"\d+ B/s|\d+\.\d [KM]B/s",
    "encendido": r"(\d+ d )?\d+ h|(\d+ h )?\d+ min",
    "caben": r"(Caben unos \d+ proyectos más|Cabe 1 proyecto más|No cabe otro proyecto), según los picos de (1 día|\d días)",
}


def mezclar(base, parche):
    """Aplica el parche encima: los objetos se mezclan, lo demás se reemplaza y null borra."""
    if not isinstance(base, dict) or not isinstance(parche, dict):
        return parche
    r = dict(base)
    for k, v in parche.items():
        if v is None:
            r.pop(k, None)
        else:
            r[k] = mezclar(r.get(k), v)
    return r


def resolver(caso):
    """El caso ya mezclado con su base. `esperado` y `descripcion` no se heredan."""
    if "base" not in caso:
        return caso
    ruta = CARPETA / "estado" / f"{caso['base']}.json"
    if not ruta.is_file():
        raise ValueError(f"la base no existe: {caso['base']}")
    base = json.loads(ruta.read_text(encoding="utf-8"))
    parche = {k: v for k, v in caso.items() if k not in ("base", "esperado", "descripcion")}
    r = mezclar({k: v for k, v in base.items() if k not in ("esperado", "descripcion")}, parche)
    return r | {k: caso[k] for k in ("esperado", "descripcion") if k in caso}


def centesimas(pct):
    return round(pct * 100)


def revisar_forma(valor, forma, ruta, errores):
    """Claves, tipos y porcentajes, contra el contrato."""
    if isinstance(forma, Campo):
        if not forma.acepta(valor):
            errores.append(f"tipo incorrecto: {ruta} = {valor!r}")
        elif isinstance(forma, Porcentaje) and valor is not None:
            if abs(valor * 100 - round(valor * 100)) > 1e-6:
                errores.append(f"más de 2 decimales: {ruta} = {valor}")
            if not 0 <= valor <= 100:
                errores.append(f"fuera de 0 a 100: {ruta} = {valor}")
    elif isinstance(forma, list):
        if not isinstance(valor, list):
            errores.append(f"tipo incorrecto: {ruta} debe ser una lista")
            return
        for i, v in enumerate(valor):
            revisar_forma(v, forma[0], f"{ruta}[{i}]", errores)
    elif not isinstance(valor, dict):
        errores.append(f"tipo incorrecto: {ruta} debe ser un objeto")
    else:
        for k, v in valor.items():
            sub = f"{ruta}.{k}" if ruta else k
            if k in forma:
                revisar_forma(v, forma[k], sub, errores)
            else:
                errores.append(f"clave que no está en el contrato: {sub}")


def suma(valores):
    """La suma, o None si falta alguno."""
    return None if any(v is None for v in valores) else sum(valores)


def en_orden(nombres):
    return nombres == sorted(nombres, key=lambda n: n.encode())


def revisar_partes(partes, donde, errores):
    if not en_orden([p["nombre"] for p in partes]):
        errores.append(f"{donde}: partes no está en orden")
    for p in partes:
        if p.get("estado", "activo") not in ESTADOS or p.get("estado") == "incompleto":
            errores.append(f"{donde}, {p['nombre']}: estado desconocido: {p['estado']}")


def revisar_proyecto(p, errores):
    donde = f"proyecto {p['id']}"
    if p["id"] == "_pi" or re.search(r"[\x00-\x1f\x7f]", p["id"]):
        errores.append(f"{donde!r}: id que no se puede guardar")
    if p.get("estado", "activo") not in ESTADOS:
        errores.append(f"{donde}: estado desconocido: {p['estado']}")
    if "partes" not in p:
        return
    partes = p["partes"]
    revisar_partes(partes, donde, errores)
    if "ram_kb" in p and all("ram_kb" in x for x in partes) and p["ram_kb"] != suma([x["ram_kb"] for x in partes]):
        errores.append(f"{donde}: ram_kb no es la suma de sus partes")
    if "cpu_pct" in p and all("cpu_pct" in x for x in partes):
        total = suma([None if x["cpu_pct"] is None else centesimas(x["cpu_pct"]) for x in partes])
        if total != (None if p["cpu_pct"] is None else centesimas(p["cpu_pct"])):
            errores.append(f"{donde}: cpu_pct no es la suma de sus partes")
    if "estado" in p and all("estado" in x for x in partes):
        if any(x["estado"] == "falla" for x in partes) != (p["estado"] == "falla"):
            errores.append(f"{donde}: solo debe estar en falla si una parte lo está")


def meminfo(caso):
    """MemTotal y MemAvailable de la última lectura."""
    archivos = mezclar(caso.get("comun", {}), caso["despues"]).get("archivos", {})
    texto = archivos.get("/proc/meminfo", "")
    datos = dict(re.findall(r"^(\w+):\s+(\d+)", texto, re.M))
    return int(datos["MemTotal"]), int(datos["MemAvailable"])


def revisar_sistema(caso, errores):
    """Lo que no es de ningún proyecto es del sistema. Hace falta la lista completa de proyectos."""
    e = caso["esperado"]
    sistema, proyectos = e.get("sistema", {}), e.get("proyectos")
    if proyectos is None:
        return
    if sistema.get("ram_kb") is not None and all("ram_kb" in p for p in proyectos):
        total, disponible = meminfo(caso)
        resto = max(0, total - disponible - sum(p["ram_kb"] or 0 for p in proyectos))
        if sistema["ram_kb"] != resto:
            errores.append(f"sistema.ram_kb no es el resto: debe ser {resto}")
    pct = e.get("cpu", {}).get("pct")
    if sistema.get("cpu_pct") is not None and pct is not None and all("cpu_pct" in p for p in proyectos):
        resto = max(0, centesimas(pct) - sum(centesimas(p["cpu_pct"] or 0) for p in proyectos))
        if centesimas(sistema["cpu_pct"]) != resto:
            errores.append(f"sistema.cpu_pct no es el resto: debe ser {resto / 100}")


def revisar_estructura(caso, errores):
    for k in ("descripcion", "despues", "esperado"):
        if k not in caso:
            errores.append(f"falta {k}")
    for k in caso.keys() - LLAVES_CASO:
        errores.append(f"clave desconocida del caso: {k}")
    if "entre" in caso and "antes" not in caso:
        errores.append("entre necesita antes")
    lecturas = [caso[k] for k in ("antes",) if k in caso] + caso.get("entre", []) + [caso[k] for k in ("despues",) if k in caso]
    if any(a["ms"] >= b["ms"] for a, b in zip(lecturas, lecturas[1:])):
        errores.append("las lecturas no van en orden")
    for lectura in [caso.get("comun", {}), *lecturas]:
        for ruta in lectura.get("archivos", {}):
            if ruta.endswith(PRIVADOS):
                errores.append(f"archivo privado: {ruta}")


def revisar(caso, nombre):
    """Los errores de un caso de /v1/estado, un texto por cada uno."""
    errores = []
    try:
        caso = resolver(caso)
    except ValueError as e:
        return [f"{nombre}: {e}"]
    revisar_estructura(caso, errores)
    if not errores:
        esperado = caso["esperado"]
        revisar_forma(esperado, ESTADO, "", errores)
        # Las sumas solo tienen sentido si las claves y los tipos están bien.
        if not any(e.startswith("tipo") for e in errores):
            proyectos = esperado.get("proyectos", [])
            if not en_orden([p["id"] for p in proyectos]):
                errores.append("proyectos no está en orden")
            for p in proyectos:
                revisar_proyecto(p, errores)
            revisar_partes(esperado.get("sistema", {}).get("partes", []), "sistema", errores)
            revisar_sistema(caso, errores)
    return [f"{nombre}: {e}" for e in errores]


def leer_registro(hexadecimal):
    """Un registro del historial, como los números que se guardaron."""
    minuto, entidad, temp, cpu, cpu_max, ram, ram_max, lecturas, _ = REGISTRO.unpack(bytes.fromhex(hexadecimal))
    return {"minuto": minuto, "entidad": entidad, "temp_c": None if temp == 0xFFFF else temp / 10,
            "cpu_pct": None if cpu == 0xFFFF else cpu / 100, "cpu_max_pct": None if cpu_max == 0xFFFF else cpu_max / 100,
            "ram_kb": None if ram == 0xFFFFFFFF else ram, "ram_max_kb": None if ram_max == 0xFFFFFFFF else ram_max,
            "lecturas": lecturas}


def revisar_procesos(seccion, _entrada, esperado, errores):
    if len(esperado) > 50:
        errores.append("más de 50 procesos")
    if seccion == "lectura":
        revisar_forma(esperado, [PROCESO], "procesos", errores)
        if not errores and esperado != sorted(esperado, key=lambda p: (-p["ram_kb"], p["pid"])):
            errores.append("la lista no está en orden")


DIA_ARCHIVO = 29968114 // 1440  # los casos de «archivo» son de 2026-12-24.bin


def revisar_historial(seccion, entrada, esperado, errores):
    if seccion in ("registro", "minuto"):
        if len(bytes.fromhex(esperado)) != REGISTRO.size:
            errores.append("el registro no mide 24 bytes")
        elif seccion == "registro" and leer_registro(esperado) != entrada:
            errores.append(f"los bytes no dicen lo mismo: {leer_registro(esperado)}")
    elif seccion == "archivo":
        datos = bytes.fromhex(entrada)
        completos = len(datos) // REGISTRO.size
        minutos = [REGISTRO.unpack_from(datos, i * REGISTRO.size)[0] for i in range(completos)]
        minutos = [m for m in minutos if m // 1440 == DIA_ARCHIVO]
        if esperado != {"bytes": completos * REGISTRO.size, "minutos": minutos}:
            errores.append("no es lo que trae el archivo")
    elif esperado["codigo"] == 200:
        minutos = (esperado["hasta"] - esperado["desde"]) // 60
        if esperado["paso_min"] != (minutos + 719) // 720:
            errores.append("paso_min no corresponde al rango")
        if max(esperado.get("cantidad", 0), len(esperado.get("puntos", []))) > 720:
            errores.append("más de 720 puntos")
    elif esperado["codigo"] not in (400, 404):
        errores.append(f"código desconocido: {esperado['codigo']}")


def revisar_capacidad(_seccion, _entrada, esperado, errores):
    revisar_forma(esperado, ESTADO["capacidad"], "", errores)
    juntos = [esperado[k] is None for k in ("tipico_kb", "caben", "limita")]
    if any(juntos) != all(juntos):
        errores.append("tipico_kb, caben y limita van juntos en null")
    if (esperado["caben"] or 0) < 0:
        errores.append("caben es negativo")
    if esperado["limita"] not in ("ram", "cpu", None):
        errores.append(f"limita desconocido: {esperado['limita']}")


def revisar_textos(seccion, entrada, esperado, errores):
    if seccion == "caben" and entrada["caben"] is None:
        if esperado != "Todavía no hay datos para calcular cuántos proyectos caben":
            errores.append(f"texto con forma desconocida: {esperado}")
    elif entrada is None:
        if esperado != "—":
            errores.append(f"un dato ausente se escribe «—» y no «{esperado}»")
    elif not re.fullmatch(FORMA_TEXTO[seccion], esperado):
        errores.append(f"texto con forma desconocida: {esperado}")


def revisar_ventana(seccion, entrada, esperado, errores):
    if seccion == "ejemplo":
        revisar_forma(entrada, ESTADO, "", errores)
        return
    if seccion == "avisos":
        lugares = [next((i for i, a in enumerate(AVISOS) if re.fullmatch(a, texto)), -1) for texto in esperado]
        if -1 in lugares or lugares != sorted(set(lugares)):
            errores.append(f"avisos desconocidos o en otro orden: {esperado}")
        return
    if len(entrada) != len(esperado):
        errores.append("faltan pasos en esperado")
    revisar_forma(esperado, [PASO], "", errores)
    for p in esperado:
        if p["estado"] not in ("Conectando…", "En línea", "Sin conexión"):
            errores.append(f"estado desconocido: {p['estado']}")


def revisar_red(_seccion, entrada, esperado, errores):
    propio = re.fullmatch(r"(\[[0-9a-f:]+\]|\d+(\.\d+){3}|[a-z0-9-]+\.?|([a-z0-9-]+\.)+ts\.net\.?)(:\d+)?", entrada, re.I)
    if esperado != (200 if propio else 403):
        errores.append(f"a {entrada} no se le contesta {esperado}")


def revisar_archivo(datos, archivo):
    """Los errores de procesos, historial, capacidad, textos, ventana o red."""
    revisor = globals()[f"revisar_{archivo}"]
    salida = []
    for seccion, casos in datos.items():
        if seccion not in SECCIONES[archivo]:
            salida.append(f"{archivo}: sección desconocida: {seccion}")
            continue
        for i, caso in enumerate(casos):
            errores = []
            if caso.keys() - {"nombre"} != {"entrada", "esperado"}:
                errores.append("debe traer entrada y esperado")
            else:
                revisor(seccion, caso["entrada"], caso["esperado"], errores)
            salida += [f"{archivo}, {seccion}, {caso.get('nombre', i + 1)}: {e}" for e in errores]
    return salida


def main():
    sys.stdout.reconfigure(encoding="utf-8")
    errores, casos, otros = [], 0, 0
    for ruta in sorted((CARPETA / "estado").glob("*.json")):
        casos += 1
        try:
            errores += revisar(json.loads(ruta.read_text(encoding="utf-8")), ruta.stem)
        except (ValueError, KeyError, TypeError) as e:
            errores.append(f"{ruta.stem}: no se pudo revisar: {e!r}")
    for archivo in SECCIONES:
        ruta = CARPETA / f"{archivo}.json"
        if not ruta.is_file():
            errores.append(f"falta {ruta.name}")
            continue
        try:
            datos = json.loads(ruta.read_text(encoding="utf-8"))
            otros += sum(map(len, datos.values()))
            errores += revisar_archivo(datos, archivo)
        except (ValueError, KeyError, TypeError) as e:
            errores.append(f"{archivo}: no se pudo revisar: {e!r}")
    print("\n".join(errores) if errores else f"{casos} casos de estado y {otros} de lo demás, correctos")
    return 1 if errores else 0


if __name__ == "__main__":
    sys.exit(main())
