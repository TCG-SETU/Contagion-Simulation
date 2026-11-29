package main

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

func TestNewTooManyAgents(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Error("expected a panic, got none")
		}
	}()
	New(Config{Width: 2, Height: 2, Agents: 5})
}

func TestNewStepperPanicsOnUnknownMode(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for unknown stepper mode")
		}
	}()
	NewStepper("unknown", 4)
}

func TestNewDefaultsToSerialStepper(t *testing.T) {
	world := New(Config{Width: 1, Height: 1})
	if _, ok := world.stepper.(*SerialStepper); !ok {
		t.Fatalf("default stepper has type %T, want *SerialStepper", world.stepper)
	}
}

func TestSpawnPosUsesOnlySafeEmptyCells(t *testing.T) {
	const size = 10
	safe := make([]bool, size*size)
	for i := range safe {
		safe[i] = true
	}
	world := &World{
		rng:  rand.New(rand.NewPCG(1, 0)),
		w:    size,
		h:    size,
		m:    &Map{mw: size, mh: size, safe: safe},
		grid: make([]int32, size*size),
	}
	for i := range world.grid {
		world.grid[i] = emptyCell
	}
	world.grid[5*size+5] = 0
	town := Town{cx: 5, cy: 5, radius: 4}

	for range 100 {
		x, y := world.spawnPos(town)
		if x < 0 || x >= size || y < 0 || y >= size {
			t.Fatalf("spawned outside the world at (%d, %d)", x, y)
		}
		if world.grid[y*size+x] != emptyCell {
			t.Fatalf("spawned on an occupied square (%d, %d)", x, y)
		}
		if !world.m.IsSafe(x, y) {
			t.Fatalf("spawned on an unsafe square (%d, %d)", x, y)
		}
	}
}

func TestStepSkipsDeadAgents(t *testing.T) {
	const size = 8
	safe := make([]bool, size*size)
	for i := range safe {
		safe[i] = true
	}
	dead := Agent{id: 0, x: 3, y: 3, state: StateDead}
	world := &World{
		rng:         rand.New(rand.NewPCG(1, 0)),
		stepper:     &SerialStepper{},
		grid:        make([]int32, size*size),
		agents:      []Agent{dead},
		m:           &Map{mw: size, mh: size, safe: safe},
		w:           size,
		h:           size,
		agentsCount: 1,
	}
	for i := range world.grid {
		world.grid[i] = emptyCell
	}
	world.grid[dead.y*size+dead.x] = 0

	world.Step()

	if world.iteration != 1 {
		t.Errorf("iteration = %d, want 1", world.iteration)
	}
	if world.agents[0].x != dead.x || world.agents[0].y != dead.y {
		t.Errorf("dead agent moved to (%d, %d)", world.agents[0].x, world.agents[0].y)
	}
}

func TestWorldCountsAndAgents(t *testing.T) {
	world := &World{agents: []Agent{
		{state: StateHealthy},
		{state: StateHealthy},
		{state: StateInfectious},
		{state: StateInfected},
		{state: StateDead},
		{state: StateImmune},
	}}
	world.recountCounts()
	want := Counts{Healthy: 2, Infectious: 1, Infected: 1, Dead: 1, Immune: 1}
	if got := world.Counts(); got != want {
		t.Errorf("Counts() = %+v, want %+v", got, want)
	}

	agents := world.Agents()
	if len(agents) != len(world.agents) || agents[0] != world.agents[0] {
		t.Error("Agents() did not return the world's agents")
	}
}

