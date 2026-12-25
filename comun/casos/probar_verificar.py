"""Pruebas de verificar.py. Se corren con: python comun/casos/probar_verificar.py"""
import copy
import json
import unittest

from verificar import CARPETA, mezclar, revisar, revisar_archivo


def parte(nombre="a.service", **cambios):
    return {"nombre": nombre, "tipo": "systemd", "estado": "activo", "cpu_pct": 0.2, "ram_kb": 100} | cambios


def proyecto(id="a", **cambios):
    p = {"id": id, "nombre": id, "orden": 1, "estado": "activo", "cpu_pct": 0.2, "ram_kb": 100,
         "cache_kb": 5, "limite_kb": None, "partes": [parte(id + ".service")]}
    return p | cambios


def caso():
    return {
        "descripcion": "Un caso correcto",
        "comun": {"archivos": {"/proc/meminfo": "MemTotal: 1000 kB\nMemAvailable: 600 kB\n"}},
        "antes": {"ms": 0, "hora": 98},
        "despues": {"ms": 2000, "hora": 100},
        "esperado": {
            "cpu": {"pct": 2.0},
            "sistema": {"cpu_pct": 1.6, "ram_kb": 200, "partes": []},
            "proyectos": [proyecto("a"), proyecto("b", orden=2)],
        },
    }


class Verificador(unittest.TestCase):
    def falla(self, texto, cambiar):
        c = copy.deepcopy(caso())
        cambiar(c)
        errores = revisar(c, "prueba")
        self.assertTrue(any(texto in e for e in errores), f"faltó «{texto}» en {errores}")

    def test_un_caso_correcto_no_tiene_errores(self):
        self.assertEqual(revisar(caso(), "prueba"), [])

    def test_la_suma_de_las_partes(self):
        self.falla("ram_kb no es la suma", lambda c: c["esperado"]["proyectos"][0].update(ram_kb=101))
        self.falla("cpu_pct no es la suma", lambda c: c["esperado"]["proyectos"][0].update(cpu_pct=0.3))

    def test_una_parte_sin_dato_deja_la_suma_sin_dato(self):
        self.falla("ram_kb no es la suma", lambda c: c["esperado"]["proyectos"][0]["partes"][0].update(ram_kb=None))

    def test_sistema_es_el_resto(self):
        self.falla("sistema.ram_kb no es el resto", lambda c: c["esperado"]["sistema"].update(ram_kb=201))
        self.falla("sistema.cpu_pct no es el resto", lambda c: c["esperado"]["sistema"].update(cpu_pct=1.7))

    def test_estados(self):
        self.falla("estado desconocido", lambda c: c["esperado"]["proyectos"][0].update(estado="caido"))
        self.falla("estado desconocido", lambda c: c["esperado"]["proyectos"][0]["partes"][0].update(estado="incompleto"))
        self.falla("solo debe estar en falla", lambda c: c["esperado"]["proyectos"][0]["partes"][0].update(estado="falla"))

    def test_orden(self):
        self.falla("proyectos no está en orden", lambda c: c["esperado"]["proyectos"].reverse())

        def partes_al_reves(c):
            c["esperado"]["proyectos"][0]["partes"] = [parte("z.service", ram_kb=60, cpu_pct=0.1), parte("a.service", ram_kb=40, cpu_pct=0.1)]
        self.falla("partes no está en orden", partes_al_reves)

    def test_porcentajes(self):
        self.falla("más de 2 decimales", lambda c: c["esperado"]["cpu"].update(pct=2.001))
        self.falla("fuera de 0 a 100", lambda c: c["esperado"]["cpu"].update(pct=100.01))
        self.falla("más de 2 decimales", lambda c: c["esperado"]["cpu"].update(nucleos_pct=[1.234]))

    def test_claves_y_tipos(self):
        self.falla("clave que no está en el contrato: proyectos[0].cmdline", lambda c: c["esperado"]["proyectos"][0].update(cmdline="x"))
        self.falla("clave que no está en el contrato: ip", lambda c: c["esperado"].update(ip="x"))
        self.falla("tipo incorrecto: hora", lambda c: c["esperado"].update(hora="100"))
        self.falla("tipo incorrecto: proyectos[0].id", lambda c: c["esperado"]["proyectos"][0].update(id=None))

    def test_archivos_privados(self):
        self.falla("archivo privado", lambda c: c["comun"]["archivos"].update({"/proc/1/cmdline": "x"}))
        self.falla("archivo privado", lambda c: c["despues"].update(archivos={"/proc/1/environ": "x"}))

    def test_estructura(self):
        self.falla("la base no existe", lambda c: c.update(base="no-hay-tal-caso"))
        self.falla("falta descripcion", lambda c: c.pop("descripcion"))
        self.falla("falta despues", lambda c: c.pop("despues"))
        self.falla("falta esperado", lambda c: c.pop("esperado"))
        self.falla("clave desconocida del caso: extra", lambda c: c.update(extra=1))
        self.falla("las lecturas no van en orden", lambda c: c["antes"].update(ms=2000))

    def test_lecturas_intermedias(self):
        c = caso()
        c["entre"] = [{"ms": 500, "hora": 99}, {"ms": 1000, "hora": 99}]
        self.assertEqual(revisar(c, "prueba"), [])
        self.falla("las lecturas no van en orden", lambda c: c.update(entre=[{"ms": 1000, "hora": 99}, {"ms": 500, "hora": 99}]))
        self.falla("las lecturas no van en orden", lambda c: c.update(entre=[{"ms": 2000, "hora": 99}]))
        self.falla("entre necesita antes", lambda c: (c.pop("antes"), c.update(entre=[{"ms": 1, "hora": 99}])))
        self.falla("archivo privado", lambda c: c.update(entre=[{"ms": 1, "hora": 99, "archivos": {"/proc/1/cmdline": "x"}}]))

    def test_mezclar(self):
        base = {"a": {"x": 1, "y": 2}, "l": [1, 2], "t": "hola"}
        parche = {"a": {"y": None, "z": 3}, "l": [9], "t": None}
        self.assertEqual(mezclar(base, parche), {"a": {"x": 1, "z": 3}, "l": [9]})
        self.assertEqual(base, {"a": {"x": 1, "y": 2}, "l": [1, 2], "t": "hola"})


