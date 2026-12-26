package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

type safeBuffer struct {
	sync.Mutex
	b bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.Lock()
	defer s.Unlock()
	return s.b.Write(p)
}

func (s *safeBuffer) String() string {
	s.Lock()
	defer s.Unlock()
	return s.b.String()
}

// Against a real sound service (CI starts one with its D-Bus module): it
// answers, sends its signals, and its volumes stay as they were.
func TestRealPulse(t *testing.T) {
	addr := os.Getenv("PULSE_DBUS_SERVER")
	if addr == "" {
		t.Skip("PULSE_DBUS_SERVER is not set")
	}
	var b safeBuffer
	r := newRecorder(&b, 1<<20)
	p, ch, err := connectPulse(addr, r)
	if err != nil {
		t.Fatal(err)
	}
	defer p.conn.Close()
	pactl := func(a ...string) string {
		out, err := exec.Command("pactl", a...).Output()
		if err != nil {
			t.Fatalf("pactl %v: %v", a, err)
		}
		return strings.TrimSpace(string(out))
	}
	// the phone has this entry; here the test makes it
	type channel struct{ Position, Volume uint32 }
	if err := p.conn.Object("org.PulseAudio1", restorePath).Call(restore+".AddEntry", 0,
		mediaRole, "", []channel{{0, 20000}}, false, false).Err; err != nil {
		t.Fatal(err)
	}
	p.begin()
	if len(p.sinks) == 0 {
		t.Fatal("no outputs seen")
	}
	if _, ok := p.readVolume(); !ok {
		t.Fatal("the media volume could not be read")
	}
	volumesNow := func() string {
		var l []string
		for _, line := range strings.Split(pactl("list", "sinks"), "\n") {
			if strings.Contains(line, "Volume:") || strings.Contains(line, "Mute:") || strings.Contains(line, "Name:") {
				l = append(l, line)
			}
		}
		v, err := p.get(p.media, entry, "Volume")
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(strings.Join(l, "\n"), v)
	}
	before := volumesNow()
	go p.follow(ch)
	id := pactl("load-module", "module-null-sink", "sink_name=bluez_sink.00_11_22_AA_BB_CC.a2dp_sink")
	time.Sleep(300 * time.Millisecond)
	c := r.changed(r.now())
	play := exec.Command("pacat", "--playback", "--raw", "--device=bluez_sink.00_11_22_AA_BB_CC.a2dp_sink", "/dev/zero")
	if err := play.Start(); err != nil {
		t.Fatal(err)
	}
	p.sample(c)
	_ = play.Process.Kill()
	_ = play.Wait()
	pactl("unload-module", id)
	time.Sleep(300 * time.Millisecond)
	out := b.String()
	t.Log("\n" + out)
	for _, w := range []string{"media volume: 0 -> 20000", "new Bluetooth output", "Bluetooth output plays", "Bluetooth output gone", "Bluetooth plays after"} {
		if !strings.Contains(out, w) {
			t.Errorf("%q is missing", w)
		}
	}
	if strings.Contains(out, "AA_BB") {
		t.Error("an address in the log")
	}
	if after := volumesNow(); after != before {
		t.Errorf("a volume changed:\n%s\n%s", before, after)
	}
}
