#!/usr/bin/env bash
# deploy-atik.sh — put a ModbusExplorer Windows build on a Windows laptop
# that runs WSL, over ssh into its WSL side.
#
# It copies the exe to the Windows Desktop, copies the named Maps from the
# laptop's modbustui maps folder into %AppData%\ModbusExplorer\maps, and
# seeds %AppData%\ModbusExplorer\targets.yaml from a seed file only when the
# laptop has none (an existing device list is never overwritten; a diff is
# printed instead). It refuses while ModbusExplorer.exe is running. It sends
# no Modbus traffic.
#
# Large files go through `rsync --partial --append-verify` into a staging
# folder first, so a slow or dropped link resumes instead of restarting.
#
# Usage:
#   scripts/deploy-atik.sh [--host atik-hk] [--exe build/bin/ModbusExplorer.exe]
#                          [--seed targets.yaml] [--map NAME]... [--maps-src DIR]
#                          [--dry-run] [--root DIR]
#
#   --root DIR   act on a fake laptop under DIR (Desktop/, AppData/Roaming/,
#                maps-src/, and a "running" marker file) instead of ssh; for tests.
set -euo pipefail

host=atik-hk
exe=build/bin/ModbusExplorer.exe
seed=""
maps=()
maps_src='~/.config/modbustui/maps'
dry=0
root=""

while [ $# -gt 0 ]; do
  case "$1" in
  --host) host=$2; shift 2 ;;
  --exe) exe=$2; shift 2 ;;
  --seed) seed=$2; shift 2 ;;
  --map) maps+=("$2"); shift 2 ;;
  --maps-src) maps_src=$2; shift 2 ;;
  --dry-run) dry=1; shift ;;
  --root) root=$2; shift 2 ;;
  -h | --help) sed -n '2,25p' "$0"; exit 0 ;;
  *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

[ -f "$exe" ] || { echo "no exe at $exe; build it with: wails build -platform windows/amd64" >&2; exit 2; }
[ -z "$seed" ] || [ -f "$seed" ] || { echo "no seed file at $seed" >&2; exit 2; }

# The steps that run on the laptop. Inputs arrive as environment variables.
remote_script=$(cat <<'EOS'
set -euo pipefail
stage=${STAGE/#\~/$HOME}
maps_src=${MAPS_SRC/#\~/$HOME}
running=no
if [ -n "${FAKE_ROOT:-}" ]; then
  desktop=$FAKE_ROOT/Desktop
  appdata=$FAKE_ROOT/AppData/Roaming
  [ -e "$FAKE_ROOT/running" ] && running=yes
else
  # A non-interactive ssh session has no Windows folders on PATH, so call the
  # tools by absolute path, from a Windows folder (not a UNC WSL path).
  sys32=/mnt/c/Windows/System32
  cd /mnt/c
  winpath() {
    "$sys32/WindowsPowerShell/v1.0/powershell.exe" -NoProfile -Command \
      "[Environment]::GetFolderPath('$1')" </dev/null | tr -d '\r'
  }
  win_desktop=$(winpath Desktop)
  win_appdata=$(winpath ApplicationData)
  [ -n "$win_desktop" ] && [ -n "$win_appdata" ] || {
    echo "could not ask Windows for the Desktop and AppData folders (is WSL interop on?)" >&2
    exit 5
  }
  desktop=$(wslpath -u "$win_desktop")
  appdata=$(wslpath -u "$win_appdata")
  case "$desktop$appdata" in
  /mnt/*/mnt/*) ;;
  *) echo "refusing: Windows folders resolved outside /mnt ($desktop, $appdata)" >&2; exit 5 ;;
  esac
  if "$sys32/tasklist.exe" /FI "IMAGENAME eq ModbusExplorer.exe" </dev/null 2>/dev/null | grep -qi 'ModbusExplorer.exe'; then
    running=yes
  fi
fi
cfg=$appdata/ModbusExplorer
echo "desktop:   $desktop"
echo "config:    $cfg"
echo "maps from: $maps_src"
if [ "$running" = yes ]; then
  echo "ModbusExplorer.exe is running on the laptop. Close it, then run this again." >&2
  exit 3
fi
for m in $MAPS; do
  [ -f "$maps_src/$m" ] || { echo "missing Map on the laptop: $maps_src/$m" >&2; exit 4; }
done
if [ "$DRY" = 1 ]; then
  echo "dry run: would copy ModbusExplorer.exe to the Desktop"
  for m in $MAPS; do echo "dry run: would copy Map $m"; done
  if [ "$SEED" = 1 ]; then
    if [ -e "$cfg/targets.yaml" ]; then echo "dry run: targets.yaml exists; would keep it"; else echo "dry run: would seed targets.yaml"; fi
  fi
  exit 0
fi
mkdir -p "$desktop" "$cfg/maps"
cp "$stage/ModbusExplorer.exe" "$desktop/ModbusExplorer.exe.new"
mv -f "$desktop/ModbusExplorer.exe.new" "$desktop/ModbusExplorer.exe"
echo "copied ModbusExplorer.exe to the Desktop"
for m in $MAPS; do
  cp "$maps_src/$m" "$cfg/maps/$m"
  echo "copied Map $m"
done
if [ "$SEED" = 1 ]; then
  if [ -e "$cfg/targets.yaml" ]; then
    echo "targets.yaml exists; kept it. Differences from the seed:"
    diff -u "$cfg/targets.yaml" "$stage/targets.seed.yaml" || true
  else
    cp "$stage/targets.seed.yaml" "$cfg/targets.yaml"
    echo "seeded targets.yaml"
  fi
fi
EOS
)

maplist=""
for m in "${maps[@]+"${maps[@]}"}"; do
  case "$m" in *.yaml | *.yml) ;; *) m=$m.yaml ;; esac
  maplist="$maplist $m"
done
have_seed=0
[ -n "$seed" ] && have_seed=1

if [ -n "$root" ]; then
  stage=$root/stage
  mkdir -p "$stage"
  if [ "$dry" = 0 ]; then
    cp "$exe" "$stage/ModbusExplorer.exe"
    [ -z "$seed" ] || cp "$seed" "$stage/targets.seed.yaml"
  fi
  STAGE=$stage MAPS_SRC=$root/maps-src MAPS=$maplist DRY=$dry SEED=$have_seed FAKE_ROOT=$root \
    bash -c "$remote_script"
  exit $?
fi

stage='~/.cache/modbusexplorer-deploy'
if [ "$dry" = 0 ]; then
  ssh "$host" "mkdir -p $stage"
  echo "staging the exe on $host (resumable)…"
  rsync --partial --append-verify --info=progress2 -e ssh "$exe" "$host:.cache/modbusexplorer-deploy/ModbusExplorer.exe"
  [ -z "$seed" ] || rsync -e ssh "$seed" "$host:.cache/modbusexplorer-deploy/targets.seed.yaml"
fi
ssh "$host" "STAGE='$stage' MAPS_SRC='$maps_src' MAPS='$maplist' DRY=$dry SEED=$have_seed bash -s" <<<"$remote_script"
