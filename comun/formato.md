# Formato común

Es el contrato entre los dos agentes, las dos ventanas y el inventario. Si un caso de prueba dice otra cosa, manda este documento.

Dos reglas valen en todo:

- Un dato que no se puede leer va como `null`. Nunca se manda un cero inventado.
- El JSON nunca lleva argumentos de procesos, variables de entorno ni rutas de datos.

## 1. Rutas

Lo primero que se revisa es el `Host`. Sin el puerto ni el punto final, y sin distinguir mayúsculas, debe ser una IP, un nombre sin puntos o uno que termine en `.ts.net`, los de Tailscale. Con cualquier otro se responde 403. Así, una página web que apunte su dominio a la Pi no puede leer los datos desde el navegador de alguien que sí está en la red.

Solo se acepta `GET`. Una ruta que no está aquí responde 404 con cualquier método; una que sí está, con otro método, responde 405.

| Ruta | Respuesta |
|---|---|
| `/v1/estado` | Todo lo de la pantalla principal |
| `/v1/procesos` | Los procesos que más consumen |
| `/v1/historial?entidad=<id>&desde=<unix>&hasta=<unix>` | Promedios y máximos guardados |
| `/v1/salud` | El texto `ok` |

El JSON va en UTF-8 con `Content-Type: application/json`. El agente lee la Pi cada 2 segundos y `/v1/estado` contesta con la última lectura.

### `/v1/estado`

```json
{
  "v": 1,
  "hora": 1798086874,
  "agente": { "lenguaje": "go", "version": "0.1.0" },
  "equipo": { "nombre": "raspberry", "modelo": "Raspberry Pi 5", "encendido_s": 52140, "nucleos": 4 },
  "cpu": { "pct": 2.1, "nucleos_pct": [1.9, 2.4, 2.0, 2.1], "mhz": 1500, "carga": [0.21, 0.14, 0.12] },
  "ram": { "total_kb": 8255696, "usada_kb": 1332208, "disponible_kb": 6923488, "swap_usada_kb": 0 },
  "temperatura": { "cpu_c": 52.3, "nvme_c": 49.8 },
  "ventilador_rpm": 2266,
  "voltaje_bajo": false,
  "discos": [{ "montaje": "/", "total_kb": 246415360, "usado_kb": 72351744 }],
  "disco_bps": { "lee": 0, "escribe": 12288 },
  "red_bps": { "recibe": 2048, "envia": 5120 },
  "capacidad": {
    "reserva_kb": 1651139, "libre_ahora_kb": 5272349,
    "pico_kb": 2500000, "tipico_kb": 205000, "caben": 20, "limita": "ram", "dias_medidos": 7
  },
  "inventario_s": 4,
  "sistema": {
    "cpu_pct": 0.4, "ram_kb": 830000,
    "partes": [
      { "nombre": "docker.service", "tipo": "usuario", "estado": "activo", "cpu_pct": 0.1, "ram_kb": 90000 }
    ]
  },
  "proyectos": [
    {
      "id": "cursos-aula", "nombre": "cursos", "orden": 1, "estado": "activo",
      "cpu_pct": 0.1, "ram_kb": 105472, "cache_kb": 80896, "limite_kb": 6291456,
      "partes": [
        { "nombre": "cursos-aula.service", "tipo": "systemd", "estado": "activo", "cpu_pct": 0.1, "ram_kb": 75776 }
      ]
    }
  ]
}
```

El ejemplo muestra una sola parte de un solo proyecto.

- `hora` es la de la lectura, en segundos unix. `inventario_s` son los segundos entre la hora del último inventario leído y `hora`, sin bajar de cero; `null` si nunca se ha leído uno.
- `proyectos` va ordenado por `id` y las `partes` por `nombre`, comparando byte por byte. Ordenar por consumo le toca a la ventana.
- `orden` es un número fijo por proyecto. Con él, cada uno conserva su color.
- `tipo` es `systemd`, `usuario` o `docker`. `estado` es `activo`, `apagado`, `incompleto` o `falla`; una parte nunca está `incompleto`.

### `/v1/procesos`

