package main

import (
	"math"
	"math/rand/v2"
	"runtime"
	"sync"
	"sync/atomic"
)

type Stepper interface {
	Step(w *World)
}

func NewStepper(mode string, workers int) Stepper {
	switch mode {
	case "serial":
		return &SerialStepper{}
	case "parallel":
		return newParallelStepper(workers)
	}
	panic("unknown mode: " + mode)
}

// SerialStepper advances the simulation on a single goroutine without
// tile partitioning, intent buffers, or atomic cell claims.
type SerialStepper struct{}

func (s *SerialStepper) Step(w *World) {
	// Ensure parallel danger map isn't stale if modes were swapped.
	w.danger = nil

	for i := range w.agents {
		agent := &w.agents[i]
		if agent.state == StateDead {
			continue
		}

		xStep, yStep := w.rng.IntN(3)-1, w.rng.IntN(3)-1
		if agent.state == StateInfected {
			if targetX, targetY, found := agent.find(w); found {
				xStep = locationToDirection(targetX, agent.x, RIGHT, LEFT)
				yStep = locationToDirection(targetY, agent.y, DOWN, UP)
			}
		} else if agent.state == StateHealthy {
			if bestX, bestY, found := agent.escape(w); found {
				xStep = locationToDirection(bestX, agent.x, RIGHT, LEFT)
				yStep = locationToDirection(bestY, agent.y, DOWN, UP)
			}
		}

		newX, newY := clampBorders(agent.x+xStep, agent.y+yStep, w.w, w.h)
		targetCell := newY*w.w + newX
		if w.grid[targetCell] == emptyCell {
			w.grid[agent.y*w.w+agent.x] = emptyCell
			agent.x, agent.y = newX, newY
			w.grid[targetCell] = int32(i)
		}

		if agent.state == StateInfected {
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					if dx == 0 && dy == 0 {
						continue
					}
					nx, ny := agent.x+dx, agent.y+dy
					if nx < 0 || nx >= w.w || ny < 0 || ny >= w.h {
						continue
					}
					targetID := w.grid[ny*w.w+nx]
					if targetID != emptyCell && w.agents[targetID].state == StateHealthy && w.rng.Float64() < w.infectionChance {
						w.agents[targetID].state = StateInfected
						w.agents[targetID].infectionTimer = w.infectionDuration
					}
				}
			}

			if w.rng.Float64() < w.deathChance {
				agent.state = StateDead
			} else if agent.infectionTimer--; agent.infectionTimer <= 0 {
				agent.timesInfected++
				if agent.timesInfected >= 5 {
					agent.state = StateImmune
				} else {
					agent.state = StateHealthy
				}
			}
		}
	}

	var total Counts
	for i := range w.agents {
		switch w.agents[i].state {
		case StateHealthy:
			total.Healthy++
		case StateInfected:
			total.Infected++
		case StateDead:
			total.Dead++
		case StateImmune:
			total.Immune++
		default:
			panic("unhandled default case")
		}
	}
	w.counts = total
	w.infectedCountNow = total.Infected
}

// ParallelStepper runs the two-phase parallel tile planner and atomic apply merge.
type ParallelStepper struct {
	workers       int
	intents       []stepIntent
	claims        []atomic.Int32
	danger        []uint16
	infectedIDs   []int32
	tiles         []tileWork
	work          []tileWork
	partialCounts []Counts
}

func newParallelStepper(workers int) *ParallelStepper {
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	return &ParallelStepper{
		workers:       workers,
		partialCounts: make([]Counts, workers),
	}
}

func (p *ParallelStepper) ensureBuffers(w *World) {
	gridLen := w.w * w.h
	if len(p.claims) != gridLen {
		p.claims = make([]atomic.Int32, gridLen)
		for i := range p.claims {
			p.claims[i].Store(math.MaxInt32)
		}
		p.danger = make([]uint16, gridLen)
	}
	if len(p.intents) != len(w.agents) {
		p.intents = make([]stepIntent, len(w.agents))
		p.infectedIDs = make([]int32, 0, len(w.agents))
	}

	tilesAcross := (w.w + tileSize - 1) / tileSize
	tilesDown := (w.h + tileSize - 1) / tileSize
	totalTiles := tilesAcross * tilesDown
	if len(p.tiles) != totalTiles {
		p.tiles = make([]tileWork, totalTiles)
		p.work = make([]tileWork, 0, totalTiles)
	}
}

