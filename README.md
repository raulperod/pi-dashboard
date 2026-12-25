<p align="center">
  <img src="docs/img/logo-go.png" width="112" alt="Logo de la versión de Go: una frambuesa con una lista y un pulso, en blanco sobre azul">
  &nbsp;&nbsp;
  <img src="docs/img/logo-blood.png" width="112" alt="Logo de la versión de Blood: el mismo dibujo sobre rojo">
</p>

# Pi Dashboard

[![Licencia: MIT](https://img.shields.io/badge/licencia-MIT-blue.svg)](LICENSE)

Un administrador de tareas para tu Raspberry Pi 5, en una ventana de Windows. Muestra el CPU, la
RAM y la temperatura, cuánto consume **cada proyecto** que tienes publicado y cuántos proyectos
más le caben.

Está hecho dos veces, completo: una versión en **Go** y otra en **[Blood](https://blood-lang.org)**.
Las dos hacen lo mismo y se pueden comparar.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/ventana-oscura.png">
  <img src="docs/img/ventana-clara.png" alt="Pantalla principal: RAM libre, barra de consumo y lista de proyectos con su CPU y su RAM">
</picture>

<sub>Los datos de las capturas son inventados.</sub>

## Qué hace

- **Agrupa por proyecto.** Junta los servicios de systemd y los contenedores de Docker que son de
  la misma aplicación, y suma su CPU y su RAM.
- **Encuentra solo los proyectos nuevos.** Publicas algo y aparece en la lista, sin editar archivos.
- **Dice cuántos más caben,** con los picos de los últimos 7 días y no solo con lo que pasa ahora.
- **Guarda historial.** Hay gráficas de 60 segundos, 1 hora, 24 horas, 7 y 30 días.
- **Avisa** si baja el voltaje, si la CPU se calienta, si queda poca RAM o si algo está caído.
- **Solo mira.** No reinicia, no detiene y no cambia nada en la Pi.

## Cómo funciona

Son tres piezas. En la Pi corren un **inventario** y un **agente**; en la PC, la **ventana**.

```mermaid
flowchart TB
    subgraph pi["Raspberry Pi 5"]
        docker["Docker<br/>y servicios"]
        kernel["/proc, /sys,<br/>cgroups<br/>y systemd"]
        inventario["Inventario<br/>(bash)"]
        agente["Agente<br/>(Go o Blood)"]
        historial[("Historial<br/>de 30 días")]
    end
    ventana["Ventana en<br/>Windows"]

    docker -->|"qué hay publicado"| inventario
    inventario -->|"inventario.json"| agente
    kernel -->|"consumo y estado"| agente
    agente <--> historial
    agente ==>|"JSON cada 2 s, por Tailscale"| ventana
```

| Pieza | Qué hace | Con qué permisos |
|---|---|---|
| **Inventario** | Le pregunta a Docker qué contenedores hay y a qué proyecto pertenecen, y escribe la lista en un archivo | Los del usuario dueño de Docker |
| **Agente** | Lee el consumo del kernel, lo reparte entre los proyectos, guarda el historial y contesta por HTTP | Un usuario propio, sin privilegios |
| **Ventana** | Pide los datos y los dibuja | Los de cualquier programa |

El inventario va aparte para que el agente, que es el que escucha en la red, nunca tenga acceso a Docker.

### Qué pasa en cada momento

```mermaid
sequenceDiagram
    participant D as Docker
    participant I as Inventario
    participant A as Agente
    participant V as Ventana

    Note over D,I: Cuando publicas, paras o borras algo
    D->>I: Evento de un contenedor
    I->>A: Actualiza inventario.json

    loop Cada 2 segundos
        A->>A: Lee /proc, /sys y cgroups
        A->>A: Suma el consumo de cada proyecto
        V->>A: GET /v1/estado
        A-->>V: Última lectura, en JSON
    end

    loop Cada minuto
        A->>A: Resume promedios y picos
        A->>A: Calcula cuántos proyectos caben
    end

    Note over V,A: Al abrir el detalle de un proyecto
    V->>A: GET /v1/historial
    A-->>V: Puntos de la gráfica
```

Si la Pi deja de contestar, la ventana dice «Sin conexión», conserva los últimos datos atenuados y
sigue intentando. Las reglas exactas están en [comun/formato.md](comun/formato.md), el contrato que
siguen las dos versiones.

<details>
<summary>Ver el detalle de la Pi, con sus gráficas</summary>

![Detalle con las gráficas de CPU, RAM y temperatura](docs/img/detalle.png)

</details>

### Cómo sabe qué es de cada proyecto

Toma el nombre del servicio, o el del proyecto de Docker Compose, y le quita finales comunes como
`-tunel`, `-caddy`, `-https`, `-respaldo` o `-v2`. Así, `tienda.service`, `tienda-tunel.service` y
los contenedores del proyecto `tienda` salen en una sola fila. Lo que no es de ningún proyecto va en
«Sistema y otros».

Si algo no queda como quieres, se ajusta en `/etc/pi-dashboard/proyectos.json`, en la Pi:

```json
{
  "nombres": { "tienda-web": "tienda" },
  "juntar":  { "tienda-api": "tienda-web" },
  "ocultar": ["prueba-vieja"],
  "sufijos": ["-worker"]
}
```

El agente lo vuelve a leer cuando cambia; no hay que reiniciarlo.

## Blood contra Go

Los dos agentes corrieron una hora al mismo tiempo en la misma Pi:

| Agente | Blood | Go |
|---|---|---|
| CPU, del total de la Pi | 0.16 % | 0.19 % |
| CPU solo del agente, sin los `systemctl` | 0.034 % | 0.068 % |
| Memoria propia | 0.6 MB | 7.8 MB |
| Respuesta de `/v1/estado` | 0.12 ms | 0.23 ms |
| Tamaño del programa | 1.2 MB | 6.7 MB |
| Errores en 1,801 peticiones | 0 | 0 |

Los datos que dan son los mismos: el CPU de cada proyecto varió a lo más 0.004 puntos y la RAM,
0.04 %. Blood gasta menos, pero en una Pi de 8 GB no se nota. Go lleva la ventaja en madurez.
Las mediciones completas están en [docs/comparacion.md](docs/comparacion.md).

## Instalar

### Qué necesitas

- **Raspberry Pi 5** con Linux de 64 bits (`aarch64`), systemd y cgroups v2 con el control de
  memoria activo. Solo se ha probado en Debian 13.
- **Docker sin root**, si quieres ver contenedores. El que corre como root no está soportado: el
  inventario busca el del usuario.
- **[Tailscale](https://tailscale.com)** en la Pi y en la PC. El agente solo escucha ahí.
- **Windows 11** en la PC.

No hay programas ya compilados: se compilan en la PC. En la Pi no se compila nada.

### Versión de Go

Con [Go](https://go.dev/dl/) 1.27.5 o más nuevo, en PowerShell:

```powershell
git clone https://github.com/raulperod/pi-dashboard.git
cd pi-dashboard
powershell -ExecutionPolicy Bypass -File go\compilar.ps1
```

Eso deja `PiDashboard-Go.exe` en `go\salida\` y lo que va a la Pi en `go\salida\instalar\`. Cópialo e
instálalo, con tu usuario y el nombre de tu Pi:

```powershell
scp -r go\salida\instalar usuario@raspberry:pi-dashboard-instalar
ssh -t usuario@raspberry "sudo bash pi-dashboard-instalar/instalar.sh go"
```

Al terminar, el instalador muestra la dirección que hay que escribir en la ventana. Si no conecta,
revisa que las reglas de acceso de Tailscale permitan el puerto **8140**.

### Versión de Blood

Necesita más cosas, porque el lenguaje va en la versión 0.0.21:

- Blood 0.0.21 en `%USERPROFILE%\.blood\0.0.21`, LLVM y las herramientas de C++ de Visual Studio,
  para la ventana.
- Docker en la PC, para compilar el agente. La imagen se arma una vez con el
  [Dockerfile](blood/Dockerfile), desde la carpeta donde esté `blood-0.0.21-linux-x86_64.tar.gz`:

```bash
docker build -t blood-arm64:0.0.21 -f blood/Dockerfile <esa carpeta>
```

Primero se compila la ventana, porque descarga los paquetes que también usa el agente:

```powershell
powershell -ExecutionPolicy Bypass -File blood\ventana\compilar.ps1
```

```bash
sh blood/compilar-agente.sh
```

Lo de la Pi queda en `blood/salida/instalar/` y se instala igual, con `instalar.sh blood`. Usa el
puerto **8141**, así que puede estar junto a la de Go.

### Actualizar o quitar

Para actualizar, copia la carpeta de nuevo y vuelve a correr `instalar.sh`; conserva el historial y la
configuración. Para quitarlo:

```bash
sudo bash desinstalar.sh go                      # conserva el historial
sudo bash desinstalar.sh go --borrar-historial
```

## Seguridad

- **No tiene contraseña.** El agente solo escucha en la dirección de Tailscale: no contesta en la red
  local ni en internet. Quien pueda llegar a ese puerto en tu red de Tailscale puede ver los datos, así
  que limítalo con sus reglas de acceso.
- **No le contesta a páginas web.** Solo responde si lo llaman por su IP, por un nombre corto como
  `raspberry` o por uno de Tailscale (`.ts.net`). Con un dominio propio contesta 403.
- **Solo acepta lecturas.** No hay ninguna ruta que cambie algo.
- **No manda datos delicados.** Nunca incluye argumentos de procesos, variables de entorno ni rutas de
  tus archivos. Sí manda los nombres de tus servicios, contenedores y procesos, y dónde está montado
  cada disco.
- **Corre encerrado.** El servicio usa un usuario sin privilegios, con 64 MB de RAM y 20 % de un núcleo
  como máximo, y solo puede escribir en su historial.

## Pruebas

Las dos versiones leen los mismos casos de [comun/casos/](comun/casos/LEEME.md) y tienen que dar el
mismo JSON.

```bash
cd go && go test ./...
cd blood && blood test
python comun/casos/verificar.py

# El inventario y el instalador, en un contenedor desechable
docker run --rm -v "$PWD/comun:/comun:ro" blood-arm64:0.0.21 bash /comun/inventario/probar.sh
docker run --rm -v "$PWD/comun:/comun:ro" blood-arm64:0.0.21 bash /comun/instalacion/probar.sh
```

## Qué hay en cada carpeta

| Carpeta | Contenido |
|---|---|
| [`comun/`](comun) | El formato de los datos, los casos de prueba, el inventario, el instalador y el logo |
| [`go/`](go) | Agente y ventana en Go, con [Gio](https://gioui.org) |
| [`blood/`](blood) | Agente y ventana en Blood |
| [`docs/`](docs) | La [comparación](docs/comparacion.md) y las decisiones de [Go](docs/decisiones-go.md) y de [Blood](docs/decisiones-blood.md) |

## Licencia

[MIT](LICENSE).

Es un proyecto personal. No es oficial ni tiene relación con Raspberry Pi Ltd. Raspberry Pi is a
trademark of Raspberry Pi Ltd.
