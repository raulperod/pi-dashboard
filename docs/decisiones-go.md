# Decisiones de la versión de Go

Lo que se decidió durante la construcción sin que estuviera en el diseño inicial, con lo que cuesta si resulta mal. La versión de Blood sigue las mismas, salvo lo que dice [su propio documento](decisiones-blood.md).

## Mediciones

- **RAM de una parte:** sale de `memory.stat` (anon + file + kernel + sock − caché) y no de `memory.current`, que incluye hasta 1 MB por núcleo que el kernel aparta. Si está mal, un servicio podría salir hasta 4 MB abajo.
- **Contenedor suelto y sin política de reinicio:** va en «Sistema y otros». Si está mal, uno que sí importe se ve ahí hasta que tenga política de reinicio.
- **Servicio que aparece después de la primera lectura:** su CPU sale «—» una vez, unos 2 segundos.
- **Proyecto con contenedores en pausa:** sale «apagado», sin su RAM en la fila. La barra sí la cuenta.
- **`proyectos.json`:** si se borra, desaparecen los nombres cortos; si está dañado, sigue el último que se leyó.

## Historial

- **`entidades.txt` ilegible:** el historial trabaja solo en memoria hasta el siguiente arranque. Se pierde el de esa corrida, pero no se mezclan proyectos.
- **Días viejos:** se borran solo cuando la fecha se sostuvo una hora. Un registro que no es del día de su archivo se ignora.
- **Apagón:** puede perder casi 6 minutos.
- **Huecos de hasta 3 pasos:** se unen con línea. En 30 días son 3 horas.

## Ventana

- **«Sistema y otros»:** se abre para ver sus partes, pero no tiene detalle, porque el agente no guarda su historial.
- **Uso de los 4 núcleos cerca de 100 %:** se corta con «…» si la ventana mide entre 640 y 700 puntos de ancho.

## Red e instalación

- **Conexiones:** otro equipo de la red Tailscale podría ocupar las 16. No lleva contraseña porque está pensado para una red propia.
- **IP de Tailscale:** se fija al instalar. Si cambia, hay que reinstalar.
- **Desinstalar:** borra `proyectos.json` aunque se haya editado.

## Detalles menores sin corregir

- Si en la dirección contesta un programa que no es web, el mensaje dice «la Pi no contesta»; si es otra web, solo da el código.
- Si la configuración no se puede guardar, el aviso solo se ve al regresar a Ajustes.
- Si la lectura del agente se atorara, la ventana seguiría diciendo «En línea», porque no revisa que la hora avance.

## Logo

Las dos versiones usan el mismo dibujo, en blanco sobre el color de su lenguaje: el azul de go.dev (`#007D9C`) y el rojo de blood-lang.org (`#DC1F3A`). Todo está en `comun/icono/`. `hacer.py` los saca de la imagen original (`original.webp`). Con menos de 40 pixeles quita la lista y deja solo el pulso, porque se empastaba. `poner.ps1` mete en cada programa el suyo al compilar.
