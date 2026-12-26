package main

// The log, and what it says about each change of output.

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// The sound service keeps the music muted this long after a change of
	// output (unmute_delay in default_sailfish.pa) ...
	muted = 600 * time.Millisecond
	// ... and a volume set later than this would be too close to its end.
	limit = 400 * time.Millisecond
	// how long a change of output is watched
	watched = 2 * time.Second
	// a change of the volume up to then is told apart in the log
	watchedLong = 10 * time.Second
	// kept free in the log for its last lines
	reserve = 1024
)

var reAddr = regexp.MustCompile(`(?i)[0-9a-f]{2}([:_-][0-9a-f]{2}){5}`)

// the routes and states of the system that may be in the log
var words = map[string]bool{}

func init() {
	for _, w := range strings.Fields("speaker headphone headset lineout earpiece tvout null incompatible " +
		"bluetootha2dp bluetoothsco usbaudio usbheadset usbdevice speakerandheadphone speakerandheadset speakerandlineout " +
		"idle pending active broadcasting inactive ringing service") {
		words[w] = true
	}
}

// plain keeps those words and drops everything else: it could be a name.
func plain(s string) string {
	if words[s] {
		return s
	}
	return "other"
}

type recorder struct {
	sync.Mutex
	out     io.Writer
	left    int // bytes it may still write
	start   time.Time
	route   string // the output the route service names
	routeAt time.Duration
	volume  uint32
	volAt   time.Duration
	call    bool
	changes []*change
	missed  int // Bluetooth outputs that came without a change of output
}

// change is one change of output, as the sound service tells it.
type change struct {
	n        int
	at       time.Duration
	call     bool          // a call began or ended with it, or was running
	answered time.Duration // the last answer to a question asked within the limit, or the first one
	slowest  time.Duration // the longest wait for an answer
	later    int           // changes of the media volume after the mute: the volume keys, or not kept
	settled  time.Duration // the last change of the media volume that belongs to it
	sound    time.Duration // when a Bluetooth output began to play; -1 not
	from, to uint32
	done     bool
	result   string
}

func newRecorder(out io.Writer, max int) *recorder {
	return &recorder{out: out, left: max, start: time.Now()}
}

func (r *recorder) now() time.Duration { return time.Since(r.start) }

// say writes one line, as long as there is room; r is locked.
func (r *recorder) say(at time.Duration, format string, a ...any) { r.write(reserve, at, format, a...) }

func (r *recorder) write(keep int, at time.Duration, format string, a ...any) {
	l := fmt.Sprintf("%9.3f  %s\n", at.Seconds(), reAddr.ReplaceAllString(fmt.Sprintf(format, a...), "(address)"))
	if r.left-len(l) < keep {
		return
	}
	r.left -= len(l)
	_, _ = io.WriteString(r.out, l)
}

// end writes the last line, also when the log is full.
func (r *recorder) end(why string) {
	r.Lock()
	defer r.Unlock()
	r.write(0, r.now(), "%s", why)
}

func (r *recorder) log(format string, a ...any) {
	r.Lock()
	defer r.Unlock()
	r.say(r.now(), format, a...)
}

func (r *recorder) setRoute(at time.Duration, name string) {
	r.Lock()
	defer r.Unlock()
	r.route, r.routeAt = plain(name), at
	r.say(at, "route service: %s", r.route)
}

func (r *recorder) setCall(at time.Duration, state string) {
	r.Lock()
	defer r.Unlock()
	r.call = state != "inactive"
	for _, c := range r.changes {
		// the sound service sends the same signal for a call, just before
		if !c.done && at-c.at < 100*time.Millisecond {
			c.call = true
		}
	}
	r.say(at, "call: %s", plain(state))
}

// setVolume takes the media volume, told by a signal (or read at the start).
func (r *recorder) setVolume(at time.Duration, v uint32, how string) {
	r.Lock()
	defer r.Unlock()
	if v == r.volume {
		return
	}
	for _, c := range r.changes {
		switch {
		case c.done || at < c.at:
		case at-c.at < muted:
			c.settled, c.to = at-c.at, v
		default:
			c.later++
		}
	}
	after := ""
	if n := len(r.changes); n > 0 {
		if d := at - r.changes[n-1].at; d >= muted && d < watchedLong {
			after = fmt.Sprintf(", %d ms after change %d: the volume keys, or not kept", d.Milliseconds(), n)
		}
	}
	r.say(at, "media volume: %d -> %d (%s)%s", r.volume, v, how, after)
	r.volume, r.volAt = v, at
}

