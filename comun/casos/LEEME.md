# Casos de prueba

Las pruebas de Go y de Blood recorren estos mismos archivos. Las reglas están en [formato.md](../formato.md).

```
python comun/casos/verificar.py          revisa los casos
python comun/casos/probar_verificar.py   prueba al verificador
```

Los nombres, los ID y los números son inventados. No copies aquí datos de una Pi real.

## Casos de `/v1/estado`

Hay un archivo por caso en `estado/`:

```json
{ "descripcion": "…", "base": "normal",
  "comun":   { "archivos": {}, "systemctl": {}, "discos": [] },
  "antes":   { "ms": 0,    "hora": 1798086872, "archivos": {} },
  "entre":   [],
  "despues": { "ms": 2000, "hora": 1798086874, "archivos": {} },
  "historial": [ { "entidad": "_pi", "desde_min": 29957000, "minutos": 11000, "cpu_max": 10.0, "ram_max_kb": 2400000 } ],
  "esperado": {} }
```

**Base.** Con `base`, el caso se aplica encima como un parche: los objetos se mezclan, las listas y los textos se reemplazan, y `null` borra. `descripcion` y `esperado` no se heredan.

**Lecturas.** El agente lee dos veces, `antes` y `despues`, con `ms` como reloj monótono. `comun` vale para las dos; lo que traiga cada lectura se mezcla encima. Si no hay `antes`, `despues` es la primera lectura del agente. Se espera lo que contesta después de la última.

`entre` es una lista de lecturas intermedias, y casi ningún caso la trae. Cada una se mezcla encima de `antes`. En ellas el agente no consulta `systemctl`; en `antes` y `despues`, sí. Los demás archivos, como el inventario, se leen en todas.

- `archivos` va de ruta a contenido. Si el contenido no es texto, el archivo contiene ese JSON. Una carpeta existe si algún archivo está dentro. Un archivo que no aparece no existe.
- `systemctl` va del nombre del servicio a la salida de `systemctl show`. Si una lectura no lo trae, no contestó.
- `discos` es lo que contesta `statvfs` en cada montaje. `libre_kb` sale de `f_bfree`.

**Historial.** Es lo guardado antes de la primera lectura. Cada renglón son `minutos` seguidos desde `desde_min`, con 30 lecturas y 50.0 °C. El promedio de cada minuto es igual a su máximo. `entidades.txt` trae las entidades en ese orden y sin repetir.

**Esperado.** Se compara solo lo que aparece ahí. En los objetos, solo las llaves escritas. Las listas se comparan completas: mismo largo, y cada elemento con esta misma regla. Los números se comparan por su valor, así que `2` y `2.0` son iguales.

## Los demás casos

Cada archivo es un objeto con secciones. Una sección es una lista de `{ "nombre", "entrada", "esperado" }`, y se compara con la misma regla de arriba.

| Archivo | Sección | Entrada → esperado |
|---|---|---|
| `procesos.json` | `lectura` | Archivos de `/proc` en dos lecturas y el dueño de cada cgroup → la lista de `/v1/procesos` |
| | `seleccion` | Procesos ya leídos, con su aumento en `tics` → los PID que se mandan, en orden |
| `historial.json` | `registro` | Un registro ↔ sus 24 bytes en hexadecimal. Se prueba en los dos sentidos |
| | `minuto` | Las lecturas de un minuto → el registro que se guarda |
| | `archivo` | El contenido de `2026-12-24.bin` → su tamaño ya recortado y los minutos de sus registros |
| | `consulta` | Lo guardado y la consulta → el código y la respuesta. `cantidad`, `primero` y `ultimo` describen a `puntos` cuando son muchos |
| `capacidad.json` | `casos` | Memoria e historial, con el formato de `estado/` → el objeto `capacidad` |
| `textos.json` | una por tipo de dato | El dato → cómo lo escribe la ventana |
| `ventana.json` | `casos` | Una secuencia de respuestas → lo que se ve después de cada una, y cuántos segundos espera para volver a pedir |
| | `avisos` | Datos de `/v1/estado` → los avisos de la pantalla principal, sin el icono |
| | `ejemplo` | Una respuesta completa de `/v1/estado`, inventada, con la que las dos ventanas prueban sus pantallas |
| `red.json` | `host` | El `Host` de una petición → el código que contesta `/v1/salud` |

En `ventana.json`, `bien` es una respuesta correcta con esos datos y `falla` es cualquiera de las del contrato. `cpu` es el texto que se ve, o `null` si no se muestra ningún número.
