#!/bin/bash
# Quita de la Pi el agente de Pi Dashboard. El historial se queda, salvo que se pida.
#
#   sudo bash desinstalar.sh go|blood
#   sudo bash desinstalar.sh go|blood --borrar-historial
set -euo pipefail
export LC_ALL=C.UTF-8 # ufw contesta en el idioma del sistema

declare -A puertos=([go]=8140 [blood]=8141)
B=/usr/local/lib/pi-dashboard
U=/etc/systemd/system

lenguaje=${1-}
[[ -n $lenguaje && -n ${puertos[$lenguaje]-} && ($# == 1 || $# == 2 && $2 == --borrar-historial) ]] ||
  { echo "Uso: sudo bash desinstalar.sh go|blood [--borrar-historial]" >&2; exit 2; }
puerto=${puertos[$lenguaje]}
agente=pi-dashboard-$lenguaje
[[ $(id -u) == 0 ]] || { echo "Hay que correrlo con sudo." >&2; exit 1; }
dueno=${SUDO_USER-}
[[ -n $dueno && $dueno != root ]] || { echo "Hay que correrlo con sudo desde el usuario que lo instaló, no como root." >&2; exit 1; }
uid=$(id -u "$dueno")
casa=$(getent passwd "$dueno" | cut -d: -f6)
del_usuario() { runuser -u "$dueno" -- env XDG_RUNTIME_DIR="/run/user/$uid" "$@"; }

echo "Agente"
if [[ -e $U/$agente.service ]]; then
  systemctl disable --now "$agente.service"
  rm -f "$U/$agente.service"
  systemctl daemon-reload
fi
rm -f "$B/$agente"
regla="allow in on tailscale0 to any port $puerto proto tcp"
if command -v ufw > /dev/null && ufw show added | grep -qF "ufw $regla"; then
  ufw delete $regla
fi

historial=/var/lib/$agente
if [[ ${2-} == --borrar-historial ]]; then
  rm -rf "$historial"
elif [[ -d $historial ]]; then
  chown -R root:root "$historial" # su usuario se va; al reinstalar, systemd se lo devuelve
  echo "El historial sigue en $historial. Para borrarlo: sudo bash desinstalar.sh $lenguaje --borrar-historial"
fi

# Lo que comparten las dos versiones se va con la última.
if compgen -G "$U/pi-dashboard-*.service" > /dev/null; then
  echo "Listo. La otra versión sigue instalada."
  exit 0
fi
echo "Inventario"
unidad=$casa/.config/systemd/user/pi-dashboard-inventario.service
if [[ -e $unidad ]]; then
  del_usuario systemctl --user disable --now pi-dashboard-inventario.service
  rm -f "$unidad"
  del_usuario systemctl --user daemon-reload
fi
rm -rf "$B" /etc/pi-dashboard /run/pi-dashboard
rm -f /etc/tmpfiles.d/pi-dashboard.conf
if id pi-dashboard &> /dev/null; then userdel pi-dashboard; fi
echo "Listo."
