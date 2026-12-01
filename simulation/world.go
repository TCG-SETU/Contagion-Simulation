package simulation

import (
	"math"
	"math/rand/v2"
)

const (
	tileSize        = 32
	emptyCell int32 = -1
)

type Config struct {
	Width, Height, Agents, InitialInfected int
	InfectionChance, DeathChance           float64
	InfectionDuration                      int
	Seed                                   int64
	Mode                                   string
	Workers                                int
	HideDead                               bool
	Map                                    *Map
}

const contagiousTimer = 100

type AgentSnapshot struct {
	ID              int32
	X, Y            int
	State           HealthState
	TimesInfected   int
	ContagiousTimer int
	InfectionTimer  int
	Home            int
	Destination     int
	TravelMode      TravelMode
	StayTimer       int
}

type stepIntent struct {
	agent                   Agent
	moveX, moveY            int
	nextState               HealthState
	nextTimer               int
	nextContagiousTimer     int
	nextTimesInfected       int
	exposureRoll, deathRoll float64
}

type tileWork struct {
	agents []int32
	seed   uint64
}

type World struct {
	rng               *rand.Rand
	stepper           Stepper
	mode              string
	grid              []int32
	agents            []Agent
	m                 *Map
	infectProb        [9]float64
	agentsCount       int
	initialInfected   int
	counts            Counts
	h, w              int
	infectionChance   float64
	infectionDuration int
	iteration         int
	stepDelay         int
	deathChance       float64
	hideDead          bool
	gameState         GameState
	towns             [townCount]Town
}

// New validates the requested population and builds all world data in one place so the simulation starts with consistent dimensions, agents, towns, and counts.
func New(cfg Config) *World {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		panic("world dimensions must be positive")
	}
	if cfg.Agents > cfg.Width*cfg.Height {
		panic("agents count too large")
	}

	if cfg.InitialInfected > cfg.Agents {
		panic("initial infected count too large")
	}

	mode := cfg.Mode
	if mode == "" {
		mode = "serial"
	}

	worldMap := cfg.Map
	if worldMap == nil {
		worldMap = &Map{
			Image:     "images/Springfield_Island.jpg",
			ImageMask: "images/Springfield_Island_mask.jpg",
		}
		worldMap.LoadMask()
	} else {
		if worldMap.mw <= 0 || worldMap.mh <= 0 || len(worldMap.safe) != worldMap.mw*worldMap.mh {
			panic("invalid custom map")
		}
		worldMap = &Map{
			Image:     worldMap.Image,
			ImageMask: worldMap.ImageMask,
			mw:        worldMap.mw,
			mh:        worldMap.mh,
			safe:      append([]bool(nil), worldMap.safe...),
		}
	}

	w := &World{
		rng:               rand.New(rand.NewPCG(uint64(cfg.Seed), 0)),
		stepper:           NewStepper(mode, cfg.Workers),
		mode:              mode,
		grid:              make([]int32, cfg.Width*cfg.Height),
		agents:            make([]Agent, cfg.Agents),
		agentsCount:       cfg.Agents,
		initialInfected:   cfg.InitialInfected,
		w:                 cfg.Width,
		h:                 cfg.Height,
		infectionChance:   cfg.InfectionChance,
		infectionDuration: cfg.InfectionDuration,
		stepDelay:         5,
		deathChance:       cfg.DeathChance,
		hideDead:          cfg.HideDead,
		m:                 worldMap,
	}
	w.m.Resize(w.w, w.h)

	baseTowns := [townCount]Town{
		{cx: 255 + 53, cy: 165 + 53, radius: 53},
		{cx: 146 + 44, cy: 367 + 44, radius: 44},
		{cx: 409 + 58, cy: 531 + 58, radius: 58},
		{cx: 285 + 50, cy: 774 + 50, radius: 50},
		{cx: 726 + 44, cy: 642 + 44, radius: 44},
		{cx: 684 + 45, cy: 172 + 45, radius: 45},
		{cx: 505 + 36, cy: 287 + 36, radius: 36},
		{cx: 84 + 40, cy: 656 + 40, radius: 40},
	}

	scaleX := float32(w.w) / float32(1000*mapScale)
	scaleY := float32(w.h) / float32(1000*mapScale)
	radiusScale := min(scaleX, scaleY)
	for i, town := range baseTowns {
		w.towns[i] = Town{
			cx:     int(float32(town.cx*mapScale) * scaleX),
			cy:     int(float32(town.cy*mapScale) * scaleY),
			radius: town.radius * float32(mapScale) * radiusScale,
		}
		w.towns[i].cx = clamp(w.towns[i].cx, 0, w.w-1)
		w.towns[i].cy = clamp(w.towns[i].cy, 0, w.h-1)
		w.towns[i].flowField = w.m.BuildFlowField(w.towns[i].cx, w.towns[i].cy)
	}

	for i := range w.grid {
		w.grid[i] = emptyCell
	}

	for n := range 9 {
		w.infectProb[n] = 1 - math.Pow(1-cfg.InfectionChance, float64(n))
	}

	remInfected := cfg.InitialInfected
	for i := range cfg.Agents {
		townIdx := i % townCount
		x, y := w.spawnPos(w.towns[townIdx])
		newAgent := Agent{
			id:    int32(i),
			x:     x,
			y:     y,
			state: StateHealthy,
			home:  townIdx,
			dest:  townIdx,
		}

		if remInfected != 0 && townIdx == 0 {
			newAgent.state = StateInfected
			newAgent.infectionTimer = cfg.InfectionDuration
			newAgent.contagiousTimer = contagiousTimer
			newAgent.timesInfected = 1
			remInfected--
		}

		w.grid[y*w.w+x] = int32(i)
		w.agents[i] = newAgent
	}

	w.recountCounts()

	return w
}

