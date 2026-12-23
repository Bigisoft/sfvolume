# Shell scripts, a systemd unit and package scripts only: no binaries to strip or scan.
%global debug_package %{nil}
%global __os_install_post %{nil}
%define _binary_payload w6.xzdio
AutoReqProv: no

Name:       sfvolume
Version:    %{?ver}%{!?ver:0.0.0}
Release:    1
Summary:    64 volume levels instead of the stock handful
License:    MIT
URL:        https://github.com/Bigisoft/sfvolume
BuildArch:  noarch
# owns the volume tables this package rewrites (Jolla Phone 2026)
Requires:   droid-config-jp2601-pulseaudio-settings
Requires:   jolla-settings-system
Requires:   bluez5
Requires:   pulseaudio
Requires:   glib2
Requires:   util-linux
Requires:   python3-base
Requires:   dconf

%description
sfvolume gives Sailfish OS 64 media volume levels, about 1.6% each, for the
speaker, wired headphones and Bluetooth, on the volume slider and the volume
keys alike, and the ringtone volume slider in 1% steps. Bluetooth
headphones follow the volume bar like any other device: the phone sends them
its volume when they connect and whenever it changes. The loudest level stays as loud as before. It rewrites the
volume tables of the sound service and applies itself again whenever an OS
update replaces them. The new levels take effect at the next restart of
the phone. Made for Jolla phones.

%install
rm -rf %{buildroot}
install -D -m 755 %{_sourcedir}/sfvolume-tables %{buildroot}/usr/libexec/sfvolume/sfvolume-tables
install -D -m 755 %{_sourcedir}/sfvolume-ringtone %{buildroot}/usr/libexec/sfvolume/sfvolume-ringtone
install -D -m 755 %{_sourcedir}/sfvolume-bt %{buildroot}/usr/libexec/sfvolume/sfvolume-bt
install -D -m 644 %{_sourcedir}/sfvolume-bt.service %{buildroot}/usr/lib/systemd/system/sfvolume-bt.service
install -d -m 700 %{buildroot}/var/lib/sfvolume
install -D -m 755 %{_sourcedir}/sfupdate-check %{buildroot}/usr/libexec/%{name}/sfupdate-check
install -D -m 644 %{_sourcedir}/%{name}-update.service %{buildroot}/usr/lib/systemd/user/%{name}-update.service
install -D -m 644 %{_sourcedir}/%{name}-update.timer %{buildroot}/usr/lib/systemd/user/%{name}-update.timer
install -D -m 644 %{_sourcedir}/%{name}.repo %{buildroot}/usr/share/sfupdate/repos.d/%{name}

%pre
# first package install over an older script install: remove its copy of
# the script. Its backup in /root is taken over by the first apply below.
if [ "$1" -eq 1 ]; then
    rm -f /usr/local/sbin/sfvolume-apply
fi
exit 0

%triggerin -- droid-config-jp2601-pulseaudio-settings
# Runs after this package is installed or updated, and after every install
# or update of the package that owns the volume tables (an OS update puts
# its coarse tables back). Only rewrites files, quietly; never restarts the
# sound service; the new levels apply at the next restart of the phone.
/usr/libexec/sfvolume/sfvolume-tables apply >/dev/null 2>&1 || :
exit 0

%triggerin -- jolla-settings-system
# the ringtone volume slider in 1% steps instead of 20%; runs after our
# install or update and after every update of the package that owns the
# slider (an OS update puts the original back). Never restarts anything.
/usr/libexec/sfvolume/sfvolume-ringtone apply >/dev/null 2>&1 || :
exit 0

%post
# daily update check: enabled for every user, started in the running session
# (it also takes away an update notice right after the update is installed)
systemctl --global enable %{name}-update.timer >/dev/null 2>&1 || :
if loginctl list-sessions 2>/dev/null | grep -q seat0; then
    systemctl-user daemon-reload >/dev/null 2>&1 || :
    systemctl-user start %{name}-update.timer >/dev/null 2>&1 || :
    systemctl-user start --no-block %{name}-update.service >/dev/null 2>&1 || :
fi
# Bluetooth volume service: enabled and started once, on the first install
# or update that brings it (marker in /var/lib/sfvolume, so a later disable
# or stop by the user is kept). Later updates only restart it if it is
# running (try-restart), so a stopped service stays stopped. It never
# touches the sound service itself.
systemctl daemon-reload >/dev/null 2>&1 || :
if [ ! -e /var/lib/sfvolume/bt-enabled ]; then
    if systemctl enable sfvolume-bt.service >/dev/null 2>&1; then
        touch /var/lib/sfvolume/bt-enabled
        systemctl start sfvolume-bt.service >/dev/null 2>&1 || :
    fi
else
    systemctl try-restart sfvolume-bt.service >/dev/null 2>&1 || :
fi
exit 0

%preun
if [ "$1" -eq 0 ]; then
    if loginctl list-sessions 2>/dev/null | grep -q seat0; then
        systemctl-user stop %{name}-update.timer %{name}-update.service >/dev/null 2>&1 || :
    fi
    systemctl --global disable %{name}-update.timer >/dev/null 2>&1 || :
fi
# erase: put the original tables back (from the next restart of the phone)
if [ "$1" -eq 0 ]; then
    systemctl disable --now sfvolume-bt.service >/dev/null 2>&1 || :
    /usr/libexec/sfvolume/sfvolume-tables restore >/dev/null 2>&1 || :
    /usr/libexec/sfvolume/sfvolume-ringtone restore >/dev/null 2>&1 || :
fi
exit 0

%postun
systemctl daemon-reload >/dev/null 2>&1 || :
if [ "$1" -eq 0 ]; then
    rm -rf /var/lib/sfvolume
fi
exit 0

%files
%dir /usr/libexec/%{name}
/usr/libexec/%{name}/sfupdate-check
/usr/lib/systemd/user/%{name}-update.service
/usr/lib/systemd/user/%{name}-update.timer
%dir /usr/share/sfupdate
%dir /usr/share/sfupdate/repos.d
/usr/share/sfupdate/repos.d/%{name}
%defattr(-,root,root,-)
/usr/libexec/sfvolume
/usr/lib/systemd/system/sfvolume-bt.service
%dir /var/lib/sfvolume
