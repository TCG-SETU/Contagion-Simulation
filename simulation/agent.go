package simulation

import (
	"image/color"
	"math/rand/v2"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/colornames"
)

type HealthState int

const (
	StateHealthy HealthState = iota
	StateInfectious
	StateInfected
	StateImmune
	StateDead
)

type TravelMode int

const (
	Local     TravelMode = iota // wandering around home
	Outbound                    // heading to another town
	Visiting                    // wandering around the destination
	Returning                   // heading home
)

type Agent struct {
	id              int32
	x, y            int
	state           HealthState
	timesInfected   int
	contagiousTimer int
	infectionTimer  int

	home      int // index into g.towns
	dest      int
	mode      TravelMode
	stayTimer int
}

// anchor selects the town used as the agent’s movement reference so travelling agents
// head toward their destination while others remain tied to home.
func (a *Agent) anchor(w *World) Town {
	if a.mode == Outbound || a.mode == Visiting {
		return w.towns[a.dest]
	}
	return w.towns[a.home]
}

// inTown uses squared distance to avoid a square-root calculation when checking whether an agent has reached a town.
func (a *Agent) inTown(t Town) bool {
	dx, dy := a.x-t.cx, a.y-t.cy
	return dx*dx+dy*dy <= int(t.radius*t.radius)
}

// updateTravel controls travel transitions so agents follow a consistent journey from home to a destination and back.
func (a *Agent) updateTravel(w *World, rng *rand.Rand) {
	switch a.mode {

	case Local:
		if rng.Float64() >= travelChance {
			return
		}
		if a.isInfected() && rng.Float64() < infectedTravelBan {
			return
		}
		a.dest = rng.IntN(len(w.towns) - 1)
		if a.dest >= a.home { // pick any town except home
			a.dest++
		}
		a.mode = Outbound
	case Outbound:
		if a.inTown(w.towns[a.dest]) {
			a.mode = Visiting
			a.stayTimer = stayDuration/2 + rng.IntN(stayDuration)
		}
	case Visiting:
		a.stayTimer--
		if a.stayTimer <= 0 {
			a.mode = Returning
		}
	case Returning:
		if a.inTown(w.towns[a.home]) {
			a.mode = Local
		}
	}
}

// flowStep moves agents towards their destination by following the flow field, helping them find an efficient path while avoiding blocked or occupied cells.
func (a *Agent) flowStep(w *World, town int, rng *rand.Rand) (int, int) {
	field := w.towns[town].flowField
	current := field[a.y*w.m.mw+a.x]
	// at the target or unreachable cell, skip
	if current < 0 {
		return 0, 0
	}
	bestDX, bestDY := 0, 0
	best := current // best direction

	for _, d := range directions {
		if !w.m.canStep(a.x, a.y, d[0], d[1]) {
			continue
		}
		nx, ny := a.x+d[0], a.y+d[1]
		nd := field[ny*w.m.mw+nx]

		// invalid / occupied square
		if nd < 0 || w.grid[ny*w.w+nx] != emptyCell {
			continue
		}
		// compare with previous best dir
		if nd < best || (nd == best && best < current && rng.IntN(2) == 0) {
			best, bestDX, bestDY = nd, d[0], d[1]
		}
	}
	return bestDX, bestDY
}

// wander combines random movement with directional guidance so agents explore towns without losing their route between them.
func (a *Agent) wander(w *World, rng *rand.Rand) (int, int) {
	dx, dy := rng.IntN(3)-1, rng.IntN(3)-1

	switch a.mode {
	case Outbound, Returning:
		if rng.Float64() < 0.8 {
			target := a.home
			if a.mode == Outbound {
				target = a.dest
			}
			if fx, fy := a.flowStep(w, target, rng); fx != 0 || fy != 0 {
				return fx, fy
			}
		}
	default: // Local, Visiting
		if !a.inTown(a.anchor(w)) {
			town := a.home
			if a.mode == Visiting {
				town = a.dest
			}
			if fx, fy := a.flowStep(w, town, rng); fx != 0 || fy != 0 {
				return fx, fy
			}
		}
	}
	return dx, dy
}

// attemptInfection checks the eight surrounding gird positions for possible infectious.
// It also updates the agent's infection timers and health states.
func (a *Agent) attemptInfection(w *World, c *Counts, rng *rand.Rand) {
	// checks all neighbouring positions.
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			if dx != 0 || dy != 0 {
				checkDirection(w, a.x+dx, a.y+dy, c, rng)
			}
		}
	}
	a.handleInfectionTimer(w, c, rng)
}

// attemptInfection checks neighbouring cells because infection can only spread through nearby agents, then advances the current agent’s infection timeline.
func (a *Agent) handleInfectionTimer(w *World, c *Counts, rng *rand.Rand) {
	if a.state == StateInfectious {
		a.contagiousTimer--
		if a.contagiousTimer <= 0 {
			a.contagiousTimer = 0
			a.state = StateInfected
			c.Infected++
			c.Infectious--
		}
		return
	}

	// Roll death check
	chance := rng.Float64()
	if chance < w.deathChance {
		a.state = StateDead
		c.Dead++
		c.Infected--
		return
	}
	a.infectionTimer--
	if a.infectionTimer <= 0 {
		a.timesInfected++
		if a.timesInfected >= 2 {
			a.state = StateImmune
			c.Immune++
		} else {
			a.state = StateHealthy
			c.Healthy++
		}
		c.Infected--
	}
}

// Draw skips agents outside the camera view to avoid spending time rendering objects the player cannot see.
func (a *Agent) Draw(screen *ebiten.Image, camera *Camera) {
	if !camera.Visible(float32(a.x), float32(a.y), 1) {
		return
	}
	colour := color.RGBA{}
	if a.state == StateInfected {
		colour = colornames.Red
	} else if a.state == StateDead {
		colour = colornames.Darkgrey
	} else if a.state == StateImmune {
		colour = colornames.Cyan
	} else if a.state == StateInfectious {
		colour = colornames.Orange
	} else {
		colour = colornames.Lightgreen
	}
	sx, sy := camera.WorldToScreen(float32(a.x), float32(a.y))
	size := max(camera.Zoom, 0.5)
	vector.StrokeRect(screen, sx, sy, size, size, size, colour, false)

}

// checkDirection rejects invalid or unsuitable grid cells before applying the infection probability,
// preventing infection from spreading through empty or non-healthy positions.
func checkDirection(w *World, x int, y int, c *Counts, rng *rand.Rand) {
	if x < 0 || x >= w.w || y < 0 || y >= w.h {
		return
	}

	targetID := w.grid[y*w.w+x]
	if targetID == emptyCell {
		return
	}
	target := &w.agents[targetID]
	if target.state != StateHealthy {
		return
	}
	shouldInfect := rng.Float64() < w.infectionChance
	if shouldInfect {
		target.state = StateInfectious
		target.infectionTimer = w.infectionDuration
		target.contagiousTimer = contagiousTimer

		c.Infectious++
		c.Healthy--
	}
}

// isInfected provides one consistent check for the infected state so travel decisions and other behaviour use the same definition.
func (a *Agent) isInfected() bool {
	return a.state == StateInfected
}
