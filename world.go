package main

import (
	"math"
	"math/rand/v2"
	"runtime"
	"sync"
	"sync/atomic"
)

const (
	tileSize        = 32
	emptyCell int32 = -1
)

type Counts struct {
	Healthy, Infected, Dead, Immune int
}

type Config struct {
	Width, Height, Agents, InitialInfected int
	InfectionChance, DeathChance           float64
	InfectionDuration                      int
	Seed                                   int64
	Workers                                int
	HideDead                               bool
}

// stepIntent is kept compact to reduce false sharing and eliminate per-step allocations.
type stepIntent struct {
	moveX, moveY      int
	nextState         HealthState
	nextTimer         int
	nextTimesInfected int
}

type tileWork struct {
	agents []int32
	seed   uint64
}

type World struct {
	rng               *rand.Rand
	workers           int
	grid              []int32
	agents            []Agent
	intents           []stepIntent
	claims            []atomic.Int32
	danger            []uint16
	infectedIDs       []int32
	tiles             []tileWork
	work              []tileWork
	partialCounts     []Counts
	infectProb        [9]float64
	counts            Counts
	agentsCount       int
	initialInfected   int
	infectedCountNow  int
	h, w              int
	infectionChance   float64
	infectionDuration int
	iteration         int
	stepDelay         int
	deathChance       float64
	hideDead          bool
	gameState         GameState
}

func New(cfg Config) *World {
	if cfg.Agents > cfg.Width*cfg.Height {
		panic("agents count too large")
	}
	if cfg.InitialInfected > cfg.Agents {
		panic("initial infected count too large")
	}

	workers := cfg.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}

	tilesAcross := (cfg.Width + tileSize - 1) / tileSize
	tilesDown := (cfg.Height + tileSize - 1) / tileSize
	totalTiles := tilesAcross * tilesDown

	w := &World{
		rng:               rand.New(rand.NewPCG(uint64(cfg.Seed), 0)),
		workers:           workers,
		grid:              make([]int32, cfg.Width*cfg.Height),
		agents:            make([]Agent, cfg.Agents),
		intents:           make([]stepIntent, cfg.Agents),
		claims:            make([]atomic.Int32, cfg.Width*cfg.Height),
		danger:            make([]uint16, cfg.Width*cfg.Height),
		infectedIDs:       make([]int32, 0, cfg.Agents),
		tiles:             make([]tileWork, totalTiles),
		work:              make([]tileWork, 0, totalTiles),
		partialCounts:     make([]Counts, workers),
		w:                 cfg.Width,
		h:                 cfg.Height,
		agentsCount:       cfg.Agents,
		initialInfected:   cfg.InitialInfected,
		infectionChance:   cfg.InfectionChance,
		infectionDuration: cfg.InfectionDuration,
		stepDelay:         5,
		deathChance:       cfg.DeathChance,
		hideDead:          cfg.HideDead,
	}

	for i := range w.grid {
		w.grid[i] = emptyCell
		w.claims[i].Store(math.MaxInt32)
	}

	for n := range 9 {
		w.infectProb[n] = 1 - math.Pow(1-cfg.InfectionChance, float64(n))
	}

	remInfected := cfg.InitialInfected
	for i := range cfg.Agents {
		randX := w.rng.IntN(cfg.Width)
		randY := w.rng.IntN(cfg.Height)
		for w.grid[randY*cfg.Width+randX] != emptyCell {
			randX = w.rng.IntN(cfg.Width)
			randY = w.rng.IntN(cfg.Height)
		}

		newAgent := Agent{
			id:    int32(i),
			x:     randX,
			y:     randY,
			state: StateHealthy,
		}

		if remInfected != 0 {
			newAgent.state = StateInfected
			newAgent.infectionTimer = cfg.InfectionDuration
			newAgent.timesInfected = 1
			w.infectedCountNow++
			remInfected--
		}

		w.grid[randY*cfg.Width+randX] = int32(i)
		w.agents[i] = newAgent
	}

	w.counts = Counts{
		Healthy:  cfg.Agents - cfg.InitialInfected,
		Infected: cfg.InitialInfected,
	}

	return w
}

