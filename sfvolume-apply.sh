#!/bin/sh
# sfvolume-apply: 64 media volume levels (about 1.6% per step, for both the
# touch slider and the volume keys). Safe to run again after an OS update:
# tables that already have 64 levels are left alone. Run as root. "restore" puts the saved originals back.

set -e
P=${SFV_P:-/var/lib/nemo-pulseaudio-parameters}
Q=${SFV_Q:-/usr/share/lipstick-jolla-home-qt5/volumecontrol/VolumeControl.qml}
B=${SFV_B:-/root/sfvolume-backup}
STEPS=64  # the sound service's hard limit (MAX_STEPS in pulseaudio-modules-nemo)

pa_get() {
    su defaultuser -s /bin/sh -c "dbus-send --print-reply --peer=unix:path=/run/user/100000/pulse/dbus-socket /com/meego/mainvolume2 org.freedesktop.DBus.Properties.Get string:com.Meego.MainVolume2 string:$1" 2>/dev/null | awk '/uint32/ {print $NF}'
}

pa_set_step() {
    su defaultuser -s /bin/sh -c "dbus-send --print-reply --peer=unix:path=/run/user/100000/pulse/dbus-socket /com/meego/mainvolume2 org.freedesktop.DBus.Properties.Set string:com.Meego.MainVolume2 string:CurrentStep variant:uint32:$1" >/dev/null 2>&1
}

restart_ui() {
    # Keep the same loudness position across the step-count change.
    old_step=$(pa_get CurrentStep); old_count=$(pa_get StepCount)
    su defaultuser -s /bin/sh -c 'export XDG_RUNTIME_DIR=/run/user/100000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/100000/dbus/user_bus_socket; systemctl --user restart pulseaudio'
    sleep 3
    new_count=$(pa_get StepCount)
    if [ -n "$old_step" ] && [ -n "$old_count" ] && [ -n "$new_count" ] && [ "$old_count" -gt 1 ]; then
        new_step=$(( (old_step * (new_count - 1) + (old_count - 1) / 2) / (old_count - 1) ))
        pa_set_step "$new_step"
        echo "volume position $old_step/$((old_count - 1)) -> $new_step/$((new_count - 1))"
    fi
    su defaultuser -s /bin/sh -c 'export XDG_RUNTIME_DIR=/run/user/100000 DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/100000/dbus/user_bus_socket; systemctl --user restart lipstick'
}

if [ "$1" = restore ]; then
    [ -d "$B" ] || { echo "no backup in $B"; exit 1; }
    rm -rf "$P.sfv-old"; mv "$P" "$P.sfv-old"
    cp -a "$B/nemo-pulseaudio-parameters" "$P" && rm -rf "$P.sfv-old"
    cp -a "$B/VolumeControl.qml" "$Q"
    restart_ui
    echo restored
    exit 0
fi

if [ ! -d "$B" ]; then
    mkdir -m 700 "$B"
    cp -a "$P" "$B/nemo-pulseaudio-parameters"
    cp -a "$Q" "$B/VolumeControl.qml"
    echo "backup saved in $B"
fi

changed=0
for f in "$P"/modes/*/mainvolume "$P"/algs/mainvolume/*; do
    # modes/*/mainvolume are links into algs/mainvolume and the sound service
    # needs them to stay links: only rewrite the real files.
    [ -L "$f" ] && continue
    [ -f "$f" ] || continue
    grep -q '^x-nemo.mainvolume.media' "$f" || continue
    tmp="$f.sfv"
    awk -v N="$STEPS" '
    function interp(p,   i, fr) {
        i = int(p); if (i >= cnt - 1) return val[cnt - 1]
        fr = p - i
        return val[i] + (val[i + 1] - val[i]) * fr
    }
    /^x-nemo\.mainvolume\.media/ {
        s = $0; sub(/^[^"]*"/, "", s); sub(/".*$/, "", s)
        cnt = split(s, pairs, ",")
        for (k = 1; k <= cnt; k++) { split(pairs[k], kv, ":"); val[k - 1] = kv[2] + 0 }
        if (cnt == N) { print; next }
        mute = (val[0] <= -15000)
        out = ""
        for (n = 0; n < N; n++) {
            if (mute) v = (n == 0) ? val[0] : interp(1 + (n - 1) * (cnt - 2) / (N - 2))
            else v = interp(n * (cnt - 1) / (N - 1))
            out = out (n ? "," : "") n ":" int(v < 0 ? v - 0.5 : v + 0.5)
        }
        print "x-nemo.mainvolume.media = \"" out "\""
        oldcnt = cnt; done = 1; next
    }
    /^x-nemo\.mainvolume\.high-volume-step/ && done {
        h = $0; gsub(/[^0-9]/, "", h); h += 0
        if (mute) nh = 1 + (h - 1) * (N - 2) / (oldcnt - 2)
        else nh = h * (N - 1) / (oldcnt - 1)
        nh = int(nh + 0.999)
        print "x-nemo.mainvolume.high-volume-step = \"" nh "\""
        next
    }
    { print }' "$f" > "$tmp"
    if cmp -s "$f" "$tmp"; then rm -f "$tmp"; else
        chmod --reference="$f" "$tmp" 2>/dev/null || chmod 644 "$tmp"
        mv "$tmp" "$f"; changed=1; echo "updated $f"
    fi
done

if [ "$changed" = 0 ]; then
    echo "nothing to change"
elif [ "$1" = norestart ]; then
    echo "changed; restart skipped"
else
    restart_ui
    echo "sound service and home screen restarted; StepCount now $(pa_get StepCount)"
fi
