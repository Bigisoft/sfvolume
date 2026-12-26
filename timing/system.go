package main

// What Bluetooth and the route service say on the system bus. Devices get
// a number in the order they are seen.

import (
	"strings"

	"github.com/godbus/dbus/v5"
)

const routes = "org.nemomobile.Route.Manager"

type system struct {
	rec     *recorder
	devices map[string]int
}

func (s *system) device(path dbus.ObjectPath) int {
	_, d, ok := strings.Cut(string(path), "/dev_")
	if !ok {
		return 0
	}
	d, _, _ = strings.Cut(d, "/")
	if s.devices[d] == 0 {
		s.devices[d] = len(s.devices) + 1
	}
	return s.devices[d]
}

func (s *system) signal(sig *dbus.Signal) {
	at := s.rec.now()
	switch sig.Name {
	case routes + ".AudioRouteChanged":
		if len(sig.Body) > 0 {
			if n, ok := sig.Body[0].(string); ok && (len(sig.Body) < 2 || isOutput(sig.Body[1])) {
				s.rec.setRoute(at, n)
			}
		}
	case props + ".PropertiesChanged":
		if len(sig.Body) < 2 {
			return
		}
		ch, _ := sig.Body[1].(map[string]dbus.Variant)
		if on, ok := ch["Connected"].Value().(bool); ok && sig.Body[0] == "org.bluez.Device1" {
			s.rec.log("Bluetooth device %d: %s", s.device(sig.Path), map[bool]string{true: "connected", false: "disconnected"}[on])
		}
		if st, ok := ch["State"].Value().(string); ok && sig.Body[0] == "org.bluez.MediaTransport1" {
			s.rec.log("Bluetooth device %d: music channel %s", s.device(sig.Path), plain(st))
		}
	}
}

// isOutput: the route is one of an output (the lowest bit), not a microphone.
func isOutput(kind any) bool {
	n, ok := kind.(uint32)
	return !ok || n&1 != 0
}

func watchSystem(rec *recorder) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		rec.log("no system bus: Bluetooth and the route service are left out")
		return
	}
	ch := make(chan *dbus.Signal, 256)
	conn.Signal(ch)
	for _, m := range [][]dbus.MatchOption{
		{dbus.WithMatchSender(routes), dbus.WithMatchInterface(routes), dbus.WithMatchMember("AudioRouteChanged")},
		{dbus.WithMatchSender("org.bluez"), dbus.WithMatchInterface(props), dbus.WithMatchArg(0, "org.bluez.Device1")},
		{dbus.WithMatchSender("org.bluez"), dbus.WithMatchInterface(props), dbus.WithMatchArg(0, "org.bluez.MediaTransport1")},
	} {
		if err := conn.AddMatchSignal(m...); err != nil {
			rec.log("cannot listen on the system bus")
		}
	}
	var out, in string
	var outKind, inKind uint32
	if err := conn.Object(routes, "/org/nemomobile/Route/Manager").Call(routes+".ActiveRoutes", dbus.FlagNoAutoStart).Store(&out, &outKind, &in, &inKind); err == nil {
		rec.setRoute(rec.now(), out)
	}
	s := &system{rec: rec, devices: map[string]int{}}
	for sig := range ch {
		s.signal(sig)
	}
}
