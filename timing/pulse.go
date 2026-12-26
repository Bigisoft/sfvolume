package main

// The sound service's own D-Bus connection. This only reads and listens:
// ask is the one way to it, and refuses everything else.

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	core      = "org.PulseAudio.Core1"
	volumes   = "com.Meego.MainVolume2"
	restore   = "org.PulseAudio.Ext.StreamRestore1"
	entry     = restore + ".RestoreEntry"
	props     = "org.freedesktop.DBus.Properties"
	mediaRole = "sink-input-by-media-role:x-maemo"

	corePath    dbus.ObjectPath = "/org/pulseaudio/core1"
	volumesPath dbus.ObjectPath = "/com/meego/mainvolume2"
	restorePath dbus.ObjectPath = "/org/pulseaudio/stream_restore1"
)

// all that is ever asked; nothing here changes anything but which signals
// this connection gets
var mayAsk = map[string]bool{
	props + ".Get":              true,
	core + ".ListenForSignal":   true,
	restore + ".GetEntryByName": true,
}

var listened = []string{
	volumes + ".NotifyHighVolume", // sent when the kind of output changes, not from one Bluetooth device to another, and for calls
	volumes + ".StepsUpdated", volumes + ".CallStateChanged",
	core + ".NewSink", core + ".SinkRemoved",
	core + ".Device.StateUpdated",
	entry + ".VolumeUpdated",
}

type pulse struct {
	conn  *dbus.Conn
	rec   *recorder
	media dbus.ObjectPath // the entry of the media volume
	// only used in follow
	sinks map[dbus.ObjectPath]string // sink -> kind
}

