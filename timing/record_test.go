package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const ms = time.Millisecond

func TestVerdicts(t *testing.T) {
	for _, c := range []struct {
		name, route string
		run         func(r *recorder) *change
		want        string
	}{
		{"music", "bluetootha2dp", func(r *recorder) *change {
			c := r.changed(1000 * ms)
			r.setVolume(1005*ms, 200, "signal")
			r.answered(c, 1030*ms)
			r.running(1300 * ms)
			return c
		}, "IN TIME"},
		{"the volume settles late", "bluetootha2dp", func(r *recorder) *change {
			c := r.changed(1000 * ms)
			r.answered(c, 1030*ms)
			r.setVolume(1450*ms, 200, "signal")
			return c
		}, "TOO LATE"},
		{"a slow answer", "bluetootha2dp", func(r *recorder) *change {
			c := r.changed(1000 * ms)
			r.answered(c, 1401*ms)
			return c
		}, "TOO LATE"},
		{"no answer", "bluetootha2dp", func(r *recorder) *change { return r.changed(1000 * ms) }, "TOO LATE (no answer)"},
		{"the speaker", "speaker", func(r *recorder) *change { return r.changed(1000 * ms) }, "not Bluetooth music"},
		{"a call", "bluetootha2dp", func(r *recorder) *change {
			c := r.changed(1000 * ms)
			r.answered(c, 1010*ms)
			r.setCall(1002*ms, "active")
			return c
		}, "with a call, not counted"},
		{"two in a row", "bluetootha2dp", func(r *recorder) *change {
			c := r.changed(1000 * ms)
			r.answered(c, 1010*ms)
			r.changed(1200 * ms)
			r.setVolume(1700*ms, 200, "signal")
			return c
		}, "followed by another change, not counted"},
	} {
		var b bytes.Buffer
		r := newRecorder(&b, 1<<20)
		r.setVolume(0, 100, "at the start")
		r.setRoute(900*ms, c.route)
		ch := c.run(r)
		r.finish(ch)
		if ch.result != c.want {
			t.Errorf("%s: %q, want %q\n%s", c.name, ch.result, c.want, b.String())
		}
	}
}

func TestTotal(t *testing.T) {
	var b bytes.Buffer
	r := newRecorder(&b, 1<<20)
	r.setRoute(0, "bluetootha2dp")
	for i, d := range []time.Duration{20, 90, 700} {
		c := r.changed(time.Duration(i) * 5 * time.Second)
		r.answered(c, c.at+d*ms)
		r.finish(c)
	}
	r.total()
	if !strings.Contains(b.String(), "TOTAL: 2 changes to Bluetooth music in time, 1 too late, slowest 700 ms") {
		t.Error(b.String())
	}
}

func TestNothingPersonalInTheLog(t *testing.T) {
	const addr = "00_11_22_AA_BB_CC"
	var b bytes.Buffer
	r := newRecorder(&b, 1<<20)
	s := &system{rec: r, devices: map[string]int{}}
	v := dbus.MakeVariant
	path := dbus.ObjectPath("/org/bluez/hci0/dev_" + addr)
	for _, sig := range []*dbus.Signal{
		{Name: props + ".PropertiesChanged", Path: path, Body: []any{"org.bluez.Device1", map[string]dbus.Variant{"Connected": v(true), "Alias": v("Test Buds")}}},
		{Name: props + ".PropertiesChanged", Path: path + "/fd1", Body: []any{"org.bluez.MediaTransport1", map[string]dbus.Variant{"State": v("active")}}},
		{Name: props + ".PropertiesChanged", Path: "/org/bluez/hci0/dev_00_11_22_DD_EE_FF", Body: []any{"org.bluez.Device1", map[string]dbus.Variant{"Connected": v(false)}}},
		{Name: routes + ".AudioRouteChanged", Body: []any{"Test Buds", uint32(1)}},
		{Name: routes + ".AudioRouteChanged", Body: []any{"microphone", uint32(2)}},
		{Name: routes + ".AudioRouteChanged", Body: nil},
	} {
		s.signal(sig)
	}
	r.log("sink bluez_sink.%s and 00:11:22:aa:bb:cc", addr)
	out := b.String()
	for _, w := range []string{"Buds", "AA_BB", "DD_EE", "aa:bb", "microphone"} {
		if strings.Contains(out, w) {
			t.Errorf("%s is in the log:\n%s", w, out)
		}
	}
	for _, w := range []string{"device 1: connected", "device 1: music channel active", "device 2: disconnected", "route service: other"} {
		if !strings.Contains(out, w) {
			t.Errorf("%s is missing:\n%s", w, out)
		}
	}
	if k := sinkKind("bluez_sink." + addr + ".a2dp_sink"); k != "Bluetooth" {
		t.Error(k)
	}
}

func TestLogEnds(t *testing.T) {
	var b bytes.Buffer
	r := newRecorder(&b, 100)
	for i := 0; i < 50; i++ {
		r.log("line")
	}
	if b.Len() > 100 {
		t.Errorf("%d bytes", b.Len())
	}
}

func TestOnlyAsks(t *testing.T) {
	p := &pulse{} // without a connection: what is refused never reaches it
	for _, m := range []string{props + ".Set", restore + ".AddEntry", entry + ".Remove", core + ".Exit", core + ".LoadModule"} {
		if err := p.ask(corePath, m, nil); err == nil {
			t.Errorf("%s was let through", m)
		}
	}
	for m := range mayAsk {
		if strings.HasSuffix(m, ".Set") {
			t.Error(m)
		}
	}
}
