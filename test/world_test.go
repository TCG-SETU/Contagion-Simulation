package simulation_test

import (
	"fmt"
	"testing"

	"Contagion-Simulation/simulation"
)

func TestNewTooManyAgents(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Error("expected a panic, got none")
		}
	}()
	simulation.New(simulation.Config{Width: 2, Height: 2, Agents: 5})
}

func TestNewStepperPanicsOnUnknownMode(t *testing.T) {
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("expected panic for unknown stepper mode")
		}
	}()
	simulation.NewStepper("unknown", 4)
}

func TestNewDefaultsToSerialStepper(t *testing.T) {
	world := newTestWorld(simulation.Config{Width: 1, Height: 1})
	if got := world.Mode(); got != "serial" {
		t.Fatalf("default mode = %q, want serial", got)
	}
}

func TestSpawnPosUsesOnlySafeEmptyCells(t *testing.T) {
	world := newTestWorld(simulation.Config{
		Width:  10,
		Height: 10,
		Agents: 10,
		Seed:   1,
	})

	occupied := make(map[[2]int]bool)
	for _, agent := range world.Agents() {
		position := [2]int{agent.X, agent.Y}
		if occupied[position] {
			t.Fatalf("agents overlap at (%d,%d)", agent.X, agent.Y)
		}
		occupied[position] = true
		if !world.IsSafeCell(agent.X, agent.Y) {
			t.Fatalf("agent spawned on unsafe cell (%d,%d)", agent.X, agent.Y)
		}
	}
}

func TestWorldCountsAndAgents(t *testing.T) {
	world := newTestWorld(simulation.Config{
		Width:           20,
		Height:          20,
		Agents:          6,
		InitialInfected: 1,
		Seed:            42,
	})
	want := simulation.Counts{Healthy: 5, Infected: 1}
	if got := world.Counts(); got != want {
		t.Errorf("Counts() = %+v, want %+v", got, want)
	}
	if got := len(world.Agents()); got != 6 {
		t.Errorf("Agents() returned %d agents, want 6", got)
	}
}

func TestDone(t *testing.T) {
	tests := []struct {
		name string
		cfg  simulation.Config
		want bool
	}{
		{"empty population", simulation.Config{Width: 1, Height: 1}, true},
		{"all infected", simulation.Config{Width: 1, Height: 1, Agents: 1, InitialInfected: 1}, true},
		{"epidemic running", simulation.Config{Width: 2, Height: 2, Agents: 2, InitialInfected: 1}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := newTestWorld(tc.cfg).Done(); got != tc.want {
				t.Errorf("Done() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParallelDeterminism(t *testing.T) {
	baseConfig := simulation.Config{
		Width:             120,
		Height:            120,
		Agents:            500,
		InitialInfected:   50,
		InfectionChance:   0.3,
		DeathChance:       0.001,
		InfectionDuration: 50,
		Seed:              42,
		Mode:              "parallel",
		Workers:           1,
	}
	baseConfig.Map = testMap(baseConfig.Width, baseConfig.Height)

	baseline := simulation.New(baseConfig)
	for !baseline.Done() && baseline.Iteration() < 50 {
		baseline.Step()
	}

	for _, workers := range []int{2, 4, 8} {
		t.Run(fmt.Sprintf("workers=%d", workers), func(t *testing.T) {
			cfg := baseConfig
			cfg.Workers = workers
			world := simulation.New(cfg)
			for !world.Done() && world.Iteration() < 50 {
				world.Step()
			}

			if world.Iteration() != baseline.Iteration() {
				t.Fatalf("iteration = %d, want %d", world.Iteration(), baseline.Iteration())
			}
			if world.Counts() != baseline.Counts() {
				t.Fatalf("counts = %+v, want %+v", world.Counts(), baseline.Counts())
			}
			gotAgents, wantAgents := world.Agents(), baseline.Agents()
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
			cfg := simulation.Config{
				Width:             80,
				Height:            80,
				Agents:            200,
				InitialInfected:   20,
				InfectionChance:   0.25,
				DeathChance:       0.01,
				InfectionDuration: 20,
				Seed:              99,
				Mode:              mode,
				Workers:           4,
			}
			world := newTestWorld(cfg)

			for step := 0; step < 30 && !world.Done(); step++ {
				world.Step()
				counts := world.Counts()
				if got := counts.Total(); got != cfg.Agents {
					t.Fatalf("step %d: total population = %d, want %d", step, got, cfg.Agents)
				}

				for _, agent := range world.Agents() {
					if agent.X < 0 || agent.X >= cfg.Width || agent.Y < 0 || agent.Y >= cfg.Height {
						t.Fatalf("agent %d out of bounds at (%d,%d)", agent.ID, agent.X, agent.Y)
					}
					occupant, ok := world.AgentAt(agent.X, agent.Y)
					if !ok || occupant.ID != agent.ID {
						t.Fatalf("grid mismatch for agent %d at (%d,%d)", agent.ID, agent.X, agent.Y)
					}
				}
			}
		})
	}
}
