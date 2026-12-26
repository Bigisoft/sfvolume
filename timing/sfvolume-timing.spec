# A test on its own, not a part of sfvolume: it can go without touching that.
%global debug_package %{nil}
%global __os_install_post %{nil}
%define _binary_payload w6.xzdio
AutoReqProv: no

Name:       sfvolume-timing
Version:    %{?ver}%{!?ver:0.0.0}
Release:    1
Summary:    Test: how soon can the volume of Bluetooth headphones be set
License:    MIT
URL:        https://github.com/Bigisoft/sfvolume
Requires:   pulseaudio

%description
Listens to the sound service while Bluetooth headphones connect and writes
the times to a log. Changes nothing, writes no names or addresses, runs only
when started by hand and ends by itself after 30 minutes. Remove it after the
test.

%install
rm -rf %{buildroot}
install -D -m 755 %{_sourcedir}/sfvolume-timing %{buildroot}/usr/libexec/sfvolume-timing/sfvolume-timing
install -D -m 644 %{_sourcedir}/sfvolume-timing.service %{buildroot}/usr/lib/systemd/user/sfvolume-timing.service

%post
systemctl-user daemon-reload >/dev/null 2>&1 || :
exit 0

%preun
if [ "$1" -eq 0 ]; then
    systemctl-user stop sfvolume-timing.service >/dev/null 2>&1 || :
fi
exit 0

%postun
systemctl-user daemon-reload >/dev/null 2>&1 || :
exit 0

%files
%defattr(-,root,root,-)
%dir /usr/libexec/sfvolume-timing
/usr/libexec/sfvolume-timing/sfvolume-timing
/usr/lib/systemd/user/sfvolume-timing.service
