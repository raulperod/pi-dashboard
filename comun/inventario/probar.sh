#!/bin/bash
# Pruebas de inventario.sh, con docker, systemctl y curl simulados.
#
#   docker run --rm -v "$PWD/comun:/comun:ro" blood-arm64:0.0.21 bash /comun/inventario/probar.sh
#
# Con «probar.sh muestra» imprime el inventario del primer caso.
set -u
export LC_ALL=C
aqui=$(cd "$(dirname "$0")" && pwd)
raiz=$(mktemp -d)
trap 'kill $(jobs -p) 2>/dev/null; rm -rf "$raiz"' EXIT

A=$(printf 'a%.0s' {1..64}); B=$(printf 'b%.0s' {1..64})
CONT_A='{"id":"'$A'","nombre":"sitio-base-1","grupo":"sitio","estado":"running","salud":"healthy","reinicios":0,"sin_memoria":false,"salida":0,"politica":"unless-stopped"}'
CONT_B='{"id":"'$B'","nombre":"suelto","grupo":null,"estado":"exited","salud":null,"reinicios":2,"sin_memoria":false,"salida":1,"politica":"no"}'

# --- programas simulados

mkdir "$raiz/bin"
cat > "$raiz/bin/docker" <<'FIN'
#!/bin/bash
echo "$1" >> "$F/llamadas-docker"
if [[ -e $F/docker-lento ]]; then trap '' TERM; exec sleep 30; fi
[[ -e $F/docker-falla ]] && exit 1
case $1 in
  ps) cat "$F/ids" ;;
  inspect | container)
    # Un contenedor borrado entre las dos consultas: contesta los demás y sale con error.
    if [[ -e $F/inspect-falla-una-vez ]]; then rm "$F/inspect-falla-una-vez"; head -1 "$F/inspect"; exit 1; fi
    cat "$F/inspect" ;;
