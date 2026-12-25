# Blood y Go: comparación

**24 de diciembre de 2026, de 15:23 a 16:23.** Los dos agentes corrieron instalados en la Raspberry Pi al mismo tiempo. La PC le pidió el estado a cada uno cada 2 segundos, por Tailscale. Durante 10 minutos también hubo una ventana conectada a cada agente.

El agente de Blood tuvo un poco más de trabajo: otra ventana estuvo conectada a él toda la hora.

## ¿Dicen lo mismo?

Sí. El límite era de 1 punto de CPU y 5 % de RAM por proyecto.

| | Mayor diferencia entre los dos |
|---|---|
| CPU de cada proyecto, promedio de la hora | 0.004 puntos |
| RAM de cada proyecto, promedio de la hora | 0.04 % |
| RAM de un proyecto en un mismo segundo | 4.6 %, mientras se publicaba de nuevo |
| CPU y RAM de toda la Pi | 0.004 puntos y 0.05 % |
| Estado de los proyectos en un mismo segundo | Siempre el mismo |
| Historial guardado | Los mismos 56 minutos en los dos; a lo más 0.004 puntos y 0.02 % de diferencia en los promedios |

Poco antes de terminar se publicó de nuevo un proyecto y Docker reemplazó dos contenedores. Los dos agentes lo siguieron sin perder datos.

## Agente

| | Blood | Go |
|---|---|---|
| CPU, del total de la Pi, con los `systemctl` que ejecuta | 0.156 % | 0.192 % |
| CPU solo del agente | 0.034 % | 0.068 % |
| Memoria propia | 0.6 MB | 7.8 MB |
| Pico de memoria, con `systemctl` | 8.0 MB | 16.4 MB |
| Respuesta de `/v1/estado`, medida en la Pi | 0.12 ms | 0.23 ms |
| La más lenta de 400 | 136 ms | 66 ms |
| Respuesta de `/v1/procesos` | 7 a 11 ms | 14 a 21 ms |
| Peticiones con error, de 1,801 | 0 | 0 |
| Tamaño del programa | 1.2 MB | 6.7 MB |

La mayor parte de la CPU de los dos es de `systemctl`, que se consulta cada 10 segundos. La respuesta más lenta de Blood coincide con esa consulta, porque usa un solo hilo.

## Ventana

| | Blood | Go |
|---|---|---|
| CPU de un núcleo, promedio de 10 minutos | 0.31 % | 0.33 % |
| Memoria privada | 144 MB | 172 MB |
| Tiempo en abrir, lo normal | 0.4 s | 0.5 s |
| Tamaño del programa | 3.7 MB | 12 MB |

La ventana de Go tardó más de 15 segundos en abrir una vez, al empezar la medición. En otras 14 aperturas, solas y juntas, ninguna de las dos pasó de 2 segundos. No se encontró la causa.

## Desarrollo

| Líneas, sin blancos ni comentarios | Blood | Go |
|---|---|---|
| Agente | 1,517 | 2,002 |
| Ventana | 1,714 | 2,225 |
| Pruebas | 2,109 | 2,824 |

La versión de Go se hizo primero y sirvió de modelo, así que las líneas no miden cuál es más fácil.

**Nada necesitó Rust.** Lo que a Blood 0.0.21 le faltó se resolvió a mano:

- La biblioteca de ventanas no trae barra de desplazamiento, no avisa cuando el mouse sale y deja de dibujar sin avisar si una gráfica tiene demasiados trazos.
- La rueda del mouse avanza muy poco por paso.
- La biblioteca de red solo se conecta por IPv4 y no cancela una conexión a medias.
- No deja elegir que el programa de Windows abra sin consola; se corrige después de compilar.
- No trae cómo leer el espacio de un disco; se llama a la función de C.

Los detalles están en [las decisiones de Blood](decisiones-blood.md).

## Conclusión

Blood cumple lo que promete: el agente usa la mitad de CPU y unas 13 veces menos memoria. En esta Pi, con 8 GB, esa ventaja no se nota, porque los dos juntos gastan menos de 0.4 % de la CPU. En la ventana casi empatan.

Go lleva la ventaja en madurez: aguanta IPv6, sus bibliotecas traen más cosas hechas y es menos probable que un cambio de versión obligue a rehacer algo. Blood está en la 0.0.21.