func (p *ParallelStepper) Step(w *World) {
	p.ensureBuffers(w)
	p.prepareStep(w)

	if len(p.work) > 0 {
		var nextTile atomic.Int32
		workerCount := min(p.workers, len(p.work))
		var wait sync.WaitGroup
		for range workerCount {
			wait.Add(1)
			go func() {
				defer wait.Done()
				for {
					idx := int(nextTile.Add(1)) - 1
					if idx >= len(p.work) {
						return
					}
					p.planTile(w, p.work[idx])
				}
			}()
		}
		wait.Wait()
	}

	p.applyIntents(w)
}

func (p *ParallelStepper) prepareStep(w *World) {
	tilesAcross := (w.w + tileSize - 1) / tileSize
	for i := range p.tiles {
		p.tiles[i].agents = p.tiles[i].agents[:0]
	}
	p.infectedIDs = p.infectedIDs[:0]

	for i := range w.agents {
		state := w.agents[i].state
		if state == StateDead {
			continue
		}
		if state == StateInfected {
			p.infectedIDs = append(p.infectedIDs, int32(i))
		}
		index := (w.agents[i].y/tileSize)*tilesAcross + w.agents[i].x/tileSize
		p.tiles[index].agents = append(p.tiles[index].agents, int32(i))
	}

	clear(p.danger)
	for _, id := range p.infectedIDs {
		ax, ay := w.agents[id].x, w.agents[id].y
		minX, maxX := max(0, ax-3), min(w.w-1, ax+3)
		minY, maxY := max(0, ay-3), min(w.h-1, ay+3)
		for ny := minY; ny <= maxY; ny++ {
			row := ny * w.w
			for nx := minX; nx <= maxX; nx++ {
				p.danger[row+nx]++
			}
		}
	}
	w.danger = p.danger

	p.work = p.work[:0]
	for i := range p.tiles {
		if len(p.tiles[i].agents) == 0 {
			continue
		}
		p.tiles[i].seed = w.rng.Uint64()
		p.work = append(p.work, p.tiles[i])
	}
}

func (p *ParallelStepper) planTile(w *World, tile tileWork) {
	rng := rand.New(rand.NewPCG(tile.seed, 0))
	for _, index := range tile.agents {
		agent := &w.agents[index]
		intent := stepIntent{
			moveX:             agent.x,
			moveY:             agent.y,
			nextState:         agent.state,
			nextTimer:         agent.infectionTimer,
			nextTimesInfected: agent.timesInfected,
		}

		xStep, yStep := rng.IntN(3)-1, rng.IntN(3)-1
		if agent.state == StateInfected {
			if targetX, targetY, found := agent.find(w); found {
				xStep = locationToDirection(targetX, agent.x, RIGHT, LEFT)
				yStep = locationToDirection(targetY, agent.y, DOWN, UP)
			}
		} else if agent.state == StateHealthy {
			if bestX, bestY, found := agent.escape(w); found {
				xStep = locationToDirection(bestX, agent.x, RIGHT, LEFT)
				yStep = locationToDirection(bestY, agent.y, DOWN, UP)
			}
		}
		intent.moveX, intent.moveY = clampBorders(agent.x+xStep, agent.y+yStep, w.w, w.h)

		if agent.state == StateInfected {
			if rng.Float64() < w.deathChance {
				intent.nextState = StateDead
			} else if intent.nextTimer--; intent.nextTimer <= 0 {
				intent.nextTimesInfected++
				if intent.nextTimesInfected >= 5 {
					intent.nextState = StateImmune
				} else {
					intent.nextState = StateHealthy
				}
			}
		} else if agent.state == StateHealthy && p.danger[agent.y*w.w+agent.x] > 0 {
			n := 0
			for dx := -1; dx <= 1; dx++ {
				for dy := -1; dy <= 1; dy++ {
					x, y := agent.x+dx, agent.y+dy
					if (dx == 0 && dy == 0) || x < 0 || x >= w.w || y < 0 || y >= w.h {
						continue
					}
					if id := w.grid[y*w.w+x]; id != emptyCell && w.agents[id].state == StateInfected {
						n++
					}
				}
			}
			if n > 0 && rng.Float64() < w.infectProb[n] {
				intent.nextState = StateInfected
				intent.nextTimer = w.infectionDuration
			}
		}

		p.intents[index] = intent
	}
}