esac
FIN
cat > "$raiz/bin/systemctl" <<'FIN'
#!/bin/bash
echo "$*" >> "$F/llamadas-systemctl"
[[ -e $F/systemctl-falla ]] && exit 1
while [[ $# -gt 0 && $1 != -- ]]; do shift; done
shift
primero=1
for u in "$@"; do
  [[ $primero ]] || echo
  primero=
  cat "$F/respuestas/$u"
done
FIN
cat > "$raiz/bin/curl" <<'FIN'
#!/bin/bash
echo x >> "$F/llamadas-curl"
echo $$ > "$F/pid-curl"
[[ -e $F/curl-corta ]] && exit 0
exec cat "$F/eventos"
FIN
chmod +x "$raiz"/bin/*
export PATH="$raiz/bin:$PATH"

# --- ayudas

unidad() { # nombre tipo activo sub habilitado resultado cgroup
  : > "$F/unidades/$1"
  printf 'Type=%s\nResult=%s\nControlGroup=%s\nId=%s\nActiveState=%s\nSubState=%s\nUnitFileState=%s\n' \
    "$2" "$6" "$7" "$1" "$3" "$4" "$5" > "$F/respuestas/$1"
}

# Prepara una carpeta propia para el caso, con dos contenedores y tres servicios.
preparar() {
  export F="$raiz/caso-$1"
  mkdir -p "$F/unidades" "$F/respuestas" "$F/salida"
  mkfifo "$F/eventos"
  exec 7<> "$F/eventos"
  printf '%s\n' "$A" "$B" > "$F/ids"
  printf '%s\n' "$CONT_A" "$CONT_B" > "$F/inspect"
  unidad media.service simple active running enabled success /user.slice/app.slice/media.service
  unidad respaldo.service oneshot inactive dead static success ''
  unidad 'con\x2dguion.service' simple failed failed enabled exit-code ''
  export PD_SALIDA=$F/salida PD_UNIDADES=$F/unidades PD_PAUSA=1 PD_REVISION=300
  archivo=$PD_SALIDA/inventario.json
}

una_vez() { PD_UNA_VEZ=1 bash "$aqui/inventario.sh"; }
seguir() { bash "$aqui/inventario.sh" 7>&- & pid=$!; }
detener() { kill "$pid"; wait "$pid" 2>/dev/null; codigo=$?; }
veces() { if [[ -e $F/llamadas-$1 ]]; then grep -c . "$F/llamadas-$1"; else echo 0; fi; }
sin_hora() { sed -E '1s/"hora":[0-9]+/"hora":0/' "$archivo"; }

# Espera hasta $1 décimas de segundo a que se cumpla lo demás.
esperar() {
  local n=$1; shift
  while ((n-- > 0)); do "$@" 2>/dev/null && return; sleep 0.1; done
  return 1
}
tiene() { grep -qF -- "$1" "$archivo"; }

completo='{"v":1,"hora":0,
"contenedores":[
'$CONT_A',
'$CONT_B'
],
"servicios":[
{"id":"con\\x2dguion.service","tipo":"simple","activo":"failed","sub":"failed","habilitado":"enabled","resultado":"exit-code","cgroup":""},
{"id":"media.service","tipo":"simple","activo":"active","sub":"running","habilitado":"enabled","resultado":"success","cgroup":"/user.slice/app.slice/media.service"},
{"id":"respaldo.service","tipo":"oneshot","activo":"inactive","sub":"dead","habilitado":"static","resultado":"success","cgroup":""}
]}'

# --- casos: cada uno termina con 0 si pasa

caso_1() { # dos contenedores y tres servicios
  una_vez && [[ $(sin_hora) == "$completo" ]] || { sin_hora; return 1; }
  local hora; hora=$(sed -nE '1s/.*"hora":([0-9]+).*/\1/p' "$archivo")
  ((EPOCHSECONDS - hora <= 2)) && [[ $(stat -c %a "$archivo") == 644 ]]
}

caso_2() { # un alias, uno enmascarado, un .timer y una plantilla no son servicios propios
  ln -s media.service "$F/unidades/alias.service"
  cp "$F/respuestas/media.service" "$F/respuestas/alias.service"
  ln -s /dev/null "$F/unidades/enmascarado.service"
  : > "$F/unidades/respaldo.timer"
  : > "$F/unidades/plantilla@.service"
  una_vez && [[ $(sin_hora) == "$completo" ]]
}

caso_3() { # docker falla y luego se recupera solo
  touch "$F/docker-falla"
  seguir
  esperar 30 tiene '"contenedores":null' && tiene '"id":"media.service"' || return 1
  rm "$F/docker-falla"
  esperar 30 tiene '"nombre":"sitio-base-1"'
}

caso_4() { # ningún contenedor, y ningún servicio
  : > "$F/ids"
  una_vez && tiene '"contenedores":[],' && ! grep -q null "$archivo" || return 1
  rm "$F"/unidades/*
  una_vez && tiene '"servicios":[]}'
}

caso_5() { # systemd contesta los campos en otro orden
  local r; for r in "$F"/respuestas/*; do sort "$r" > "$F/t" && mv "$F/t" "$r"; done
  una_vez && [[ $(sin_hora) == "$completo" ]] || return 1
  for r in "$F"/respuestas/*; do sort -r "$r" > "$F/t" && mv "$F/t" "$r"; done
  una_vez && [[ $(sin_hora) == "$completo" ]]
}

caso_6() { # un evento cambia el archivo en menos de 2 segundos
  export PD_PAUSA=60
  seguir
  esperar 30 tiene '"nombre":"sitio-base-1"' && esperar 30 test -e "$F/llamadas-curl" || return 1
  local antes; antes=$(veces docker)
  sed -i 's/sitio-base-1/sitio-nuevo-1/' "$F/inspect"
  printf '{"Action":"start"}\n%.0s' {1..20} >&7
  esperar 20 tiene '"nombre":"sitio-nuevo-1"' || return 1
  sleep 1
  # Los 20 eventos juntos se atienden con una o dos consultas, de dos llamadas cada una.
  (($(veces docker) - antes <= 4))
}

caso_7() { # la conexión de eventos se corta: una vez por pausa como máximo
  touch "$F/curl-corta"
  seguir
  sleep 4.5
  local n; n=$(veces curl)
  ((n >= 3 && n <= 5)) || { echo "se conectó $n veces"; return 1; }
  # Y al volver, los eventos sirven otra vez.
  rm "$F/curl-corta"
  sleep 1.5
  sed -i 's/sitio-base-1/sitio-nuevo-1/' "$F/inspect"
  echo '{"Action":"start"}' >&7
  esperar 20 tiene '"nombre":"sitio-nuevo-1"'
}

caso_8() { # quien lee nunca encuentra un archivo a medias
  seguir
  esperar 30 test -e "$archivo" || return 1
  # Quien ya lo tenía abierto termina de leer el anterior, porque el nuevo es otro archivo.
  local viejo leido
  exec 8< "$archivo"
  viejo=$(< "$archivo")
  sed -i 's/sitio-base-1/sitio-nuevo-1/' "$F/inspect"
  echo '{"Action":"start"}' >&7
  esperar 20 tiene '"nombre":"sitio-nuevo-1"' || return 1
  leido=$(cat <&8)
  [[ $leido == "$viejo" ]] || { echo "el archivo abierto cambió: $leido"; return 1; }
  # Y quien lo abre mientras se escribe siempre lo encuentra completo.
  (for _ in {1..60}; do echo '{"Action":"start"}' >&7; sleep 0.05; done) &
  local i texto
  for i in {1..200}; do
    texto=$(< "$archivo")
    [[ $texto == '{"v":1,'* && $texto == *']}' ]] || { echo "lectura $i: $texto"; return 1; }
    sleep 0.015
  done
}

caso_9() { # sin carpeta de salida termina y lo dice
  export PD_SALIDA=$F/no-existe
  local texto
  texto=$(una_vez 2>&1) && return 1
  [[ $texto == *"$PD_SALIDA"* ]]
}

caso_10() { # los eventos no dejan de llegar y los servicios se siguen revisando
  seguir
  (for _ in {1..90}; do echo '{"Action":"start"}' >&7; sleep 0.04; done) &
  sleep 3.8
  local n; n=$(veces systemctl)
  ((n >= 3 && n <= 5)) || { echo "revisó los servicios $n veces"; return 1; }
}

caso_11() { # un contenedor se borra entre las dos consultas a docker
  touch "$F/inspect-falla-una-vez"
  una_vez && [[ $(sin_hora) == "$completo" ]]
}

caso_12() { # docker no contesta ni hace caso a la señal de terminar: cuenta como falla a los 5 segundos
  touch "$F/docker-lento"
  local inicio=$SECONDS
  una_vez && tiene '"contenedores":null' && tiene '"id":"media.service"' && ((SECONDS - inicio <= 7))
}

caso_13() { # systemd no contesta: los contenedores siguen
  touch "$F/systemctl-falla"
  una_vez && tiene '"servicios":null}' && tiene '"nombre":"sitio-base-1"'
}

caso_14() { # al detenerlo no deja a curl corriendo, y systemd no lo cuenta como falla
  vivo() { [[ -e /proc/$1 && $(cut -d' ' -f3 "/proc/$1/stat") != Z ]]; }
  seguir
  esperar 30 test -s "$F/pid-curl" || return 1
  local curl; curl=$(< "$F/pid-curl")
  vivo "$curl" || return 1
  detener
  [[ $codigo == 0 ]] || { echo "terminó con $codigo"; return 1; }
  sleep 0.3
  ! vivo "$curl"
}

if [[ ${1-} == muestra ]]; then preparar muestra; una_vez; cat "$archivo"; exit; fi
[[ -f $aqui/inventario.sh ]] || { echo "falta inventario.sh"; exit 1; }

total=14
for n in $(seq $total); do
  ( trap 'kill $(jobs -p) 2>/dev/null' EXIT
    preparar "$n"
    if "caso_$n" > "$raiz/salida-$n" 2>&1; then touch "$raiz/bien-$n"; fi ) &
done
wait
bien=0
for n in $(seq $total); do
  if [[ -e $raiz/bien-$n ]]; then bien=$((bien + 1)); else echo "FALLA el caso $n:"; sed 's/^/    /' "$raiz/salida-$n"; fi
done
echo "$bien de $total"
[[ $bien == "$total" ]]