// spawnPos samples around a town centre and accepts only safe, unoccupied cells so agents begin inside their assigned town without overlapping.
func (w *World) spawnPos(t Town) (int, int) {
	sigma := float64(t.radius) / 2
	for range 64 {
		x := t.cx + int(w.rng.NormFloat64()*sigma)
		y := t.cy + int(w.rng.NormFloat64()*sigma)
		if x >= 0 && x < w.w && y >= 0 && y < w.h && w.grid[y*w.w+x] == emptyCell && w.m.IsSafe(x, y) {
			return x, y
		}
	}
	start := w.rng.IntN(len(w.grid))
	for offset := range len(w.grid) {
		cell := (start + offset) % len(w.grid)
		if w.grid[cell] == emptyCell && w.m.IsSafe(cell%w.w, cell/w.w) {
			return cell % w.w, cell / w.w
		}
	}
	panic("not enough safe cells to place agents")
}

func (w *World) Step() {
	w.stepper.Step(w)
	w.iteration++
}

// Counts returns the population distribution computed after the latest simulation step.
func (w *World) Counts() Counts {
	return w.counts
}

func (w *World) Width() int {
	return w.w
}

func (w *World) Height() int {
	return w.h
}

func (w *World) Iteration() int {
	return w.iteration
}

func (w *World) Mode() string {
	return w.mode
}

func (w *World) IsSafeCell(x, y int) bool {
	return w.m.IsSafe(x, y)
}

func (w *World) AgentAt(x, y int) (AgentSnapshot, bool) {
	if x < 0 || x >= w.w || y < 0 || y >= w.h {
		return AgentSnapshot{}, false
	}
	id := w.grid[y*w.w+x]
	if id == emptyCell {
		return AgentSnapshot{}, false
	}
	return snapshotAgent(w.agents[id]), true
}

func (w *World) recountCounts() {
	var counts Counts
	for i := range w.agents {
		agent := &w.agents[i]
		switch agent.state {
		case StateHealthy:
			counts.Healthy++
		case StateInfectious:
			counts.Infectious++
		case StateInfected:
			counts.Infected++
		case StateDead:
			counts.Dead++
		case StateImmune:
			counts.Immune++
		default:
			panic("unhandled default case")
		}
	}
	w.counts = counts
}

// Agents returns a copy of the public state for each agent.
func (w *World) Agents() []AgentSnapshot {
	agents := make([]AgentSnapshot, len(w.agents))
	for i, agent := range w.agents {
		agents[i] = snapshotAgent(agent)
	}
	return agents
}

func snapshotAgent(agent Agent) AgentSnapshot {
	return AgentSnapshot{
		ID:              agent.id,
		X:               agent.x,
		Y:               agent.y,
		State:           agent.state,
		TimesInfected:   agent.timesInfected,
		ContagiousTimer: agent.contagiousTimer,
		InfectionTimer:  agent.infectionTimer,
		Home:            agent.home,
		Destination:     agent.dest,
		TravelMode:      agent.mode,
		StayTimer:       agent.stayTimer,
	}
}

// Done checks the simulation’s terminal conditions so execution can stop once infection has ended or the population has reached the defined outcome.
func (w *World) Done() bool {
	return w.counts.Infected+w.counts.Infectious == 0 ||
		w.counts.Infected+w.counts.Dead == w.agentsCount
}

// Helpers
// clamp bounds a value so callers can safely constrain coordinates.
func clamp(a, min, max int) int {
	if a < min {
		a = min
	}
	if a > max {
		a = max
	}
	return a
}

// clampBorders keeps movement inside the grid so agents cannot be placed beyond the world’s edges.
func clampBorders(x, y, w, h int) (int, int) {
	x = clamp(x, 0, w-1)
	y = clamp(y, 0, h-1)
	return x, y
}

// clampToMap tests movement along each axis separately so an agent can move around an obstacle instead of becoming stuck whenever a diagonal step is blocked.
func clampToMap(m *Map, oldX, oldY, newX, newY int) (int, int) {
	if !m.IsSafe(oldX, oldY) {
		panic("old x and y must be safe")
	}

	x := oldX
	y := oldY
	if m.IsSafe(newX, oldY) {
		x = newX
	}
	if m.IsSafe(oldX, newY) {
		y = newY
	}
	if m.IsSafe(x, y) {
		return x, y
	}
	return oldX, oldY
}
