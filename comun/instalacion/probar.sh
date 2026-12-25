#!/bin/bash
# Pruebas de instalar.sh y desinstalar.sh con las dos versiones. Instalan de verdad, así que solo corren dentro
# de un contenedor desechable. systemctl, ufw, tailscale, curl y ss son simulados.
#
#   docker run --rm -v "$PWD/comun:/comun:ro" blood-arm64:0.0.21 bash /comun/instalacion/probar.sh
set -u
export LC_ALL=C.UTF-8
[[ -e /.dockerenv && $(id -u) == 0 ]] || { echo "Esto solo se corre dentro de un contenedor."; exit 1; }
aqui=$(cd "$(dirname "$0")" && pwd)
raiz=$(mktemp -d); chmod 755 "$raiz"
IP=100.101.102.103
B=/usr/local/lib/pi-dashboard E=/etc/pi-dashboard U=/etc/systemd/system

# --- programas simulados: cada uno anota cómo lo llamaron

mkdir "$raiz/bin"
programa() { cat > "$raiz/bin/$1"; chmod 755 "$raiz/bin/$1"; }
programa systemctl <<'FIN'
#!/bin/bash
quien=sistema; [[ $1 == --user ]] && { quien="usuario $(id -un) $XDG_RUNTIME_DIR"; shift; }
echo "$quien: $*" >> "$F/systemctl"
unidad=${*: -1}
case $1 in
  is-active) [[ -e $F/activo-${unidad%.service} ]] ;;
  start | restart | enable) [[ $1 == enable && $2 != --now ]] || touch "$F/activo-${unidad%.service}" ;;
  stop | disable) rm -f "$F/activo-${unidad%.service}" ;;
esac
FIN
programa ufw <<'FIN'
#!/bin/bash
echo "$*" >> "$F/ufw"
case $1 in
  status) # contesta en el idioma del sistema
    if [[ ${LC_ALL-} != C* ]]; then echo 'Estado: activo'
    elif [[ -e $F/ufw-apagado ]]; then echo 'Status: inactive'
    else echo 'Status: active'; fi ;;
  show) echo 'Added user rules (see '"'ufw status'"' for running firewall):'; sed 's/^/ufw /' "$F/reglas" ;;
  allow) echo "$*" | sed -E "s/ comment (.*)/ comment '\1'/" >> "$F/reglas" ;;
  delete) shift; grep -vF "$*" "$F/reglas" > "$F/reglas2"; mv "$F/reglas2" "$F/reglas" ;;
esac
FIN
programa tailscale <<'FIN'
#!/bin/bash
[[ -e $F/sin-tailscale ]] && { echo 'Tailscale is stopped.' >&2; exit 1; }
cat "$F/ip"
FIN
programa curl <<'FIN'
#!/bin/bash
echo "$*" >> "$F/curl"
[[ -e $F/no-contesta ]] && exit 7
[[ ${*: -1} == "http://$(cat "$F/ip"):$PUERTO/v1/salud" ]] && echo -n ok
FIN
programa ss <<'FIN'
#!/bin/bash
[[ -e $F/puerto-ocupado && $* == *$PUERTO* ]] && echo "LISTEN 0 128 100.101.102.103:$PUERTO 0.0.0.0:*"
exit 0
FIN
programa systemd-tmpfiles <<'FIN'
#!/bin/bash
[[ $1 == --create ]] || exit 1
grep -v '^#' "$2" | while read -r tipo ruta modo dueno grupo _; do
  [[ $tipo == d ]] && install -d -m "$modo" -o "$dueno" -g "$grupo" "$ruta"
done
FIN
programa sleep <<<'#!/bin/bash'
programa uname <<'FIN'
#!/bin/bash
[[ $1 == -m ]] && cat "$F/equipo"
FIN
export PATH="$raiz/bin:$PATH"

# --- ayudas

mkdir -p /etc/tmpfiles.d "$U" # en la Pi vienen con systemd
useradd --create-home --user-group --shell /bin/bash demo
mkdir -p "/run/user/$(id -u demo)"
export SUDO_USER=demo
UNIDAD_USUARIO=/home/demo/.config/systemd/user/pi-dashboard-inventario.service

