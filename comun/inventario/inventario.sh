#!/bin/bash
# Escribe qué contenedores y qué servicios de usuario hay en la Pi, para que el agente sepa a qué
# proyecto pertenece cada cgroup. Solo consulta: no cambia nada. El formato está en ../formato.md.
#
# Corre como el dueño de Docker, porque es el único que puede preguntarle a él y a su systemd.
# Nunca escribe argumentos, variables de entorno ni rutas de datos.
set -u
umask 022
export LC_ALL=C
export XDG_RUNTIME_DIR=${XDG_RUNTIME_DIR:-/run/user/$UID}
export DOCKER_HOST=${DOCKER_HOST:-unix://$XDG_RUNTIME_DIR/docker.sock}

salida=${PD_SALIDA:-/run/pi-dashboard}
unidades=${PD_UNIDADES:-$HOME/.config/systemd/user}
pausa=$((${PD_PAUSA:-10} * 100))       # en centésimas de segundo, como todo lo de abajo
revision=$((${PD_REVISION:-300} * 100))
junta=30                               # cuánto se esperan los eventos que vienen juntos
limite=5                               # segundos para contestar, antes de contarlo como falla

plantilla='{"id":{{json .Id}},"nombre":{{json (slice .Name 1)}},"grupo":{{with .Config.Labels}}{{with (index . "com.docker.compose.project")}}{{json .}}{{else}}null{{end}}{{else}}null{{end}},"estado":{{json .State.Status}},"salud":{{with (index .State "Health")}}{{json .Status}}{{else}}null{{end}},"reinicios":{{json .RestartCount}},"sin_memoria":{{json .State.OOMKilled}},"salida":{{json .State.ExitCode}},"politica":{{json .HostConfig.RestartPolicy.Name}}}'
filtros='{"type":["container"],"event":["create","start","stop","die","restart","rename","destroy","oom","health_status","pause","unpause"]}'

contenedores=null
servicios=null
canal=
curl_pid=

# Centésimas desde que encendió la Pi. No se usa la hora porque puede saltar al sincronizarse.
ahora() {
  local t
  read -r t _ < /proc/uptime
  t=${t/./}
  ahora=$((10#$t))
}

# Une renglones de JSON en una lista.
lista() {
  if [[ -z $1 ]]; then REPLY='[]'; else REPLY=$'[\n'${1//$'\n'/$',\n'}$'\n]'; fi
}

leer_contenedores() {
  local ids datos
  contenedores=null
  # Dos intentos, porque un contenedor puede borrarse entre las dos consultas.
  for _ in 1 2; do
    ids=$(timeout -k 1 $limite docker ps -aq --no-trunc 2> /dev/null) || return
    datos=
    # shellcheck disable=SC2086  # son varios ID separados por espacios
    if [[ -z $ids ]] || datos=$(timeout -k 1 $limite docker container inspect --format "$plantilla" $ids 2> /dev/null); then
      lista "$datos"
      contenedores=$REPLY
      return
    fi
  done
}

# systemd escribe algunos nombres con diagonales invertidas, como «con\x2dguion».
json() {
  REPLY=${1//\\/\\\\}
  REPLY="\"${REPLY//\"/\\\"}\""
}

leer_servicios() {
  local ruta nombre texto linea par uno datos=
  local -a nombres=()
  local -A campo=()
  servicios=null
  for ruta in "$unidades"/*.service; do
    nombre=${ruta##*/}
    [[ -f $ruta && ! -L $ruta && $nombre != *@.service ]] && nombres+=("$nombre")
  done
  if ((${#nombres[@]} > 0)); then
    texto=$(timeout -k 1 $limite systemctl --user show \
      -p Id,Type,ActiveState,SubState,UnitFileState,Result,ControlGroup -- "${nombres[@]}" 2> /dev/null) || return
    # Un bloque por servicio, separados por un renglón vacío y con los campos en cualquier orden.
    while IFS= read -r linea; do
      if [[ -n $linea ]]; then
        campo[${linea%%=*}]=${linea#*=}
      elif [[ -n ${campo[Id]-} ]]; then
        uno=
        for par in id:Id tipo:Type activo:ActiveState sub:SubState habilitado:UnitFileState resultado:Result cgroup:ControlGroup; do
          json "${campo[${par#*:}]-}"
          uno+=",\"${par%%:*}\":$REPLY"
        done
        datos+=${datos:+$'\n'}"{${uno#,}}"
        campo=()
      fi
    done <<< "$texto"$'\n'
  fi
  lista "$datos"
  servicios=$REPLY
}

# Escribe aparte y renombra, para que nadie lea un archivo a medias.
escribir() {
  local nuevo=$salida/.inventario.json.nuevo
  printf '{"v":1,"hora":%s,\n"contenedores":%s,\n"servicios":%s}\n' "$EPOCHSECONDS" "$contenedores" "$servicios" > "$nuevo" &&
    mv -f "$nuevo" "$salida/inventario.json" ||
    { echo "inventario: no se pudo escribir en $salida" >&2; exit 1; }
}

# Escucha a Docker con curl y no con «docker events», que ocupa cinco veces más memoria.
conectar() {
  exec {canal}< <(exec curl -sN --unix-socket "${DOCKER_HOST#unix://}" -G --data-urlencode "filters=$filtros" \
    http://localhost/events 2> /dev/null)
  curl_pid=$!
}

desconectar() {
  [[ -n $canal ]] || return
  exec {canal}<&-
  kill "$curl_pid" 2> /dev/null
  wait "$curl_pid" 2> /dev/null
  canal=
}

# Descarta los eventos que lleguen juntos: una sola consulta los atiende a todos.
juntar() {
  local hasta falta
  ahora
  hasta=$((ahora + junta))
  while ahora; falta=$((hasta - ahora)); ((falta > 0)); do
    printf -v falta '0.%02d' "$falta"
    read -t "$falta" -r -u "$canal" _ || return
  done
}

if [[ ! -d $salida || ! -w $salida ]]; then
  echo "inventario: no existe la carpeta $salida, o no se puede escribir en ella" >&2
  exit 1
fi

if [[ -n ${PD_UNA_VEZ-} ]]; then
  leer_contenedores
  leer_servicios
  escribir
  exit
fi

trap desconectar EXIT
trap 'exit 0' TERM INT

siguiente=0 # cuándo toca otra vuelta
revisar=0   # cuándo toca preguntar por los contenedores aunque no haya eventos
while :; do
  ahora
  if ((ahora >= siguiente)); then
    siguiente=$((ahora + pausa))
    # Se conecta antes de preguntar, para no perder lo que cambie entre una cosa y otra.
    [[ -n $canal ]] || { conectar; revisar=0; }
    if ((ahora >= revisar)) || [[ $contenedores == null ]]; then
      leer_contenedores
      revisar=$((ahora + revision))
    fi
    leer_servicios
    escribir
    ahora
  fi

  falta=$((siguiente - ahora))
  ((falta > 0)) || continue
  printf -v falta '%d.%02d' $((falta / 100)) $((falta % 100))
  if [[ -z $canal ]]; then
    sleep "$falta"
  elif read -t "$falta" -r -u "$canal" _; then
    juntar
    leer_contenedores
    escribir
  elif (($? <= 128)); then
    desconectar # Docker cerró la conexión. Se vuelve a abrir en la siguiente vuelta.
  fi
done
