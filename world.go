package main

import (
	"math"
	"math/rand/v2"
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
	Mode                                   string
	Workers                                int
	HideDead                               bool
}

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
	stepper           Stepper
	grid              []int32
	agents            []Agent
	danger            []uint16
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

	mode := cfg.Mode
	if mode == "" {
		mode = "parallel"
	}

	w := &World{
		rng:               rand.New(rand.NewPCG(uint64(cfg.Seed), 0)),
		stepper:           NewStepper(mode, cfg.Workers),
		grid:              make([]int32, cfg.Width*cfg.Height),
		agents:            make([]Agent, cfg.Agents),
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

func (w *World) Step() {
	w.stepper.Step(w)
	w.iteration++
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