```json
{ "v": 1, "hora": 1798086874, "procesos": [ { "pid": 812, "nombre": "caddy", "proyecto": "cursos-aula", "cpu_pct": 0.1, "ram_kb": 20480 } ] }
```

Van los 25 con más CPU y los 25 con más RAM, sin repetir. Los empates se resuelven por PID, de menor a mayor. La lista sale ordenada por RAM, de mayor a menor, y luego por PID.

- `nombre` es el nombre corto de `/proc/<pid>/stat`: lo que hay entre el primer `(` y el último `)`. Los demás campos se cuentan después de ese último `)`. El kernel lo corta a 15 bytes y puede partir una letra; cada byte que no sea UTF-8 válido se cambia por `U+FFFD`.
- La RAM es `RssAnon + RssShmem` de `/proc/<pid>/status`. Un proceso del kernel no trae esos campos y va con 0.
- La CPU sale del aumento de los campos 14 y 15 (`utime` y `stime`), en tics de 10 ms. Un proceso nuevo, o un PID reutilizado (cambió el campo 22), cuenta desde cero.
- El `proyecto` es el dueño del cgroup de `/proc/<pid>/cgroup`, o del que lo contiene; `null` si no es de ninguno.
- Un proceso que desaparece durante la lectura se omite.
- La CPU se compara con la petición anterior. Si esa tiene más de 10 segundos o no existe, va como `null` en todos y solo salen los 25 con más RAM. Si tiene menos de 1 segundo, se contesta lo mismo que entonces y esa sigue siendo la anterior.

### `/v1/historial`

```json
{ "v": 1, "entidad": "_pi", "desde": 1798000440, "hasta": 1798086840, "paso_min": 2,
  "puntos": [ [1798000440, 2.1, 9.4, 1332208, 1401200, 52.3] ] }
```

Un punto es: hora en que empieza el grupo, CPU promedio y máxima, RAM promedio y máxima, y temperatura máxima. Las reglas están en la sección 7.

## 2. Cálculos

Todo se calcula con enteros, para que los dos lenguajes den el mismo resultado. La división es entera.

| Dato | Regla |
|---|---|
| Porcentaje de `a` entre `b` | En centésimas: `(20000·a + b) / (2·b)`, sin pasar de 10000. Se manda entre 100, así que lleva 2 decimales como máximo |
| CPU de la Pi | De `/proc/stat`, los primeros 8 campos de la línea `cpu`. Ocupado = total − `idle` − `iowait`. Igual por núcleo, donde 100 % es ese núcleo completo |
| CPU de una parte | `a` = aumento de `usage_usec` en `cpu.stat`; `b` = microsegundos entre lecturas × núcleos |
| CPU de un proceso | `a` = aumento en tics × 10; `b` = milisegundos entre lecturas × núcleos |
| Contador que bajó, o que no existía en la lectura anterior | El aumento es el valor nuevo completo, porque empezó desde cero |
| Servicio que arrancó entre dos consultas | El aumento también es el valor completo, pero `b` se cuenta desde la última consulta en que no corría. Ver «Servicios que arrancan y terminan» |
| Contador que sí existía pero no se pudo leer antes | `null` |
| Primera lectura del agente | Todo porcentaje y toda velocidad van como `null`, menos la CPU de una parte sin cgroup, que va en 0 |
| Bytes a kB | Entre 1024, parte por parte. Después se suman los kB |
| `cache_kb` de una parte | `active_file + inactive_file + slab_reclaimable`, de `memory.stat` |
| RAM de una parte | `anon + file + kernel + sock`, de `memory.stat`, menos esa caché, en bytes, sin bajar de cero. Luego se pasa a kB. Si falta alguno de los cuatro, `null`. No se usa `memory.current`: incluye hasta 1 MB por núcleo que el kernel aparta por adelantado, y en un servicio chico es más de 10 % |
| CPU, RAM y caché de un proyecto | La suma de sus partes, y la CPU sin pasar de 100. Si falta un dato de una parte que corre, la suma de ese dato es `null`; las otras dos no cambian |
| Parte sin cgroup | CPU, RAM y caché en 0, porque de verdad no consume. Manda la carpeta del cgroup y no lo que diga la última consulta: si la carpeta no existe, es 0; si existe y no se puede leer, `null` |
| `limite_kb` | El mayor `memory.max` de sus partes; `null` si ninguna tiene límite |
| `sistema` | La CPU y la `usada_kb` de la Pi menos la suma de los proyectos que sí tienen dato, sin bajar de cero |
| `usada_kb` | `MemTotal − MemAvailable` |
| Temperatura | En décimas: `(miligrados + 50) / 100` |
| Velocidad de disco y red | `aumento × 1000 / ms`, en bytes por segundo. El aumento se saca por cada disco o interfaz y después se suman; el que ya no está cuenta 0. Un sector son 512 bytes |

