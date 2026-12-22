#!/bin/sh
# sfvolume installer. Run as root (devel-su) from the folder that holds
# sfvolume-apply.sh. Installs the script to /usr/local/sbin/sfvolume-apply
# and applies the 64-step volume tables. The sound service and the home
# screen restart once at the end (a second of silence, open apps close).
set -e
D=$(cd "$(dirname "$0")" && pwd)
[ -f "$D/sfvolume-apply.sh" ] || { echo "sfvolume-apply.sh not found next to install.sh"; exit 1; }
install -m 755 "$D/sfvolume-apply.sh" /usr/local/sbin/sfvolume-apply
/usr/local/sbin/sfvolume-apply