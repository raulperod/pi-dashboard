#!/bin/sh
# Compila el agente de Blood para la Raspberry Pi con Docker, sin instalar nada en la PC ni en
# la Pi. Deja en salida/instalar/ lo que se copia a la Pi. Uso, en Git Bash:
#
#   sh blood/compilar-agente.sh            solo compila
#   sh blood/compilar-agente.sh probar     corre también las pruebas en Linux
#   sh blood/compilar-agente.sh comparar   y además lo compara con el agente de Go
#
# La imagen se arma una vez con el Dockerfile de esta carpeta.
set -eu
cd "$(dirname "$0")/.."
aqui=$(pwd -W 2>/dev/null || pwd)
paquetes=$(cygpath -m "$LOCALAPPDATA/blood/pkgs" 2>/dev/null || echo "$HOME/.cache/blood/pkgs")
salida=blood/salida
mkdir -p "$salida/instalar"
export MSYS_NO_PATHCONV=1

# Una copia por tarea, para que corran a la vez.
en_linux() {
  docker run --rm --network none --cpus 3 -v "$aqui/comun:/pd/comun:ro" -v "$aqui/blood:/fuente:ro" -v "$aqui/$salida:/salida" -v "$paquetes:/paquetes:ro" \
    -e BLOOD_OFFLINE=1 -e BLOOD_TOOLCHAIN=local -e BLOOD_PKG_CACHE=/tmp/paquetes blood-arm64:0.0.21 sh -euc '
      cp -r /paquetes /tmp/paquetes; mkdir /pd/blood; cd /pd/blood
      for f in workspace.blood formato casos agente package.lock; do [ ! -e "/fuente/$f" ] || cp -r "/fuente/$f" .; done
      # La ventana solo se compila en Windows.
      sed -i "s/, \"ventana\"//" workspace.blood
      blood pkg lock --offline >/dev/null
      '"$1"
}

en_linux 'blood build pd_agente.main --target aarch64-unknown-linux-gnu -o /salida/instalar/pi-dashboard-blood' & a=$!
b= c= d=
case ${1-} in probar | comparar) en_linux 'blood check && blood test' & b=$!;; esac
if [ "${1-}" = comparar ]; then
  en_linux 'blood build pd_agente.main -o /salida/blood-x86' & c=$!
  (cd go && export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 && go build -o "../$salida/go-x86" ./cmd/agente && go test -c -tags agentes -o "../$salida/comparar" ./comparar) & d=$!
fi
for p in $a $b $c $d; do wait "$p"; done

cp comun/inventario/inventario.sh comun/inventario/pi-dashboard-inventario.service comun/instalacion/instalar.sh comun/instalacion/desinstalar.sh \
  comun/instalacion/pi-dashboard-blood.service comun/instalacion/proyectos.json "$salida/instalar/"
if grep -lU "$(printf '\r')" "$salida"/instalar/*.sh "$salida"/instalar/*.service "$salida"/instalar/*.json; then
  echo "Esos archivos tienen finales de línea de Windows; en la Pi no funcionan." >&2
  exit 1
fi
if [ "${1-}" = comparar ]; then
  docker run --rm --network none --init --cpus 6 -v "$aqui/$salida:/p:ro" -e PD_GO=/p/go-x86 -e PD_BLOOD=/p/blood-x86 blood-arm64:0.0.21 /p/comparar -test.v -test.parallel 8 |
    grep -v '^=== '
fi
ls -l "$salida/instalar"