El tiempo entre lecturas se mide con el reloj monótono. Si el total de `/proc/stat` no subió, el porcentaje es `null`.

### Servicios que arrancan y terminan

El agente lee los contadores cada 2 segundos, pero se entera cada 10 de qué servicios hay. Un respaldo puede llevar hasta 10 segundos corriendo cuando aparece, así que repartir su consumo entre solo 2 daría un salto falso.

Según una consulta, un servicio corre si su `ControlGroup` no viene vacío. La primera vez que una consulta dice que corre, `b` se cuenta desde la última consulta en que no corría o no existía:

- **Servicio del sistema:** el tiempo desde esa consulta a `systemctl`, con el reloj monótono.
- **Servicio del usuario:** la `hora` de esta lectura menos la `hora` del último inventario en que no corría.

Nunca se cuenta menos que el tiempo entre las dos lecturas. A los contenedores no les hace falta: su cgroup se ve en cada lectura.

Al terminar pasa lo contrario: la carpeta del cgroup desaparece antes de la siguiente consulta. Desde esa lectura su consumo es 0.

## 3. Fuentes

| Dato | Fuente |
|---|---|
| `nombre` | `/proc/sys/kernel/hostname` |
| `modelo` | `/proc/device-tree/model`, hasta antes de « Model» y sin el byte nulo final |
| `encendido_s`, `carga` | `/proc/uptime` sin decimales; los tres primeros números de `/proc/loadavg` |
| `nucleos` | Cuántas líneas `cpu<N>` trae `/proc/stat` |
| `mhz` | `/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq` entre 1000 |
| `ram` | `/proc/meminfo`. `swap_usada_kb` = `SwapTotal − SwapFree` |
| Sensores | `/sys/class/hwmon/*/name`, buscando por nombre: `cpu_thermal` y `nvme` (`temp1_input`), `pwmfan` (`fan1_input`) y `rpi_volt` (`in0_lcrit_alarm`, donde 1 es voltaje bajo) |
| Red | La suma de `/sys/class/net/<x>/statistics/rx_bytes` y `tx_bytes`, solo de las interfaces que tienen `/sys/class/net/<x>/device`. Así no se cuenta dos veces lo que pasa por Tailscale |
| Actividad de disco | `/proc/diskstats`, campos 6 y 10, de los discos completos: los que están en `/sys/block` y no empiezan con `loop`, `ram` ni `zram` |
| `discos` | `/proc/self/mounts`: origen en `/dev/`, sin los montajes de `/boot`, y solo el primer montaje de cada dispositivo. De `statvfs`: total = `f_blocks × f_frsize`, libre = `f_bfree × f_frsize` y usado = total − libre |
| Contenedores corriendo | `/sys/fs/cgroup/user.slice/user-*.slice/user@*.service/user.slice/docker-<id>.scope` |
| Servicios del sistema | Los `*.service` de `/etc/systemd/system`, sin plantillas `@.service`, consultados cada 10 segundos con `systemctl show -p Id,LoadState,FragmentPath,Type,ActiveState,SubState,UnitFileState,Result,ControlGroup` |
| Contenedores y servicios del usuario | El inventario de la sección 5 |

