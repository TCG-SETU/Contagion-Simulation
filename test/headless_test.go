package simulation_test

import (
	"testing"

	"Contagion-Simulation/simulation"
)

func TestRunHeadlessStopsAtMaxSteps(t *testing.T) {
	world := newTestWorld(simulation.Config{
		Width:             12,
		Height:            12,
		Agents:            2,
		InitialInfected:   1,
		InfectionDuration: 1000,
	})

	simulation.RunHeadless(world, 5)

	if got := world.Iteration(); got != 5 {
		t.Errorf("iteration = %d, want 5", got)
	}
}
