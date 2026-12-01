package simulation_test

import (
	"testing"

	"Contagion-Simulation/simulation"
)

func TestAgentSnapshotsAndLookup(t *testing.T) {
	world := newTestWorld(simulation.Config{
		Width:           32,
		Height:          32,
		Agents:          4,
		InitialInfected: 1,
		Seed:            42,
	})

	agents := world.Agents()
	if len(agents) != 4 {
		t.Fatalf("Agents() returned %d agents, want 4", len(agents))
	}
	for i, agent := range agents {
		if agent.ID != int32(i) {
			t.Errorf("agent %d has ID %d", i, agent.ID)
		}
		if !world.IsSafeCell(agent.X, agent.Y) {
			t.Errorf("agent %d spawned on unsafe cell (%d,%d)", i, agent.X, agent.Y)
		}
		got, ok := world.AgentAt(agent.X, agent.Y)
		if !ok || got != agent {
			t.Errorf("AgentAt(%d,%d) = %+v, %v; want %+v, true", agent.X, agent.Y, got, ok, agent)
		}
	}

	agents[0].State = simulation.StateDead
	if got := world.Agents()[0].State; got != simulation.StateInfected {
		t.Errorf("mutating snapshot changed world state to %v", got)
	}
	if _, ok := world.AgentAt(-1, 0); ok {
		t.Error("AgentAt returned an agent for an out-of-bounds cell")
	}
}

func TestInfectionResolvesToImmune(t *testing.T) {
	for _, mode := range []string{"serial", "parallel"} {
		t.Run(mode, func(t *testing.T) {
			world := newTestWorld(simulation.Config{
				Width:             16,
				Height:            16,
				Agents:            2,
				InitialInfected:   1,
				InfectionDuration: 1,
				Mode:              mode,
				Workers:           2,
				Seed:              7,
			})

			world.Step()

			if got := world.Agents()[0].State; got != simulation.StateImmune {
				t.Fatalf("state after recovery = %v, want StateImmune", got)
			}
			if got := world.Counts(); got.Immune != 1 || got.Infected != 0 {
				t.Fatalf("counts after recovery = %+v, want one immune and no infected agents", got)
			}
		})
	}
}