Si `systemctl` no contesta, se conserva la última respuesta. La salida de `systemctl show` se lee por nombre de campo, porque systemd no respeta el orden pedido. Un servicio del sistema solo cuenta si tiene `LoadState=loaded` y su `FragmentPath` empieza con `/etc/systemd/system/`. Eso deja fuera los enmascarados y los enlaces a servicios del sistema operativo. Un enlace a otro servicio de la misma carpeta contesta con el `Id` del original, así que cada `Id` se cuenta una sola vez.

El consumo de un servicio se lee en `/sys/fs/cgroup` más su `ControlGroup`.

## 4. Proyectos y estados

### A qué proyecto pertenece una parte

1. Se toma el nombre del servicio sin `.service`, o el `grupo` del contenedor. Si no tiene grupo, su nombre. Cada carácter de control (`U+0000` a `U+001F` y `U+007F`) se cambia por un guion: el `grupo` sale de una etiqueta que puede traer cualquier cosa, y un salto de línea echaría a perder `entidades.txt`.
2. `docker.service`, todo servicio que empiece con `pi-dashboard` y todo contenedor sin grupo ni política de reinicio van en `sistema`. Ese contenedor es de paso, como los que crea un respaldo con `docker run`: si fuera un proyecto, cada uno dejaría una fila apagada durante 30 días.
3. Se quitan los sufijos conocidos mientras los haya, sin dejar el nombre vacío: `-tunel`, `-caddy`, `-https`, `-respaldo`, `-restauracion`, `-copia`, `-v2` y los que agregue la configuración. Lo que queda es el `id`.
4. Se aplica `juntar` una sola vez. Si el `id` queda en `_pi`, que es el total de la Pi, se cambia por `pi`. Después se aplica `ocultar`. Las partes de un proyecto oculto van en `sistema`.
5. `nombre` es el de la configuración, o el `id` si no hay.

### Estado de una parte

| Parte | Activo | Con falla | Permanente |
|---|---|---|---|
| systemd | `ActiveState` es `active`, `reloading`, `activating` o `deactivating` | `ActiveState=failed`, o `SubState` empieza con `auto-restart` | `UnitFileState` es `enabled` o `enabled-runtime` |
| Contenedor | `running` | Cualquiera de las cinco de abajo | Tiene política de reinicio: ni `no` ni vacía |

Un contenedor está con falla si:

- está en `restarting`;
- está en `running` y su salud es `unhealthy`;
- no corre y lo mató la falta de memoria (`sin_memoria`);
- su número de `reinicios` subió hace menos de 10 minutos, según lo que ha visto el agente;
- no tiene política de reinicio y terminó con una salida distinta de 0, 130, 137 y 143.

Lo demás es `apagado`. «Con falla» gana sobre «activo».

Un contenedor en pausa sale `apagado`, pero su memoria sí se cuenta, porque la sigue ocupando.

### Estado de un proyecto

La primera regla que se cumpla:

1. Una parte con falla: `falla`.
2. Hay partes permanentes. Todas activas: `activo`. Algunas: `incompleto`. Ninguna: `apagado`.
3. No hay permanentes: `activo` si alguna parte está activa; si no, `apagado`.

### Contenedores sin nombre

Un contenedor con cgroup cuyo ID no está en la lista va en uno de dos lugares:

- **En `sistema`**, si el último inventario tiene 60 segundos o menos y su lista de contenedores no es `null`. Su aviso viene en camino.
- **En el proyecto `sin-identificar`**, en los demás casos. Su nombre es «sin identificar», su `orden` es `null` y no se guarda en el historial.

En los dos, la parte se llama como los 12 primeros caracteres del ID y está `activo`.

### Proyectos sin partes

Un proyecto que ya no tiene partes sale `apagado`, con `partes` vacía y consumo en 0, mientras tenga algún registro de los últimos 30 días.

- Solo se lista si el agente ya conoce las dos listas del inventario y `systemctl` ya contestó alguna vez. Sin eso no se sabe si está apagado.
- Antes se le aplican los sufijos, `juntar` y `ocultar` a su nombre guardado. Si cambia o queda oculto, no se lista: ya está en otra fila.

## 5. Inventario

`/run/pi-dashboard/inventario.json`:

