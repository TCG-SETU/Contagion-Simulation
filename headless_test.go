package main

import "testing"

func TestRunHeadlessStopsAtMaxSteps(t *testing.T) {
	w := &World{
		agentsCount:     10,
		agentStatsCount: Counts{Healthy: 7, Infected: 3},
		agents:          []*Agent{{state: StateDead}},
	}

	runHeadless(w, 5)

	if w.iteration != 5 {
		t.Errorf("iteration = %d, want 5", w.iteration)
	}
}
