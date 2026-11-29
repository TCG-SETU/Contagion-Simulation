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
	order := make([]int, len(w.agents))
	for i := range order {
		order[i] = i
	}
	w.rng.Shuffle(len(order), func(i, j int) {
		order[i], order[j] = order[j], order[i]
	})

	for _, i := range order {
		agent := &w.agents[i]
		if agent.state == StateDead {
			continue
		}

		agent.updateTravel(w, w.rng)
		xStep, yStep := agent.wander(w, w.rng)

		oldX, oldY := agent.x, agent.y
		newX := agent.x + xStep
		newY := agent.y + yStep

		// Keep agent inside bounds
		newX, newY = clampBorders(newX, newY, w.w, w.h)
		newX, newY = clampToMap(w.m, oldX, oldY, newX, newY)

		targetCell := newY*w.w + newX
		if w.grid[targetCell] == emptyCell {
			w.grid[agent.y*w.w+agent.x] = emptyCell
			agent.x, agent.y = newX, newY
			w.grid[targetCell] = int32(i)
		}

		if agent.state == StateInfected || agent.state == StateInfectious {
			agent.attemptInfection(w, &w.counts, w.rng)
		}
	}

	w.recountCounts()
}

// ParallelStepper runs the two-phase parallel tile planner and atomic apply merge.
type ParallelStepper struct {
	workers       int
	intents       []stepIntent
	claims        []atomic.Int32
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
	}
	if len(p.intents) != len(w.agents) {
		p.intents = make([]stepIntent, len(w.agents))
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
	for i := range w.agents {
		agent := &w.agents[i]
		p.intents[i] = stepIntent{
			agent:               *agent,
			moveX:               agent.x,
			moveY:               agent.y,
			nextState:           agent.state,
			nextTimer:           agent.infectionTimer,
			nextContagiousTimer: agent.contagiousTimer,
			nextTimesInfected:   agent.timesInfected,
		}
		state := agent.state
		if state == StateDead {
			continue
		}
		index := (agent.y/tileSize)*tilesAcross + agent.x/tileSize
		p.tiles[index].agents = append(p.tiles[index].agents, int32(i))
	}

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
		intent := p.intents[index]
		agent := intent.agent
		agent.updateTravel(w, rng)
		xStep, yStep := agent.wander(w, rng)
		intent.moveX, intent.moveY = clampBorders(agent.x+xStep, agent.y+yStep, w.w, w.h)
		intent.moveX, intent.moveY = clampToMap(w.m, agent.x, agent.y, intent.moveX, intent.moveY)
		intent.agent = agent
		intent.exposureRoll = rng.Float64()
		intent.deathRoll = rng.Float64()
		p.intents[index] = intent
	}
}

func (p *ParallelStepper) applyIntents(w *World) {
	n := len(w.agents)
	if n == 0 {
		w.counts = Counts{}
		return
	}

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

	// 2. Apply movement and travel state before evaluating infections.
	workerSlots := min(p.workers, max(1, n))
	chunk := (n + workerSlots - 1) / workerSlots
	var wg sync.WaitGroup
	for slot := range workerSlots {
		lo := slot * chunk
		if lo >= n {
			continue
		}
		hi := min(lo+chunk, n)
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			for i := lo; i < hi; i++ {
				agent := &w.agents[i]
				intent := p.intents[i]
				if agent.state != StateDead {
					targetCell := intent.moveY*w.w + intent.moveX
					if p.claims[targetCell].Load() == int32(i) {
						if intent.moveX != agent.x || intent.moveY != agent.y {
							w.grid[agent.y*w.w+agent.x] = emptyCell
							agent.x, agent.y = intent.moveX, intent.moveY
							w.grid[targetCell] = int32(i)
						}
					}
				}
				agent.home = intent.agent.home
				agent.dest = intent.agent.dest
				agent.mode = intent.agent.mode
				agent.stayTimer = intent.agent.stayTimer
			}
		}(lo, hi)
	}
	wg.Wait()

	parallelFor(n, p.workers, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			agent := &w.agents[i]
			intent := &p.intents[i]
			intent.nextState = agent.state
			intent.nextTimer = agent.infectionTimer
			intent.nextContagiousTimer = agent.contagiousTimer
			intent.nextTimesInfected = agent.timesInfected

			switch agent.state {
			case StateHealthy:
				nearbyInfected := 0
				for dx := -1; dx <= 1; dx++ {
					for dy := -1; dy <= 1; dy++ {
						if dx == 0 && dy == 0 {
							continue
						}
						x, y := agent.x+dx, agent.y+dy
						if x < 0 || x >= w.w || y < 0 || y >= w.h {
							continue
						}
						id := w.grid[y*w.w+x]
						if id != emptyCell {
							state := w.agents[id].state
							if state == StateInfected || state == StateInfectious {
								nearbyInfected++
							}
						}
					}
				}
				if nearbyInfected > 0 && intent.exposureRoll < w.infectProb[nearbyInfected] {
					intent.nextState = StateInfectious
					intent.nextTimer = w.infectionDuration
					intent.nextContagiousTimer = contagiousTimer
				}
			case StateInfectious:
				intent.nextContagiousTimer--
				if intent.nextContagiousTimer <= 0 {
					intent.nextState = StateInfected
					intent.nextContagiousTimer = 0
				}
			case StateInfected:
				if intent.deathRoll < w.deathChance {
					intent.nextState = StateDead
				} else {
					intent.nextTimer--
					if intent.nextTimer <= 0 {
						intent.nextTimesInfected++
						if intent.nextTimesInfected >= 2 {
							intent.nextState = StateImmune
						} else {
							intent.nextState = StateHealthy
						}
					}
				}
			case StateImmune, StateDead:
			default:
				panic("unhandled default case")
			}
		}
	})

	parallelFor(n, p.workers, func(lo, hi int) {
		var local Counts
		for i := lo; i < hi; i++ {
			agent := &w.agents[i]
			intent := &p.intents[i]
			agent.state = intent.nextState
			agent.infectionTimer = intent.nextTimer
			agent.contagiousTimer = intent.nextContagiousTimer
			agent.timesInfected = intent.nextTimesInfected

			switch agent.state {
			case StateHealthy:
				local.Healthy++
			case StateInfectious:
				local.Infectious++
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
		p.partialCounts[lo/chunk] = local
	})

	var total Counts
	countSlots := (n + chunk - 1) / chunk
	for _, local := range p.partialCounts[:countSlots] {
		total.Healthy += local.Healthy
		total.Infectious += local.Infectious
		total.Infected += local.Infected
		total.Dead += local.Dead
		total.Immune += local.Immune
	}
	w.counts = total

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