// Step advances one tick in two parallel phases:
// 1. Plan: tile workers read the immutable world and compute per-agent intents.
// 2. Apply: atomic lowest-ID movement claims, parallel cell/state resolution, and claim reset.
func (w *World) Step() {
	w.intents = w.intents[:len(w.agents)]
	w.prepareStep()

	if len(w.work) > 0 {
		var nextTile atomic.Int32
		workerCount := min(w.workers, len(w.work))
		var wait sync.WaitGroup
		for range workerCount {
			wait.Add(1)
			go func() {
				defer wait.Done()
				for {
					idx := int(nextTile.Add(1)) - 1
					if idx >= len(w.work) {
						return
					}
					w.planTile(w.work[idx])
				}
			}()
		}
		wait.Wait()
	}

	w.applyIntents()
	w.iteration++
}

func (w *World) prepareStep() {
	tilesAcross := (w.w + tileSize - 1) / tileSize
	for i := range w.tiles {
		w.tiles[i].agents = w.tiles[i].agents[:0]
	}
	w.infectedIDs = w.infectedIDs[:0]

	for i := range w.agents {
		state := w.agents[i].state
		if state == StateDead {
			continue
		}
		if state == StateInfected {
			w.infectedIDs = append(w.infectedIDs, int32(i))
		}
		index := (w.agents[i].y/tileSize)*tilesAcross + w.agents[i].x/tileSize
		w.tiles[index].agents = append(w.tiles[index].agents, int32(i))
	}

	// Stamp a danger counter within the 7x7 escape radius of each infected agent.
	clear(w.danger)
	for _, id := range w.infectedIDs {
		ax, ay := w.agents[id].x, w.agents[id].y
		minX, maxX := max(0, ax-3), min(w.w-1, ax+3)
		minY, maxY := max(0, ay-3), min(w.h-1, ay+3)
		for ny := minY; ny <= maxY; ny++ {
			row := ny * w.w
			for nx := minX; nx <= maxX; nx++ {
				w.danger[row+nx]++
			}
		}
	}

	w.work = w.work[:0]
	for i := range w.tiles {
		if len(w.tiles[i].agents) == 0 {
			continue
		}
		w.tiles[i].seed = w.rng.Uint64()
		w.work = append(w.work, w.tiles[i])
	}
}

func (w *World) planTile(tile tileWork) {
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
		} else if agent.state == StateHealthy && w.danger[agent.y*w.w+agent.x] > 0 {
			// Pull-based infection: count infected neighbours and roll once with 1 - (1-p)^n.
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

		w.intents[index] = intent
	}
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

func (w *World) applyIntents() {
	n := len(w.agents)

	// 1. Claim target cells in parallel (lowest agent ID wins).
	parallelFor(n, w.workers, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			agent := &w.agents[i]
			if agent.state == StateDead {
				continue
			}
			intent := w.intents[i]
			targetCell := intent.moveY*w.w + intent.moveX
			if occupant := w.grid[targetCell]; occupant != emptyCell && occupant != int32(i) {
				continue
			}
			claim(&w.claims[targetCell], int32(i))
		}
	})

	// 2. Resolve winning moves, copy next states, and tally counts in parallel.
	workerSlots := min(w.workers, max(1, n))
	chunk := (n + workerSlots - 1) / workerSlots
	var wg sync.WaitGroup
	for slot := range workerSlots {
		lo := slot * chunk
		if lo >= n {
			w.partialCounts[slot] = Counts{}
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
					intent := w.intents[i]
					targetCell := intent.moveY*w.w + intent.moveX
					if w.claims[targetCell].Load() == int32(i) {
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
			w.partialCounts[slot] = local
		}(slot, lo, hi)
	}
	wg.Wait()

	var total Counts
	for slot := range workerSlots {
		total.Healthy += w.partialCounts[slot].Healthy
		total.Infected += w.partialCounts[slot].Infected
		total.Dead += w.partialCounts[slot].Dead
		total.Immune += w.partialCounts[slot].Immune
	}
	w.counts = total
	w.infectedCountNow = total.Infected

	// 3. Reset touched claims back to MaxInt32 in parallel.
	parallelFor(n, w.workers, func(lo, hi int) {
		for i := lo; i < hi; i++ {
			intent := w.intents[i]
			targetCell := intent.moveY*w.w + intent.moveX
			if w.claims[targetCell].Load() != math.MaxInt32 {
				w.claims[targetCell].Store(math.MaxInt32)
			}
		}
	})
}

func (w *World) Counts() Counts {
	return w.counts
}

func (w *World) Agents() []Agent {
	return w.agents
}

func (w *World) Done() bool {
	return w.infectedCountNow == 0 || w.infectedCountNow == w.agentsCount
}
