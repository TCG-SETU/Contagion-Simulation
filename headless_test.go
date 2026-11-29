package main

import "testing"

type noOpStepper struct{}

func (noOpStepper) Step(*World) {}

func TestRunHeadlessStopsAtMaxSteps(t *testing.T) {
	world := &World{
		agentsCount: 10,
		counts:      Counts{Healthy: 7, Infected: 3},
		stepper:     noOpStepper{},
	}

	runHeadless(world, 5)

	if world.iteration != 5 {
		t.Errorf("iteration = %d, want 5", world.iteration)
	}
}
