#!/bin/bash
# Instala en la Pi el agente de Pi Dashboard y el inventario de proyectos.
#
#   sudo bash instalar.sh go
#   sudo bash instalar.sh blood
#
# Se puede correr otra vez para actualizarlo. desinstalar.sh lo deshace.
# No toca ni reinicia ningún otro proyecto.
set -euo pipefail
export LC_ALL=C.UTF-8 # ufw contesta en el idioma del sistema

declare -A puertos=([go]=8140 [blood]=8141)
B=/usr/local/lib/pi-dashboard
E=/etc/pi-dashboard
U=/etc/systemd/system

alto() { echo "No se instaló nada: $*" >&2; exit 1; }

# --- revisar antes de cambiar

lenguaje=${1-}
[[ $# == 1 && -n ${puertos[$lenguaje]-} ]] || { echo "Uso: sudo bash instalar.sh go|blood" >&2; exit 2; }
puerto=${puertos[$lenguaje]}
agente=pi-dashboard-$lenguaje
cd "$(dirname "$(readlink -f "$0")")"

[[ $(id -u) == 0 ]] || alto "hay que correrlo con sudo."
dueno=${SUDO_USER-}
[[ -n $dueno && $dueno != root ]] || alto "hay que correrlo con sudo desde el usuario dueño de Docker, no como root."
uid=$(id -u "$dueno")
grupo=$(id -gn "$dueno")
casa=$(getent passwd "$dueno" | cut -d: -f6)
[[ -d /run/user/$uid ]] || alto "los servicios de $dueno no están corriendo."

for archivo in "$agente" "$agente.service" inventario.sh pi-dashboard-inventario.service proyectos.json; do
  [[ -f $archivo ]] || alto "falta el archivo $archivo junto a este guion."
done
equipo=$(uname -m)
[[ $equipo == aarch64 ]] || alto "el programa es para aarch64 y este equipo es $equipo."

ip=$(tailscale ip -4 2> /dev/null | head -n 1) || ip=
[[ $ip =~ ^100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.[0-9]+\.[0-9]+$ ]] || alto "Tailscale no está conectado, y el agente solo escucha ahí."

if ! systemctl is-active --quiet "$agente.service" && [[ -n $(ss -Hltn "sport = :$puerto") ]]; then
  alto "otro programa ya usa el puerto $puerto."
fi

# --- instalar

trap 'echo "La instalación quedó a medias. Puedes correrla otra vez, o quitarla con: sudo bash desinstalar.sh '"$lenguaje"'" >&2' ERR
del_usuario() { runuser -u "$dueno" -- env XDG_RUNTIME_DIR="/run/user/$uid" "$@"; }

echo "Usuario y archivos"
id pi-dashboard &> /dev/null ||
  useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin pi-dashboard
install -d -m 755 "$B" "$E"
install -m 755 "$agente" inventario.sh "$B/"
[[ -e $E/proyectos.json ]] || install -m 644 proyectos.json "$E/"
printf '# Dirección de Tailscale de esta Pi. La escribe instalar.sh.\nPD_IP=%s\n' "$ip" > "$E/red.conf"
chmod 644 "$E/red.conf"

# /run se borra al apagar; esto vuelve a crear la carpeta en cada arranque.
printf 'd /run/pi-dashboard 0755 %s %s -\n' "$dueno" "$grupo" > /etc/tmpfiles.d/pi-dashboard.conf
chmod 644 /etc/tmpfiles.d/pi-dashboard.conf
systemd-tmpfiles --create /etc/tmpfiles.d/pi-dashboard.conf

echo "Inventario"
del_usuario mkdir -p "$casa/.config/systemd/user"
install -m 644 -o "$dueno" -g "$grupo" pi-dashboard-inventario.service "$casa/.config/systemd/user/"
del_usuario systemctl --user daemon-reload
del_usuario systemctl --user enable pi-dashboard-inventario.service
del_usuario systemctl --user restart pi-dashboard-inventario.service

echo "Agente"
install -m 644 "$agente.service" "$U/"
systemctl daemon-reload
systemctl enable "$agente.service"
systemctl restart "$agente.service"

regla="allow in on tailscale0 to any port $puerto proto tcp"
if ! command -v ufw > /dev/null || ! ufw status | grep -q '^Status: active'; then
  echo "Aviso: ufw no está activo, así que no se agregó la regla del puerto $puerto."
elif ! ufw show added | grep -qF "ufw $regla"; then
  ufw $regla comment "$agente"
fi

# --- comprobar

trap - ERR
for _ in $(seq 20); do
  if [[ $(curl -fsS -m 2 "http://$ip:$puerto/v1/salud" 2> /dev/null) == ok ]]; then
    echo
    echo "Listo. En la ventana escribe esta dirección: $ip:$puerto"
    echo "Si no se conecta, revisa que las reglas de acceso de Tailscale permitan el puerto $puerto."
    exit 0
  fi
  sleep 1
done
{
  echo
  echo "Quedó instalado, pero el agente no contesta. Para ver por qué:"
  echo "  journalctl -u $agente -n 20 --no-pager"
  echo "Para quitarlo:"
  echo "  sudo bash desinstalar.sh $lenguaje"
} >&2
exit 1
