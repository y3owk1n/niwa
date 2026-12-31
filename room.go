package main

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// idle is how long nobody used a machine that niwa check may turn off.
const idle = time.Hour

// A room holds the machines that run at the same time. All of them together get
// half of this computer's memory, and there are never more than three.
type room struct {
	sync.Mutex
	left        sync.Cond
	size, taken int // GB
	machines    int
	waiting     int
}

func newRoom() *room {
	r := &room{size: 16}
	if bytes, err := hostMemory(); err == nil {
		r.size = int(bytes >> 30 / 2)
	}
	r.left.L = r
	return r
}

// share leaves the memory of the other running machines to them. When the need, in GB,
// then does not fit, it first turns off those that are idle, the longest one first.
func (r *room) share(need int, own []string) error {
	names, state, err := status()
	if err != nil {
		return err
	}
	names = slices.DeleteFunc(names, func(m machine) bool { return state[m] != "Running" || slices.Contains(own, string(m)) })
	last := map[machine]time.Time{}
	for _, m := range names {
		last[m] = m.lastUse()
		r.size -= m.guest().memory()
	}
	slices.SortFunc(names, func(a, b machine) int { return last[a].Compare(last[b]) })
	var stay []string
	for _, m := range names {
		if unlock, err := m.tryLock(); err == nil {
			if need > r.size && time.Since(last[m]) > idle && m.discard() == nil {
				say(string(m), "turned off to free its memory, nobody used it for an hour")
				r.size += m.guest().memory()
				unlock()
				continue
			}
			unlock()
		}
		stay = append(stay, string(m))
	}
	if len(own) > 1 && len(stay) > 0 && need > r.size {
		say("", "fewer machines run at the same time, because these are on too: %s", strings.Join(stay, ", "))
	}
	return nil
}

func (r *room) fits(gb int) bool { return r.machines < 3 && r.taken+gb <= r.size }

// enter waits until the machine fits. One that never fits runs alone.
func (r *room) enter(gb int) (leave func()) {
	r.Lock()
	defer r.Unlock()
	r.waiting++
	for r.machines > 0 && !r.fits(gb) {
		r.left.Wait()
	}
	r.waiting--
	return r.add(gb)
}

// tryEnter is enter for a machine that only makes the checks faster. It returns nil when
// there is no room now, or when another machine waits for it.
func (r *room) tryEnter(gb int) (leave func()) {
	r.Lock()
	defer r.Unlock()
	if r.waiting > 0 || !r.fits(gb) {
		return nil
	}
	return r.add(gb)
}

func (r *room) add(gb int) (leave func()) {
	r.machines++
	r.taken += gb
	return func() {
		r.Lock()
		defer r.Unlock()
		r.machines--
		r.taken -= gb
		r.left.Broadcast()
	}
}