```json
{"v":1,"hora":1798086874,
"contenedores":[
{"id":"<64 hex>","nombre":"sitio-pruebas-base-1","grupo":"sitio-pruebas","estado":"running","salud":"healthy","reinicios":0,"sin_memoria":false,"salida":0,"politica":"unless-stopped"}
],
"servicios":[
{"id":"media-player.service","tipo":"simple","activo":"active","sub":"running","habilitado":"enabled","resultado":"success","cgroup":"/user.slice/user-1000.slice/user@1000.service/app.slice/media-player.service"}
]}
```

- `contenedores` es `null` si Docker no contestó, y `[]` si contestó que no hay ninguno. `servicios` es `null` si systemd no contestó.
- `grupo` y `salud` pueden ser `null`.
- `activo`, `sub`, `habilitado`, `resultado` y `cgroup` son `ActiveState`, `SubState`, `UnitFileState`, `Result` y `ControlGroup`.
- `hora` se renueva cada 10 segundos aunque nada cambie. Es la señal de que el inventario sigue vivo.

Si el archivo falta, está dañado o trae otra `v`, el agente sigue con el último que leyó bien, e `inventario_s` crece.

Si una de las dos listas llega en `null`, el agente conserva la última que no lo era. Así, que Docker tarde una vez en contestar no cambia la lista de proyectos.

## 6. Configuración

`/etc/pi-dashboard/proyectos.json`, opcional. El agente la relee cuando cambia. Si está dañada, sigue con la última que leyó bien.

```json
{"nombres":{"revistas-hd":"revistas","cursos-aula":"cursos","sitio-pruebas":"sitio-apps"},"juntar":{},"ocultar":[],"sufijos":[]}
```

`juntar` va de un `id` al `id` donde se suma. Todas las llaves son opcionales.

## 7. Historial

Una carpeta con dos clases de archivo:

- `entidades.txt`, con un nombre por línea. La línea 0 es `_pi`. Un proyecto se agrega al final en cuanto aparece por primera vez, y si llegan varios juntos, por orden alfabético. Las líneas nunca se borran ni se mueven. El `orden` de un proyecto es su número de línea.
- `AAAA-MM-DD.bin`, uno por día en UTC, con un registro por minuto y entidad. Se guardan `_pi` y cada proyecto que tenga al menos una parte, aunque esté apagado.

Cada registro mide 24 bytes, little-endian:

| Byte | Tipo | Campo | Sin dato |
|---|---|---|---|
| 0 | u32 | minuto (unix / 60) | |
| 4 | u16 | entidad (su línea en `entidades.txt`) | |
| 6 | u16 | temperatura máxima de la CPU, en décimas; igual en todas las entidades del minuto | `FFFF` |
| 8, 10 | u16 | CPU promedio y máxima, en centésimas | `FFFF` |
| 12, 16 | u32 | RAM promedio y máxima, en kB | `FFFFFFFF` |
| 20 | u16 | lecturas del minuto | |
| 22 | u16 | reservado, 0 | |

El promedio de un minuto usa solo las lecturas que sí tienen el dato. Los promedios se redondean a la mitad hacia arriba: `(2·suma + n) / (2·n)`.

Se escribe cada 5 minutos y al detenerse. Al abrir un archivo cuyo tamaño no es múltiplo de 24, se recorta al múltiplo anterior.

Un registro cuyo minuto no es del día de su archivo está dañado y se ignora al leer. El archivo no se cambia.

Se borran los archivos de más de 30 días, contados desde el minuto más antiguo entre los últimos 60 que anotó `_pi` desde que arrancó el agente. Mientras no junte 60, no se borra nada. Así, un reloj que se adelanta un rato, o que está mal al arrancar, no borra el historial.

### Consulta

- `desde` se baja al minuto y `hasta` se sube al minuto. El rango incluye `desde` y no incluye `hasta`. La respuesta trae los valores ya ajustados.
- Un rango de más de 30 días se recorta moviendo `desde`.
- `paso_min` = minutos del rango / 720, hacia arriba. Los grupos se cuentan a partir de `desde`.
- En cada grupo, el promedio se pondera por `lecturas` y se redondea a la mitad hacia arriba. Un grupo sin registros se omite.
- Los minutos completos que aún no se escriben al disco también cuentan.
- Si falta un dato, una fecha no es un número o `desde` no es menor que `hasta`, antes de ajustarlos: 400. Si todo eso está bien pero la entidad no está en `entidades.txt`: 404.

