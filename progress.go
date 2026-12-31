package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (m machine) busy(what string) (w *wait, done func()) {
	return busy(string(m), string(m)+": "+what)
}

// progress says that a step of a build runs, and how fast it downloads. A slow server can
// take many minutes. Without a terminal it says so after 30 seconds, and then every minute.
func (m machine) progress(number, step string) (stop func()) {
	if !toErr.live {
		say(string(m), "%s %s", number, step)
	}
	w, end := m.busy(number + " " + step)
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(3 * time.Second)
		defer tick.Stop()
		start := time.Now()
		due := start.Add(30 * time.Second)
		got, up := m.received()
		speed := rate{bytes: got, at: start}
		image, size := "", int64(0)
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			address, got := m.download()
			if address != image { // it starts, ends, or changes to another server
				what := step
				if image = address; image != "" {
					what, size = "downloading its image", sizeOf(image)
					if m.windows() {
						what = "downloading its drivers"
					}
				}
				if w.is(string(m) + ": " + number + " " + what); !toErr.live {
					say(string(m), "%s %s", number, what)
				}
				speed, due = rate{bytes: got, at: time.Now()}, time.Now().Add(30*time.Second)
				continue
			}
			if !toErr.live && time.Now().Before(due) {
				continue
			}
			note := ""
			if image != "" {
				note = amount(got, size, speed.of(got))
			} else if up {
				if got, ok := m.received(); ok && speed.of(got) > 1e5 { // else it does not download now
					note = fmt.Sprintf("%.1f MB/s", speed.speed/1e6)
				}
			}
			if w.says(note); toErr.live {
				continue
			}
			if due = time.Now().Add(time.Minute); image != "" {
				say(string(m), "downloaded %s", note)
				continue
			}
			if note != "" {
				note = ", " + note
			}
			say(string(m), "still %s after %s%s", step, elapsed(time.Since(start)), note)
		}
	}()
	return func() { close(done); end() }
}

// A rate is how many bytes come in a second. A server sends unevenly, so the last seconds
// count only a part.
type rate struct {
	bytes int64
	at    time.Time
	speed float64
}

func (r *rate) of(bytes int64) float64 {
	now := float64(max(0, bytes-r.bytes)) / time.Since(r.at).Seconds()
	if r.speed > 0 {
		now = 0.7*r.speed + 0.3*now
	}
	*r = rate{bytes, time.Now(), now}
	return now
}

// amount says how much of a download is done. A server can hide its size, which is then 0.
func amount(got, size int64, speed float64) string {
	text := fmt.Sprintf("%.0f MB, %.1f MB/s", float64(got)/1e6, speed/1e6)
	if size <= 0 {
		return text
	}
	text = fmt.Sprintf("%.0f of %.0f MB, %.1f MB/s", float64(got)/1e6, float64(size)/1e6, speed/1e6)
	if speed > 0 {
		left := time.Duration(float64(size-got) / speed * float64(time.Second))
		if text += ", "; left > 2*time.Minute {
			text += fmt.Sprintf("%.0fm left", left.Minutes())
		} else {
			text += fmt.Sprintf("%s left", max(left.Round(10*time.Second), 10*time.Second))
		}
	}
	return text
}

// sizeOf asks a server for the size of a file.
func sizeOf(address string) int64 {
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ask, err := http.NewRequestWithContext(stop, http.MethodHead, address, nil)
	if err != nil {
		return 0
	}
	answer, err := http.DefaultClient.Do(ask)
	if err != nil {
		return 0
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return 0
	}
	return answer.ContentLength
}

// limaDownloads is the folder where Lima keeps the images that it downloads.
func limaDownloads() (string, error) {
	dir, err := os.UserCacheDir()
	return filepath.Join(dir, "lima", "download"), err
}

// download is what Lima downloads for the machine right now, and how many bytes it has.
func (m machine) download() (address string, got int64) {
	dir, err := limaDownloads()
	if err != nil {
		return "", 0
	}
	config, err := os.ReadFile(filepath.Join(m.dir(), "lima.yaml"))
	if err != nil {
		return "", 0
	}
	newest := time.Now().Add(-time.Minute) // an older one broke off
	parts, _ := filepath.Glob(filepath.Join(dir, "*", "*", "data.*"))
	for _, p := range parts {
		from, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "url"))
		if i, err := os.Stat(p); err == nil && i.ModTime().After(newest) && len(from) > 0 && bytes.Contains(config, from) {
			address, got, newest = string(from), i.Size(), i.ModTime()
		}
	}
	return address, got
}

// received is how many bytes reached the network card of a Linux machine.
func (m machine) received() (total int64, ok bool) {
	if m.windows() || !m.exists() {
		return 0, false
	}
	var out bytes.Buffer
	if err := m.ssh("cat /sys/class/net/e*/statistics/rx_bytes", nil, &out, io.Discard); err != nil {
		return 0, false
	}
	for _, card := range strings.Fields(out.String()) {
		n, err := strconv.ParseInt(card, 10, 64)
		if err != nil {
			return 0, false
		}
		total += n
	}
	return total, true
}

// firstBoot also downloads the image. It changes to Fedora's main server when a mirror is
// so slow that the download would take hours.
func (m machine) firstBoot(stop context.Context, options, limit, config string) error {
	slow, leave := context.WithCancel(stop)
	defer leave()
	done := make(chan struct{})
	go m.watchMirror(done, leave)
	err := m.bootUntil(slow, options, limit, "--name", string(m), config)
	close(done)
	if slow.Err() == nil || stop.Err() != nil {
		return err
	}
	file := filepath.Join(m.dir(), "lima.yaml")
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file, bytes.ReplaceAll(b, []byte(fedoraMirrors), []byte(fedoraMain)), 0o644); err != nil {
		return err
	}
	return m.boot(options, limit, string(m))
}

const (
	fedoraMirrors = "https://download.fedoraproject.org/" // sends you on to a mirror near you
	fedoraMain    = "https://dl.fedoraproject.org/"
	slowMirror    = 1e6 // bytes in a second, which is ten minutes for an image
)

// watchMirror calls leave when Fedora's main server is much faster than the mirror that
// Lima downloads from. A slow connection makes both slow, and it then stays.
func (m machine) watchMirror(done <-chan struct{}, leave func()) {
	every := 15 * time.Second
	for last := int64(0); ; {
		select {
		case <-done:
			return
		case <-time.After(every):
		}
		image, now := m.download()
		if image != "" && !strings.HasPrefix(image, fedoraMirrors) {
			return
		}
		speed := float64(now-last) / every.Seconds()
		known := last > 0 && now >= last
		if last = now; !known || speed >= slowMirror {
			continue
		}
		other := speedOf(fedoraMain + strings.TrimPrefix(image, fedoraMirrors))
		if again, _ := m.download(); again == image && other > 3*speed {
			say(string(m), "slow mirror (%.1f MB/s), changing to Fedora's main server", speed/1e6)
			leave()
			return
		}
		last, every = 0, 2*every // the measurement takes from the download too
	}
}

// speedOf is how many bytes a second a server sends.
func speedOf(address string) float64 {
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ask, err := http.NewRequestWithContext(stop, http.MethodGet, address, nil)
	if err != nil {
		return 0
	}
	start := time.Now()
	answer, err := http.DefaultClient.Do(ask)
	if err != nil {
		return 0
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return 0
	}
	n, _ := io.Copy(io.Discard, answer.Body)
	return float64(n) / time.Since(start).Seconds()
}