class OtrosArchivos(unittest.TestCase):
    """procesos, historial, capacidad, textos y ventana."""

    def revisar(self, archivo, seccion, entrada, esperado):
        return revisar_archivo({seccion: [{"nombre": "x", "entrada": entrada, "esperado": esperado}]}, archivo)

    def falla(self, texto, *args):
        errores = self.revisar(*args)
        self.assertTrue(any(texto in e for e in errores), f"faltó «{texto}» en {errores}")

    def test_mas_de_50_procesos(self):
        def lista(n):
            return [{"pid": i + 1, "nombre": "p", "proyecto": None, "cpu_pct": 0, "ram_kb": 0} for i in range(n)]
        self.assertEqual(self.revisar("procesos", "lectura", {}, lista(50)), [])
        self.falla("más de 50 procesos", "procesos", "lectura", {}, lista(51))
        self.falla("más de 50 procesos", "procesos", "seleccion", [], list(range(51)))

    def test_procesos_en_orden(self):
        p = [{"pid": 1, "nombre": "a", "proyecto": None, "cpu_pct": 0, "ram_kb": 1},
             {"pid": 2, "nombre": "b", "proyecto": None, "cpu_pct": 0, "ram_kb": 2}]
        self.falla("no está en orden", "procesos", "lectura", {}, p)
        self.falla("clave que no está en el contrato", "procesos", "lectura", {}, [p[0] | {"cmdline": "x"}])

    REGISTRO = {"minuto": 29968114, "entidad": 1, "temp_c": 52.3, "cpu_pct": 0.2, "cpu_max_pct": 3.1,
                "ram_kb": 194560, "ram_max_kb": 201000, "lecturas": 30}
    BYTES = "f246c901 0100 0b02 1400 3601 00f80200 28110300 1e00 0000"

    def test_registro(self):
        self.assertEqual(self.revisar("historial", "registro", self.REGISTRO, self.BYTES), [])
        self.falla("no mide 24 bytes", "historial", "registro", self.REGISTRO, self.BYTES + "00")
        self.falla("los bytes no dicen lo mismo", "historial", "registro", self.REGISTRO | {"ram_kb": 194561}, self.BYTES)

    def test_archivo_cortado(self):
        self.assertEqual(self.revisar("historial", "archivo", self.BYTES * 2 + "0000", {"bytes": 48, "minutos": [29968114] * 2}), [])
        # Los registros de otro día no cuentan, pero el archivo no se recorta.
        ceros = "00" * 24
        self.assertEqual(self.revisar("historial", "archivo", self.BYTES + ceros, {"bytes": 48, "minutos": [29968114]}), [])
        self.assertNotEqual(self.revisar("historial", "archivo", self.BYTES + ceros, {"bytes": 48, "minutos": [29968114, 0]}), [])
        self.falla("no es lo que trae el archivo", "historial", "archivo", self.BYTES * 2 + "0000", {"bytes": 50, "minutos": [29968114] * 2})

    def test_mas_de_720_puntos(self):
        def r(n):
            return {"codigo": 200, "desde": 0, "hasta": 86400, "paso_min": 2, "cantidad": n}
        self.assertEqual(self.revisar("historial", "consulta", {}, r(720)), [])
        self.falla("más de 720 puntos", "historial", "consulta", {}, r(721))
        self.falla("paso_min no corresponde", "historial", "consulta", {}, r(720) | {"paso_min": 3})
        self.falla("código desconocido", "historial", "consulta", {}, {"codigo": 500})

    def test_capacidad(self):
        def c(**k):
            return {"reserva_kb": 1, "libre_ahora_kb": 0, "pico_kb": 1, "tipico_kb": 1, "caben": 0, "limita": "ram", "dias_medidos": 1} | k
        self.assertEqual(self.revisar("capacidad", "casos", {}, c()), [])
        self.falla("caben es negativo", "capacidad", "casos", {}, c(caben=-1))
        self.falla("van juntos en null", "capacidad", "casos", {}, c(caben=None))
        self.falla("limita desconocido", "capacidad", "casos", {}, c(limita="disco"))

    def test_textos(self):
        self.assertEqual(self.revisar("textos", "kb", None, "—"), [])
        self.falla("un dato ausente se escribe", "textos", "kb", None, "0 MB")
        self.falla("texto con forma desconocida", "textos", "kb", 1048500, "1024 MB")

    def test_ventana(self):
        paso = {"estado": "En línea", "cpu": "2.0 %", "atenuado": False, "aviso": None, "espera_s": 2}
        bien = {"bien": {"cpu_pct": 2.0, "inventario_s": 4}}
        self.assertEqual(self.revisar("ventana", "casos", [bien], [paso]), [])
        self.falla("faltan pasos", "ventana", "casos", [bien, bien], [paso])
        self.falla("estado desconocido", "ventana", "casos", [bien], [paso | {"estado": "Bien"}])

    def test_avisos(self):
        a = ["Voltaje bajo: revisa la fuente de la Pi", "La CPU está a 82 °C"]
        self.assertEqual(self.revisar("ventana", "avisos", {}, a), [])
        self.assertEqual(self.revisar("ventana", "avisos", {}, []), [])
        self.falla("avisos desconocidos o en otro orden", "ventana", "avisos", {}, a[::-1])
        self.falla("avisos desconocidos o en otro orden", "ventana", "avisos", {}, ["Hace calor"])

    def test_ejemplo(self):
        ejemplo = json.loads((CARPETA / "ventana.json").read_text(encoding="utf-8"))["ejemplo"][0]["entrada"]
        self.assertEqual(self.revisar("ventana", "ejemplo", ejemplo, None), [])
        self.falla("hora", "ventana", "ejemplo", ejemplo | {"hora": None}, None)

    def test_red(self):
        self.assertEqual(self.revisar("red", "host", "raspberry:8140", 200), [])
        self.assertEqual(self.revisar("red", "host", "sitio-ajeno.example", 403), [])
        self.falla("no se le contesta", "red", "host", "100.64.0.1.sitio-ajeno.example", 200)
        self.falla("no se le contesta", "red", "host", "100.64.0.1", 403)

    def test_seccion_y_llaves(self):
        self.falla("sección desconocida", "textos", "peso", 1, "1 kg")
        self.assertTrue(revisar_archivo({"kb": [{"entrada": 1}]}, "textos"))


if __name__ == "__main__":
    unittest.main()
