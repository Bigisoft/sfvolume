# A shell script and package scripts only: no binaries to strip or scan.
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

%description
sfvolume gives Sailfish OS 64 media volume levels, about 1.6% each, for the
speaker, wired headphones and Bluetooth, on the volume slider and the volume
keys alike, and the ringtone volume slider in 1% steps. The loudest level stays as loud as before. It rewrites the
volume tables of the sound service and applies itself again whenever an OS
update replaces them. The new levels take effect at the next restart of
the phone. Made for Jolla phones.

%install
rm -rf %{buildroot}
install -D -m 755 %{_sourcedir}/sfvolume-tables %{buildroot}/usr/libexec/sfvolume/sfvolume-tables
install -D -m 755 %{_sourcedir}/sfvolume-ringtone %{buildroot}/usr/libexec/sfvolume/sfvolume-ringtone
install -d -m 700 %{buildroot}/var/lib/sfvolume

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

%preun
# erase: put the original tables back (from the next restart of the phone)
if [ "$1" -eq 0 ]; then
    /usr/libexec/sfvolume/sfvolume-tables restore >/dev/null 2>&1 || :
    /usr/libexec/sfvolume/sfvolume-ringtone restore >/dev/null 2>&1 || :
fi
exit 0

%postun
if [ "$1" -eq 0 ]; then
    rm -rf /var/lib/sfvolume
fi
exit 0

%files
%defattr(-,root,root,-)
/usr/libexec/sfvolume
%dir /var/lib/sfvolume