preparar() {
  rm -rf "$B" "$E" "$U"/pi-dashboard-* /etc/tmpfiles.d/pi-dashboard.conf /run/pi-dashboard /var/lib/pi-dashboard-* /home/demo/.config
  id pi-dashboard &> /dev/null && userdel pi-dashboard
  export F="$raiz/caso"; rm -rf "$F"; mkdir "$F"; chmod 777 "$F"
  : > "$F/reglas"; : > "$F/systemctl"; chmod 666 "$F/systemctl"; echo "$IP" > "$F/ip"; echo aarch64 > "$F/equipo"
  P="$F/paquete"; mkdir "$P"
  cp "$aqui"/{instalar.sh,desinstalar.sh,proyectos.json} "$aqui"/*.service "$aqui"/../inventario/{inventario.sh,pi-dashboard-inventario.service} "$P"
  echo 'programa uno' > "$P/pi-dashboard-$L"
}
instalar() { (cd / && env -u LC_ALL bash "$P/instalar.sh" "$@") > "$F/dice" 2>&1; }
desinstalar() { (cd / && env -u LC_ALL bash "$P/desinstalar.sh" "$@") > "$F/dice" 2>&1; }
dice() { grep -qF -- "$1" "$F/dice" || { echo "no dice «$1», dice:"; cat "$F/dice"; return 1; }; }
es() { # ruta «dueño:grupo permisos»
  local r; r=$(stat -c '%U:%G %a' "$1" 2>&1); [[ $r == "$2" ]] || { echo "$1: «$r» y no «$2»"; return 1; }
}
no_existe() { local r; for r in "$@"; do [[ ! -e $r ]] || { echo "quedó $r"; return 1; }; done; }
# Todo lo que el instalador podría cambiar.
foto() { { find /etc /usr/local /run /var/lib /home -newer "$raiz/bin" -o -path '*pi-dashboard*' | sort; cat /etc/passwd "$F/reglas"; } 2> /dev/null; }
intacta() { # qué se corre
  local antes; antes=$(foto); "$@" && { echo "debió fallar"; return 1; }
  [[ $antes == "$(foto)" ]] || { echo "cambió algo:"; diff <(echo "$antes") <(foto); return 1; }
  ! grep -qE 'enable|start|daemon-reload' "$F/systemctl" 2> /dev/null
}

# --- casos

caso_1() { # una Pi limpia queda con cada cosa en su lugar
  mkdir -p /home/demo/.config; chmod 700 /home/demo/.config; chown demo: /home/demo/.config
  instalar $L || { cat "$F/dice"; return 1; }
  es $B/pi-dashboard-$L 'root:root 755' && es $B/inventario.sh 'root:root 755' && es $E 'root:root 755' &&
    es $E/proyectos.json 'root:root 644' && es $E/red.conf 'root:root 644' && es $U/pi-dashboard-$L.service 'root:root 644' &&
    es /etc/tmpfiles.d/pi-dashboard.conf 'root:root 644' && es /run/pi-dashboard 'demo:demo 755' &&
    es $UNIDAD_USUARIO 'demo:demo 644' && es /home/demo/.config 'demo:demo 700' && es /home/demo/.config/systemd 'demo:demo 755' || return 1
  [[ $(getent passwd pi-dashboard) == *:/nonexistent:/usr/sbin/nologin ]] || { getent passwd pi-dashboard; return 1; }
  [[ $(id -Gn pi-dashboard) == pi-dashboard ]] || return 1
  [[ $(cat $E/red.conf) == *"PD_IP=$IP" ]] || return 1
  [[ $(cat "$F/reglas") == "$REGLA comment 'pi-dashboard-$L'" ]] || { cat "$F/reglas"; return 1; }
  local uid; uid=$(id -u demo)
  grep -qxF "usuario demo /run/user/$uid: restart pi-dashboard-inventario.service" "$F/systemctl" &&
    grep -qxF "usuario demo /run/user/$uid: enable pi-dashboard-inventario.service" "$F/systemctl" &&
    grep -qxF "sistema: enable pi-dashboard-$L.service" "$F/systemctl" &&
    grep -qxF "sistema: restart pi-dashboard-$L.service" "$F/systemctl" || { cat "$F/systemctl"; return 1; }
  # No toca ningún otro servicio.
  ! grep -vE 'daemon-reload|pi-dashboard' "$F/systemctl" || return 1
  dice "$IP:$PUERTO"
}

caso_2() { # otra vez: actualiza el programa, no repite la regla y respeta los nombres
  instalar $L || return 1
  echo '{"nombres":{"x":"mío"}}' > $E/proyectos.json; echo 'programa dos' > "$P/pi-dashboard-$L"
  mkdir /var/lib/pi-dashboard-$L; echo datos > /var/lib/pi-dashboard-$L/entidades.txt
  touch "$F/puerto-ocupado" # lo ocupa el propio agente
  echo 100.99.98.97 > "$F/ip"
  instalar $L || { cat "$F/dice"; return 1; }
  [[ $(cat $B/pi-dashboard-$L) == 'programa dos' && $(cat $E/proyectos.json) == *mío* && $(wc -l < "$F/reglas") == 1 ]] &&
    grep -q 100.99.98.97 $E/red.conf && [[ $(cat /var/lib/pi-dashboard-$L/entidades.txt) == datos ]]
}

caso_3() { # si algo falta, termina antes de cambiar nada
  local cosa
  intacta instalar && dice 'Uso:' || return 1
  intacta instalar python && dice 'Uso:' || return 1
  touch "$F/sin-tailscale"; intacta instalar $L && dice 'Tailscale' || return 1; rm "$F/sin-tailscale"
  echo 192.168.1.5 > "$F/ip"; intacta instalar $L && dice 'Tailscale' || return 1; echo $IP > "$F/ip"
  touch "$F/puerto-ocupado"; intacta instalar $L && dice "$PUERTO" || return 1; rm "$F/puerto-ocupado"
  echo x86_64 > "$F/equipo"; intacta instalar $L && dice 'x86_64' || return 1; echo aarch64 > "$F/equipo"
  SUDO_USER='' intacta instalar $L && dice 'sudo' || return 1
  SUDO_USER=root intacta instalar $L && dice 'sudo' || return 1
  for cosa in pi-dashboard-$L inventario.sh pi-dashboard-$L.service pi-dashboard-inventario.service proyectos.json; do
    mv "$P/$cosa" "$F/aparte"; intacta instalar $L && dice "$cosa" || return 1; mv "$F/aparte" "$P/$cosa"
  done
  chmod -R a+rX "$P"
  (cd / && runuser -u demo -- bash "$P/instalar.sh" $L) > "$F/dice" 2>&1 && return 1
  dice 'sudo' || return 1
  (cd / && runuser -u demo -- bash "$P/desinstalar.sh" $L) > "$F/dice" 2>&1 && return 1
  dice 'sudo'
}

caso_4() { # el agente no contesta: lo dice, y cómo ver por qué
  touch "$F/no-contesta"
  instalar $L && return 1
  dice "journalctl -u pi-dashboard-$L" && dice "desinstalar.sh $L" && [[ $(wc -l < "$F/curl") == 20 ]]
}

caso_5() { # desinstalar quita todo menos el historial
  local antes; antes=$(cat /etc/passwd /etc/group)
  echo 'allow 22/tcp' > "$F/reglas"
  instalar $L || return 1
  mkdir -p /var/lib/pi-dashboard-$L; echo datos > /var/lib/pi-dashboard-$L/entidades.txt; chown -R pi-dashboard: /var/lib/pi-dashboard-$L
  desinstalar $L || { cat "$F/dice"; return 1; }
  no_existe $B $E $U/pi-dashboard-$L.service /etc/tmpfiles.d/pi-dashboard.conf /run/pi-dashboard $UNIDAD_USUARIO "$F"/activo-* || return 1
  [[ $(cat /etc/passwd /etc/group) == "$antes" && $(cat "$F/reglas") == 'allow 22/tcp' ]] || { cat "$F/reglas"; return 1; }
  dice /var/lib/pi-dashboard-$L && es /var/lib/pi-dashboard-$L/entidades.txt 'root:root 644' || return 1
  # Otra vez no falla, y con la opción borra también el historial.
  desinstalar $L --borrar-historial || { cat "$F/dice"; return 1; }
  no_existe /var/lib/pi-dashboard-$L || return 1
  desinstalar $L || { cat "$F/dice"; return 1; }
  ! desinstalar $L --todo && dice 'Uso:'
}

caso_6() { # con las dos versiones, quitar una deja lo que comparten
  instalar $L || return 1
  : > $U/pi-dashboard-$OTRO.service; echo x > $B/pi-dashboard-$OTRO
  mkdir -p /var/lib/pi-dashboard-$OTRO /var/lib/pi-dashboard-$L
  desinstalar $L --borrar-historial || { cat "$F/dice"; return 1; }
  no_existe $B/pi-dashboard-$L $U/pi-dashboard-$L.service /var/lib/pi-dashboard-$L || return 1
  [[ -e $B/pi-dashboard-$OTRO && -e $B/inventario.sh && -e $E/red.conf && -e /run/pi-dashboard && -e $UNIDAD_USUARIO && -e /var/lib/pi-dashboard-$OTRO ]] &&
    id pi-dashboard > /dev/null && [[ -e $F/activo-pi-dashboard-inventario ]]
}

caso_7() { # sin ufw, o con ufw apagado, instala igual y lo avisa
  touch "$F/ufw-apagado"
  instalar $L && dice 'ufw' && ! grep -q '^allow' "$F/ufw"
}

caso_8() { # la unidad del agente lleva los límites acordados
  local x u="$aqui/pi-dashboard-$L.service"
  for x in User=pi-dashboard EnvironmentFile=$E/red.conf StateDirectory=pi-dashboard-$L After=tailscaled.service \
    NoNewPrivileges=yes ProtectSystem=strict ProtectHome=yes PrivateTmp=yes ProtectKernelTunables=yes MemoryMax=64M CPUQuota=20% \
    'RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX' IPAddressDeny=any 'IPAddressAllow=100.64.0.0/10 fd7a:115c:a1e0::/48' \
    Restart=always RestartSec=5 StartLimitIntervalSec=0 "ExecStart=$B/pi-dashboard-$L -escuchar \${PD_IP}:$PUERTO"; do
    grep -qxF -- "$x" "$u" || { echo "falta $x"; return 1; }
  done
  ! grep -qE '^(ProtectProc|ProcSubset)' "$u"
}

caso_9() { # las dos a la vez: cada una con su puerto
  instalar $L || return 1
  local mio=$PUERTO
  echo 'programa' > "$P/pi-dashboard-$OTRO"; PUERTO=$((16281 - mio)) instalar $OTRO || { cat "$F/dice"; return 1; }
  [[ -e $U/pi-dashboard-$L.service && -e $U/pi-dashboard-$OTRO.service && -e $B/pi-dashboard-$L && -e $B/pi-dashboard-$OTRO ]] || return 1
  [[ $(wc -l < "$F/reglas") == 2 ]] && grep -q "port 8140 " "$F/reglas" && grep -q "port 8141 " "$F/reglas" || { cat "$F/reglas"; return 1; }
  # Instalar la segunda no reinicia la primera.
  [[ $(grep -c "restart pi-dashboard-$L.service" "$F/systemctl") == 1 ]]
}

caso_10() { # con las dos instaladas, quitar una con su historial no toca la otra; luego se quita la otra
  local mio=$PUERTO h=/var/lib/pi-dashboard-$OTRO
  instalar $L || return 1
  echo 'programa' > "$P/pi-dashboard-$OTRO"; PUERTO=$((16281 - mio)) instalar $OTRO || { cat "$F/dice"; return 1; }
  mkdir -p /var/lib/pi-dashboard-$L $h; echo a > $h/entidades.txt; chown -R pi-dashboard: /var/lib/pi-dashboard-*
  desinstalar $L --borrar-historial || { cat "$F/dice"; return 1; }
  no_existe /var/lib/pi-dashboard-$L $B/pi-dashboard-$L || return 1
  es $h/entidades.txt 'pi-dashboard:pi-dashboard 644' && [[ -e $B/pi-dashboard-$OTRO && -e $B/inventario.sh && -e $E/red.conf ]] || return 1
  [[ $(cat "$F/reglas") == *"port $((16281 - mio)) "* && $(wc -l < "$F/reglas") == 1 ]] || { cat "$F/reglas"; return 1; }
  ! grep -qE "(stop|disable).*$OTRO" "$F/systemctl" || return 1
  desinstalar $OTRO || return 1
  no_existe $B $E /run/pi-dashboard && [[ -e $h/entidades.txt ]]
}

casos=10 total=0 bien=0
for L in go blood; do
  if [[ $L == go ]]; then OTRO=blood PUERTO=8140; else OTRO=go PUERTO=8141; fi
  export PUERTO
  REGLA="allow in on tailscale0 to any port $PUERTO proto tcp"
  for n in $(seq $casos); do
    preparar; total=$((total + 1))
    if ( "caso_$n" ) > "$raiz/salida" 2>&1; then bien=$((bien + 1)); else echo "FALLA el caso $n con $L:"; sed 's/^/    /' "$raiz/salida"; fi
  done
done
echo "$bien de $total"
[[ $bien == "$total" ]]
