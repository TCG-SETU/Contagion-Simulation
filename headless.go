package main

import "fmt"

// runHeadless advances the same world logic without rendering, making it possible to run repeatable simulations without opening a window.
func runHeadless(w *World, maxSteps int) {
	for !w.Done() && w.iteration < maxSteps {
		w.Step()
	}
	
	c := w.Counts()

	fmt.Printf("Finished after %d steps\n", w.iteration)

	fmt.Printf("Size: {%d, %d}  Agents: %d  Starting-Infected: %d  Infection Rate: %f  Infection Duration: %d\n",
		w.w, w.h, w.agentsCount, w.initialInfected, w.infectionChance, w.infectionDuration)
	fmt.Printf("Healthy: %d  Infectious: %d  Infected: %d  Immune: %d  Dead: %d\n",
		c.Healthy, c.Infectious, c.Infected, c.Immune, c.Dead)
}
