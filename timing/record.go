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
)

var reAddr = regexp.MustCompile(`(?i)[0-9a-f]{2}([:_-][0-9a-f]{2}){5}`)

// plain keeps a word of the system's own (a route, a state) and drops
// anything that could be a name.
func plain(s string) string {
	if len(s) > 32 || strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789") != "" {
		return "other"
	}
	return s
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
}

// change is one change of output, as the sound service tells it.
type change struct {
	n        int
	at       time.Duration
	call     bool          // a call began or ended with it, or was running
	answered time.Duration // the first question after it was answered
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

// say writes one line; r is locked.
func (r *recorder) say(at time.Duration, format string, a ...any) {
	l := fmt.Sprintf("%9.3f  %s\n", at.Seconds(), reAddr.ReplaceAllString(fmt.Sprintf(format, a...), "(address)"))
	if r.left -= len(l); r.left < 0 {
		return
	}
	_, _ = io.WriteString(r.out, l)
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

// setVolume takes the media volume, told by a signal or read.
func (r *recorder) setVolume(at time.Duration, v uint32, how string) {
	r.Lock()
	defer r.Unlock()
	if v == r.volume {
		return
	}
	for _, c := range r.changes {
		if !c.done && at >= c.at {
			c.settled, c.to = at-c.at, v
		}
	}
	r.say(at, "media volume: %d -> %d (%s)", r.volume, v, how)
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

func (r *recorder) answered(c *change, at time.Duration) {
	r.Lock()
	defer r.Unlock()
	if c.answered < 0 {
		c.answered = at - c.at
	}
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
	case !strings.HasPrefix(route, "bluetootha2dp"):
		return "not Bluetooth music"
	case c.answered < 0:
		return "TOO LATE (no answer)"
	case c.call:
		return "with a call, not counted"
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
	r.say(r.now(), "=> change %d: %s, route service %+d ms, volume %d -> %d settled after %d ms, answer after %d ms, Bluetooth plays %s: %s",
		c.n, r.route, (r.routeAt - c.at).Milliseconds(), c.from, c.to, c.settled.Milliseconds(), c.answered.Milliseconds(), sound, c.result)
}

// total counts the changes to Bluetooth music.
func (r *recorder) total() {
	r.Lock()
	defer r.Unlock()
	in, late := 0, 0
	slowest := time.Duration(0)
	for _, c := range r.changes {
		switch {
		case strings.HasPrefix(c.result, "IN TIME"):
			in++
		case strings.HasPrefix(c.result, "TOO LATE"):
			late++
		default:
			continue
		}
		slowest = max(slowest, c.ready())
	}
	r.say(r.now(), "TOTAL: %d changes to Bluetooth music in time, %d too late, slowest %d ms (limit %d ms)", in, late, slowest.Milliseconds(), limit.Milliseconds())
}
