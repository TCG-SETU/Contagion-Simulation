package simulation_test

import (
	"testing"

	"Contagion-Simulation/simulation"
)

func TestCountsTotal(t *testing.T) {
	counts := simulation.Counts{Healthy: 1, Infectious: 2, Infected: 3, Dead: 4, Immune: 5}
	if got := counts.Total(); got != 15 {
		t.Errorf("Total = %d, want 15", got)
	}
}

func TestCountsUpdate(t *testing.T) {
	counts := simulation.Counts{Healthy: 10, Infected: 2}
	delta := simulation.Counts{Healthy: -3, Infectious: 2, Infected: 1, Dead: 1}
	counts.Update(delta)

	want := simulation.Counts{Healthy: 7, Infectious: 2, Infected: 3, Dead: 1}
	if counts != want {
		t.Errorf("got %+v, want %+v", counts, want)
	}
}
