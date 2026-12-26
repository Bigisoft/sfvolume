// sfvolume-timing: a test for one question. When Bluetooth headphones
// connect, how soon after the sound service changed its output could their
// own volume be set, and is the music still muted then?
//
// It listens, reads the media volume and writes a log. It changes nothing,
// writes no address and no name, and ends by itself.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	minutes := flag.Float64("minutes", 30, "how long to listen")
	path := flag.String("log", filepath.Join(cache, "sfvolume-timing.log"), "the log")
	flag.Parse()
	_ = os.MkdirAll(filepath.Dir(*path), 0700)
	f, err := os.OpenFile(*path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sfvolume-timing: the log cannot be written")
		os.Exit(1)
	}
	rec := newRecorder(f, 1<<20)
	end := time.After(time.Duration(*minutes * float64(time.Minute)))
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	rec.log("started %s for %g minutes; seconds since the start; limit %d ms of %d ms muted",
		rec.start.Format("2006-01-02 15:04:05"), *minutes, limit.Milliseconds(), muted.Milliseconds())
	go watchSystem(rec)
	go watchPulse(rec)
	select {
	case <-end:
		rec.total()
		rec.end("ended by itself")
	case <-stop:
		rec.total()
		rec.end("stopped")
	}
	_ = f.Close()
}

// watchPulse listens to the sound service, also when it starts again.
func watchPulse(rec *recorder) {
	told := false
	for {
		p, ch, err := connectPulse(pulseAddress(), rec)
		if err != nil {
			if !told {
				rec.log("the sound service does not answer")
			}
			told = true
			time.Sleep(2 * time.Second)
			continue
		}
		told = false
		p.begin()
		rec.log("listening")
		p.follow(ch)
		_ = p.conn.Close()
		rec.log("the sound service went away")
		time.Sleep(time.Second)
	}
}