func TestDone(t *testing.T) {
	tests := []struct {
		name   string
		counts Counts
		want   bool
	}{
		{"nobody sick", Counts{Healthy: 10}, true},
		{"epidemic still running", Counts{Healthy: 5, Infected: 3, Dead: 2}, false},
		{"only infectious left", Counts{Healthy: 9, Infectious: 1}, false},
		{"everyone infected or dead", Counts{Infected: 4, Dead: 6}, true},
	}
	for _, tc := range tests {
		world := &World{agentsCount: 10, counts: tc.counts}
		if got := world.Done(); got != tc.want {
			t.Errorf("%s: Done() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestClamp(t *testing.T) {
	tests := []struct {
		name string
		a    int
		want int
	}{
		{"below min", -5, 0},
		{"inside range", 5, 5},
		{"above max", 15, 10},
		{"exactly min", 0, 0},
		{"exactly max", 10, 10},
	}
	for _, tc := range tests {
		if got := clamp(tc.a, 0, 10); got != tc.want {
			t.Errorf("%s: clamp(%d, 0, 10) = %d, want %d", tc.name, tc.a, got, tc.want)
		}
	}
}

func TestClampBorders(t *testing.T) {
	x, y := clampBorders(10, -1, 10, 20)
	if x != 9 || y != 0 {
		t.Errorf("got (%d, %d), want (9, 0)", x, y)
	}
}

func TestClampToMapSlides(t *testing.T) {
	m := &Map{mw: 3, mh: 3, safe: []bool{
		true, false, true,
		true, true, true,
		true, true, true,
	}}

	x, y := clampToMap(m, 0, 0, 1, 1)

	if x != 0 || y != 1 {
		t.Errorf("got (%d, %d), want (0, 1)", x, y)
	}
}

func TestParallelDeterminism(t *testing.T) {
	baseCfg := Config{
		Width:             200,
		Height:            200,
		Agents:            2000,
		InitialInfected:   100,
		InfectionChance:   0.3,
		DeathChance:       0.001,
		InfectionDuration: 50,
		Seed:              42,
		Mode:              "parallel",
		Workers:           1,
	}

	baseline := New(baseCfg)
	for !baseline.Done() && baseline.iteration < 150 {
		baseline.Step()
	}

	for _, workers := range []int{2, 4, 8} {
		t.Run(fmt.Sprintf("workers=%d", workers), func(t *testing.T) {
			cfg := baseCfg
			cfg.Workers = workers

			w := New(cfg)
			for !w.Done() && w.iteration < 150 {
				w.Step()
			}

			if w.iteration != baseline.iteration {
				t.Fatalf("iteration = %d, want %d", w.iteration, baseline.iteration)
			}
			if w.Counts() != baseline.Counts() {
				t.Fatalf("counts = %+v, want %+v", w.Counts(), baseline.Counts())
			}

			gotAgents := w.Agents()
			wantAgents := baseline.Agents()
			for i := range wantAgents {
				if gotAgents[i] != wantAgents[i] {
					t.Fatalf("agent %d diverged: got %+v, want %+v", i, gotAgents[i], wantAgents[i])
				}
			}
		})
	}
}

func TestBothModesPreserveInvariants(t *testing.T) {
	for _, mode := range []string{"serial", "parallel"} {
		t.Run(mode, func(t *testing.T) {
			cfg := Config{
				Width:             120,
				Height:            120,
				Agents:            600,
				InitialInfected:   30,
				InfectionChance:   0.25,
				DeathChance:       0.01,
				InfectionDuration: 20,
				Seed:              99,
				Mode:              mode,
				Workers:           4,
			}
			w := New(cfg)

			for step := range 100 {
				if w.Done() {
					break
				}
				w.Step()

				c := w.Counts()
				if total := c.Healthy + c.Infectious + c.Infected + c.Immune + c.Dead; total != cfg.Agents {
					t.Fatalf("step %d: total population = %d, want %d", step, total, cfg.Agents)
				}

				for i, a := range w.Agents() {
					if a.x < 0 || a.x >= cfg.Width || a.y < 0 || a.y >= cfg.Height {
						t.Fatalf("step %d: agent %d out of bounds (%d,%d)", step, i, a.x, a.y)
					}
					if a.state != StateDead && w.grid[a.y*w.w+a.x] != int32(i) {
						t.Fatalf("step %d: grid mismatch for agent %d at (%d,%d)", step, i, a.x, a.y)
					}
				}
			}
		})
	}
}

func TestStepperUsesMainInfectionStages(t *testing.T) {
	tests := []struct {
		name  string
		agent Agent
		want  HealthState
	}{
		{
			name: "infectious becomes infected",
			agent: Agent{
				state:           StateInfectious,
				contagiousTimer: 1,
				infectionTimer:  10,
			},
			want: StateInfected,
		},
		{
			name: "first infection resolves to immune",
			agent: Agent{
				state:          StateInfected,
				infectionTimer: 1,
				timesInfected:  1,
			},
			want: StateImmune,
		},
	}

	for _, mode := range []string{"serial", "parallel"} {
		for _, tc := range tests {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				const size = 12
				safe := make([]bool, size*size)
				for i := range safe {
					safe[i] = true
				}
				field := make([]int32, size*size)
				towns := [townCount]Town{}
				for i := range towns {
					towns[i] = Town{
						cx:        size / 2,
						cy:        size / 2,
						radius:    size,
						flowField: field,
					}
				}
				agent := tc.agent
				agent.id = 0
				agent.x, agent.y = size/2, size/2
				agent.home, agent.dest = 0, 0
				w := &World{
					rng:               rand.New(rand.NewPCG(42, 0)),
					stepper:           NewStepper(mode, 4),
					grid:              make([]int32, size*size),
					agents:            []Agent{agent},
					m:                 &Map{mw: size, mh: size, safe: safe},
					w:                 size,
					h:                 size,
					infectionDuration: 10,
					counts:            Counts{Infectious: 1},
					towns:             towns,
				}
				for i := range w.grid {
					w.grid[i] = emptyCell
				}
				w.grid[agent.y*size+agent.x] = 0

				w.Step()

				if got := w.agents[0].state; got != tc.want {
					t.Fatalf("state = %v, want %v", got, tc.want)
				}
				counts := w.Counts()
				if got := counts.Total(); got != 1 {
					t.Fatalf("population count = %d, want 1", got)
				}
			})
		}
	}
}

func BenchmarkStep(b *testing.B) {
	cases := []struct {
		name    string
		mode    string
		workers int
	}{
		{"serial", "serial", 1},
		{"parallel/workers=1", "parallel", 1},
		{"parallel/workers=2", "parallel", 2},
		{"parallel/workers=4", "parallel", 4},
		{"parallel/workers=8", "parallel", 8},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			cfg := Config{
				Width:             500,
				Height:            400,
				Agents:            10000,
				InitialInfected:   300,
				InfectionChance:   0.3,
				DeathChance:       0.00001,
				InfectionDuration: 200,
				Seed:              42,
				Mode:              tc.mode,
				Workers:           tc.workers,
			}
			w := New(cfg)
			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				if w.Done() {
					b.StopTimer()
					w = New(cfg)
					b.StartTimer()
				}
				w.Step()
			}
		})
	}
}