func (p *ParallelStepper) applyIntents(w *World) {
	n := len(w.agents)

	// 1. Claim target cells in parallel (lowest agent ID wins).
	parallelFor(n, p.workers, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			agent := &w.agents[i]
			if agent.state == StateDead {
				continue
			}
			intent := p.intents[i]
			targetCell := intent.moveY*w.w + intent.moveX
			if occupant := w.grid[targetCell]; occupant != emptyCell && occupant != int32(i) {
				continue
			}
			claim(&p.claims[targetCell], int32(i))
		}
	})

	// 2. Resolve winning moves, update states, and tally counts in parallel.
	workerSlots := min(p.workers, max(1, n))
	chunk := (n + workerSlots - 1) / workerSlots
	var wg sync.WaitGroup
	for slot := range workerSlots {
		lo := slot * chunk
		if lo >= n {
			p.partialCounts[slot] = Counts{}
			continue
		}
		hi := min(lo+chunk, n)
		wg.Add(1)
		go func(slot, lo, hi int) {
			defer wg.Done()
			var local Counts
			for i := lo; i < hi; i++ {
				agent := &w.agents[i]
				if agent.state != StateDead {
					intent := p.intents[i]
					targetCell := intent.moveY*w.w + intent.moveX
					if p.claims[targetCell].Load() == int32(i) {
						if intent.moveX != agent.x || intent.moveY != agent.y {
							w.grid[agent.y*w.w+agent.x] = emptyCell
							agent.x, agent.y = intent.moveX, intent.moveY
							w.grid[targetCell] = int32(i)
						}
					}
					agent.state = intent.nextState
					agent.infectionTimer = intent.nextTimer
					agent.timesInfected = intent.nextTimesInfected
				}

				switch agent.state {
				case StateHealthy:
					local.Healthy++
				case StateInfected:
					local.Infected++
				case StateDead:
					local.Dead++
				case StateImmune:
					local.Immune++
				default:
					panic("unhandled default case")
				}
			}
			p.partialCounts[slot] = local
		}(slot, lo, hi)
	}
	wg.Wait()

	var total Counts
	for slot := range workerSlots {
		total.Healthy += p.partialCounts[slot].Healthy
		total.Infected += p.partialCounts[slot].Infected
		total.Dead += p.partialCounts[slot].Dead
		total.Immune += p.partialCounts[slot].Immune
	}
	w.counts = total
	w.infectedCountNow = total.Infected

	// 3. Reset touched claims back to MaxInt32 in parallel.
	parallelFor(n, p.workers, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			intent := p.intents[i]
			targetCell := intent.moveY*w.w + intent.moveX
			if p.claims[targetCell].Load() != math.MaxInt32 {
				p.claims[targetCell].Store(math.MaxInt32)
			}
		}
	})
}

func claim(c *atomic.Int32, id int32) {
	for {
		cur := c.Load()
		if id >= cur || c.CompareAndSwap(cur, id) {
			return
		}
	}
}

func parallelFor(n, workers int, fn func(lo, hi int)) {
	if n <= 0 {
		return
	}
	workers = min(workers, n)
	if workers <= 1 {
		fn(0, n)
		return
	}
	var wg sync.WaitGroup
	chunk := (n + workers - 1) / workers
	for lo := 0; lo < n; lo += chunk {
		hi := min(lo+chunk, n)
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn(lo, hi)
		}()
	}
	wg.Wait()
}