## 8. Capacidad

`reserva_kb` = total × 20 / 100. `libre_ahora_kb` = disponible − reserva, sin bajar de cero.

Lo demás sale del historial de los últimos 7 días, contando los minutos que aún no se escriben al disco. Se vuelve a calcular una vez por minuto:

- **`pico_kb`** es la RAM máxima de `_pi`; `null` si no hay registros. En CPU se usa el percentil 95 de sus máximos por minuto: ya ordenados, el lugar `(95·n + 99) / 100` contando desde 1.
- **`tipico_kb`** es el promedio del pico de cada entidad, sin contar `_pi`, cuya RAM máxima pasó de 51200 kB. En CPU, el promedio de los percentiles 95 de esas mismas. Los dos se redondean a la mitad hacia arriba.
- **`caben`** es el menor de los dos cálculos, hacia abajo y sin bajar de cero: en RAM, `(total − reserva − pico) / tipico`; en CPU, `(7000 − p95) / tipico`, en centésimas. `limita` dice cuál fue, `ram` o `cpu`; en empate, `ram`. Si el típico de CPU es 0, limita la RAM.
- **`dias_medidos`** = minutos desde el primer registro de `_pi` / 1440, hacia abajo, máximo 7.

Con 0 días o sin ningún proyecto típico, `tipico_kb`, `caben` y `limita` son `null`.

## 9. Cómo se escribe cada dato en la ventana

Todo se redondea a la mitad hacia arriba, con enteros. Un dato `null` siempre se ve «—».

| Dato | Regla |
|---|---|
| Porcentaje | Un decimal: «2.1 %». Entre 0 y 0.1, sin incluirlos, «<0.1 %» |
| kB | Menos de 512 y más de 0, «<1 MB». Hasta 1023 MB redondeados, «190 MB». De ahí en adelante, «5.0 GB» |
| Temperatura | Sin decimales: «52 °C» |
| Bytes por segundo | Hasta 1023, «512 B/s». Después «12.0 KB/s», y «5.0 MB/s» cuando los KB redondeados llegan a 1024.0 |
| Tiempo encendida | «29 min», «14 h 29 min» o «1 d 1 h», sin redondear |
| `caben` | «Caben unos 20 proyectos más, según los picos de 7 días», «Cabe 1 proyecto más, …» o «No cabe otro proyecto, …». Con 1 en `dias_medidos`, «de 1 día». Con `null`, «Todavía no hay datos para calcular cuántos proyectos caben» |

## 10. Conexión de la ventana

- Pide `/v1/estado` cada 2 segundos y espera 5 como máximo. Cuenta como falla no recibir respuesta, un código distinto de 200, un JSON dañado o una `v` distinta de 1.
- Antes de la primera respuesta dice «Conectando…» y no muestra números.
- Con 3 fallas seguidas dice «Sin conexión», atenúa los últimos datos, si los hay, y pide cada 5 segundos. Con la primera respuesta buena vuelve a «En línea».
- Sin conexión, el texto lleva la edad de los datos: «Sin conexión · datos de hace 2 min».

### Avisos

Van arriba de todo, uno por renglón, en este orden y con «⚠ » antes del texto:

| Cuándo | Texto |
|---|---|
| `voltaje_bajo` | «Voltaje bajo: revisa la fuente de la Pi» |
| `cpu_c` pasa de 80 | «La CPU está a 82 °C» |
| `disponible_kb × 100` es menor que `total_kb × 20` | «Queda menos del 20 % de la RAM» |
| `inventario_s` es `null` o pasa de 60 | «La lista de proyectos puede estar desactualizada» |

Un dato `null` no avisa nada, salvo `inventario_s`. En el detalle de un proyecto, si `limite_kb` es mayor que `libre_ahora_kb`: «Su límite de memoria es 6.0 GB, más que la RAM libre».