// changed: the sound service changed its output.
func (r *recorder) changed(at time.Duration) *change {
	r.Lock()
	defer r.Unlock()
	for _, o := range r.changes {
		if !o.done {
			// what follows belongs to the new one
			o.done, o.result = true, "followed by another change, not counted"
			r.say(at, "=> change %d: %s", o.n, o.result)
		}
	}
	c := &change{n: len(r.changes) + 1, at: at, call: r.call, answered: -1, sound: -1, from: r.volume, to: r.volume}
	r.changes = append(r.changes, c)
	r.say(at, "sound service: change %d of output or call", c.n)
	return c
}

// answered: a question asked at one time got its answer at another. A
// volume could be set at any moment within the limit, so the slowest of
// those answers counts, not the first.
func (r *recorder) answered(c *change, asked, at time.Duration) {
	r.Lock()
	defer r.Unlock()
	c.slowest = max(c.slowest, at-asked)
	if c.answered < 0 || asked-c.at <= limit {
		c.answered = max(c.answered, at-c.at)
	}
}

// newBluetooth: a Bluetooth output appeared a while ago. Without a change of
// output around it (from one Bluetooth device straight to another) the
// music is not muted at all, and its own volume could not be set unheard.
func (r *recorder) newBluetooth(at time.Duration) {
	r.Lock()
	defer r.Unlock()
	for _, c := range r.changes {
		if d := c.at - at; d > -watched && d < watched {
			return
		}
	}
	r.missed++
	r.say(at, "=> a Bluetooth output without a change of output: no muted time")
}

// running: a Bluetooth output begins to play.
func (r *recorder) running(at time.Duration) {
	r.Lock()
	defer r.Unlock()
	for _, c := range r.changes {
		if !c.done && c.sound < 0 && at >= c.at {
			c.sound = at - c.at
		}
	}
}

// ready is the earliest moment a volume could have been set for good.
func (c *change) ready() time.Duration { return max(c.answered, c.settled) }

func (c *change) verdict(route string) string {
	switch {
	case route == "":
		return "route unknown, not counted"
	case !strings.HasPrefix(route, "bluetootha2dp"):
		return "not Bluetooth music"
	case c.call:
		return "with a call, not counted"
	case c.answered < 0:
		return "TOO LATE (no answer)"
	case c.ready() <= limit:
		return "IN TIME"
	}
	return "TOO LATE"
}

// finish sums a change up.
func (r *recorder) finish(c *change) {
	r.Lock()
	defer r.Unlock()
	if c.done {
		return
	}
	c.done, c.result = true, c.verdict(r.route)
	sound := "not yet"
	if c.sound >= 0 {
		sound = fmt.Sprintf("after %d ms", c.sound.Milliseconds())
	}
	r.say(r.now(), "=> change %d: %s, route service %+d ms, volume %d -> %d settled after %d ms, answer after %d ms (longest wait %d ms), later volume changes %d, Bluetooth plays %s: %s",
		c.n, r.route, (r.routeAt - c.at).Milliseconds(), c.from, c.to, c.settled.Milliseconds(), c.answered.Milliseconds(), c.slowest.Milliseconds(), c.later, sound, c.result)
}

// total counts the changes to Bluetooth music.
func (r *recorder) total() {
	r.Lock()
	defer r.Unlock()
	in, late, unknown := 0, 0, 0
	slowest := time.Duration(0)
	for _, c := range r.changes {
		switch {
		case strings.HasPrefix(c.result, "IN TIME"):
			in++
		case strings.HasPrefix(c.result, "TOO LATE"):
			late++
		case strings.HasPrefix(c.result, "route unknown"):
			unknown++
			continue
		default:
			continue
		}
		slowest = max(slowest, c.ready())
	}
	r.write(0, r.now(), "TOTAL: %d changes to Bluetooth music in time, %d too late, slowest %d ms (limit %d ms); %d Bluetooth outputs without a muted time, %d changes with an unknown route",
		in, late, slowest.Milliseconds(), limit.Milliseconds(), r.missed, unknown)
}