func (p *pulse) ask(path dbus.ObjectPath, method string, res any, args ...any) error {
	if !mayAsk[method] {
		return errors.New("not allowed: " + method)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c := p.conn.Object("org.PulseAudio1", path).CallWithContext(ctx, method, 0, args...)
	if res == nil {
		return c.Err
	}
	return c.Store(res)
}

func (p *pulse) get(path dbus.ObjectPath, iface, name string) (any, error) {
	var v dbus.Variant
	err := p.ask(path, props+".Get", &v, iface, name)
	return v.Value(), err
}

// pulseAddress asks the session bus where the sound service listens.
func pulseAddress() string {
	if a := os.Getenv("PULSE_DBUS_SERVER"); a != "" {
		return a
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return ""
	}
	defer bus.Close()
	v, err := bus.Object("org.PulseAudio1", "/org/pulseaudio/server_lookup1").GetProperty("org.PulseAudio.ServerLookup1.Address")
	if err != nil {
		return ""
	}
	a, _ := v.Value().(string)
	return a
}

func connectPulse(addr string, rec *recorder) (*pulse, chan arrived, error) {
	conn, err := dbus.Dial(addr)
	if err != nil {
		return nil, nil, err
	}
	if err := conn.Auth(nil); err != nil { // no Hello: there is no bus here
		conn.Close()
		return nil, nil, err
	}
	p := &pulse{conn: conn, rec: rec, sinks: map[dbus.ObjectPath]string{}}
	ch := make(chan *dbus.Signal, 1024)
	conn.Signal(ch)
	signals := stamp(rec, ch)
	for _, s := range listened {
		if err := p.ask(corePath, core+".ListenForSignal", nil, s, []dbus.ObjectPath{}); err != nil {
			conn.Close()
			return nil, nil, err
		}
	}
	return p, signals, nil
}

func (p *pulse) begin() {
	if err := p.ask(restorePath, restore+".GetEntryByName", &p.media, mediaRole); err != nil {
		p.rec.log("the media volume has no entry here")
	}
	if n, ok := p.readVolume(); ok {
		p.rec.setVolume(p.rec.now(), n, "at the start")
	}
	if v, err := p.get(volumesPath, volumes, "CallState"); err == nil {
		if s, ok := v.(string); ok {
			p.rec.setCall(p.rec.now(), s)
		}
	}
	if v, err := p.get(corePath, core, "Sinks"); err == nil {
		l, _ := v.([]dbus.ObjectPath)
		for _, o := range l {
			p.newSink(o)
		}
	}
}

func volumeOf(v any) (uint32, bool) {
	// a(uu): position and volume of each channel
	l, ok := v.([][]any)
	if !ok || len(l) == 0 || len(l[0]) < 2 {
		return 0, false
	}
	n, ok := l[0][1].(uint32)
	return n, ok
}

func (p *pulse) readVolume() (uint32, bool) {
	if p.media == "" {
		return 0, false
	}
	v, err := p.get(p.media, entry, "Volume")
	if err != nil {
		return 0, false
	}
	return volumeOf(v)
}

// sinkKind says what a sink is, without its name: that has the address of
// a Bluetooth device in it.
func sinkKind(name string) string {
	switch {
	case strings.HasPrefix(name, "bluez_sink."):
		return "Bluetooth"
	case strings.HasPrefix(name, "sink.sfeq_bt_"):
		return "Bluetooth equalizer"
	case strings.HasPrefix(name, "sink.sfeq"):
		return "equalizer"
	}
	return "other"
}

func (p *pulse) newSink(o dbus.ObjectPath) {
	name := ""
	if v, err := p.get(o, core+".Device", "Name"); err == nil {
		name, _ = v.(string)
	}
	p.sinks[o] = sinkKind(name)
}

// what State of a device says
const (
	running   = 0
	suspended = 2
)

func (p *pulse) sinkState(at time.Duration, o dbus.ObjectPath, state uint32) {
	kind, ok := p.sinks[o]
	if !ok {
		return // a source
	}
	word := "idle"
	switch state {
	case running:
		word = "plays"
		if strings.HasPrefix(kind, "Bluetooth") {
			p.rec.running(at)
		}
	case suspended:
		word = "asleep"
	}
	p.rec.log("%s output %s", kind, word)
}

type arrived struct {
	at  time.Duration
	sig *dbus.Signal
}

// stamp notes when each signal arrived. Handling one may take a while (a
// new output is asked for its name), and must not make the next look late.
func stamp(rec *recorder, ch chan *dbus.Signal) chan arrived {
	res := make(chan arrived, cap(ch))
	go func() {
		for s := range ch {
			res <- arrived{rec.now(), s}
		}
		close(res)
	}()
	return res
}

// follow handles the signals until the connection ends.
func (p *pulse) follow(ch chan arrived) {
	for a := range ch {
		p.signal(a.at, a.sig)
	}
}

func (p *pulse) signal(at time.Duration, s *dbus.Signal) {
	var first any
	if len(s.Body) > 0 {
		first = s.Body[0]
	}
	obj, _ := first.(dbus.ObjectPath)
	switch s.Name {
	case volumes + ".NotifyHighVolume":
		go p.sample(p.rec.changed(at))
	case volumes + ".StepsUpdated":
		if len(s.Body) > 1 {
			p.rec.log("volume bar: %v of %v", s.Body[1], first)
		}
	case volumes + ".CallStateChanged":
		if t, ok := first.(string); ok {
			p.rec.setCall(at, t)
		}
	case entry + ".VolumeUpdated":
		if n, ok := volumeOf(first); ok && s.Path == p.media {
			p.rec.setVolume(at, n, "signal")
		}
	case core + ".NewSink":
		p.newSink(obj)
		p.rec.log("new %s output", p.sinks[obj])
		if p.sinks[obj] == "Bluetooth" {
			time.AfterFunc(watched+time.Second, func() { p.rec.newBluetooth(at) })
		}
	case core + ".SinkRemoved":
		if p.sinks[obj] != "" {
			p.rec.log("%s output gone", p.sinks[obj])
		}
		delete(p.sinks, obj)
	case core + ".Device.StateUpdated":
		if n, ok := first.(uint32); ok {
			p.sinkState(at, s.Path, n)
		}
	}
}

// sample reads the media volume a few times after a change of output, to
// see when the sound service answers. What the volume is, its signals tell.
func (p *pulse) sample(c *change) {
	for _, d := range []time.Duration{0, 50, 100, 200, 300, 400, 600, 1000} {
		if w := c.at + d*time.Millisecond - p.rec.now(); w > 0 {
			time.Sleep(w)
		}
		asked := p.rec.now()
		if _, ok := p.readVolume(); ok {
			p.rec.answered(c, asked, p.rec.now())
		}
	}
	time.Sleep(max(0, c.at+watched-p.rec.now()))
	p.rec.finish(c)
}
