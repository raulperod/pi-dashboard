# Decisiones de la versión de Blood

Lo que cambia respecto a la de Go, con lo que cuesta si resulta mal. En todo lo demás sigue [las decisiones de Go](decisiones-go.md).

**Todo quedó en Blood 0.0.21; no hizo falta Rust.** Lo que el lenguaje o sus bibliotecas no traían se resolvió como se explica abajo. Si se cambia de versión de Blood, hay que volver a probar esos puntos.

## Agente

- **Un solo hilo.** El servidor avisa cada 2 segundos y ahí se hace la lectura. Si `systemctl` se atora, la respuesta de ese momento tarda hasta 2 segundos; la ventana aguanta 5.
- **Conexiones sin uso:** se cierran a los 8 segundos (en Go, 5 las nuevas y 30 las usadas), porque Blood tiene un solo límite. La ventana solo vuelve a conectarse.
- **Peticiones con cuerpo:** se admiten hasta 4 KB solo para contestar el 405 o el 404 del contrato. Con más, contesta 413; Go no tiene ese límite.
- **Puerto 8141** y su propio historial, en otra carpeta. Los dos agentes pueden estar instalados a la vez.

## Ventana

- **Dirección sin puerto:** usa el 8141. En la de Go, el 8140.
- **Solo IPv4.** La biblioteca de red no sabe conectarse por IPv6, así que Ajustes rechaza esas direcciones y lo dice. La de Go sí las acepta. Tailscale da las dos.
- **Una cola por cada cosa que se pide** (estado, procesos e historial), y solo se atiende lo más nuevo. Así una Pi que no contesta no deja la ventana esperando para siempre.
- **Al cerrar con una petición a medias,** la ventana desaparece enseguida, pero el programa puede tardar unos 5 segundos en terminar.
- **Configuración aparte:** `%APPDATA%\PiDashboard\blood.json`. La de Go no se toca.
- **El programa sale «de consola».** Blood no deja elegir otro tipo, así que `compilar.ps1` lo corrige después con `llvm-objcopy`. Sin eso se abriría una ventana negra junto a la del programa.
- **Logo:** `comun/icono/poner.ps1` lo mete en el programa después de compilar, igual que en Go. La biblioteca no se lo pone a la ventana, así que se le pide a Windows, y otra vez si cambia la escala de la pantalla.
- **Rueda del mouse:** la biblioteca avanza un renglón por paso y la ventana lo multiplica por tres. No sigue el ajuste de renglones de Windows.
- **Mouse fuera de la ventana:** la biblioteca no avisa cuando sale, así que se le pregunta a Windows. Sin eso, la lectura de la gráfica se quedaba pegada.
- **Anillo del teclado y barra de desplazamiento:** son propios. La biblioteca solo pone el anillo en sus botones y no trae barra.
- **Gráficas partidas en lienzos de 60 puntos.** La biblioteca admite 256 trazos y 128 triángulos en cada uno, y lo que sobra no lo dibuja ni avisa.
- **Sombra alineada a los pixeles.** Si una orilla caía en el centro de un pixel, quedaba una raya blanca. Al alinearla, la sombra puede correrse medio pixel.
