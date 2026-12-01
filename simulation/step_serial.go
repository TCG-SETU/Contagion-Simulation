package simulation

type Stepper interface {
	Step(w *World)
}

func NewStepper(mode string, workers int) Stepper {
	switch mode {
	case "serial":
		return &SerialStepper{}
	case "parallel":
		return newParallelStepper(workers)
	}
	panic("unknown mode: " + mode)
}

// SerialStepper advances the simulation on a single goroutine without
// tile partitioning, intent buffers, or atomic cell claims.
type SerialStepper struct{}

func (s *SerialStepper) Step(w *World) {
	order := make([]int, len(w.agents))
	for i := range order {
		order[i] = i
	}
	w.rng.Shuffle(len(order), func(i, j int) {
		order[i], order[j] = order[j], order[i]
	})

	for _, i := range order {
		agent := &w.agents[i]
		if agent.state == StateDead {
			continue
		}

		agent.updateTravel(w, w.rng)
		xStep, yStep := agent.wander(w, w.rng)

		oldX, oldY := agent.x, agent.y
		newX := agent.x + xStep
		newY := agent.y + yStep

		// Keep agent inside bounds
		newX, newY = clampBorders(newX, newY, w.w, w.h)
		newX, newY = clampToMap(w.m, oldX, oldY, newX, newY)

		targetCell := newY*w.w + newX
		if w.grid[targetCell] == emptyCell {
			w.grid[agent.y*w.w+agent.x] = emptyCell
			agent.x, agent.y = newX, newY
			w.grid[targetCell] = int32(i)
		}

		if agent.state == StateInfected || agent.state == StateInfectious {
			agent.attemptInfection(w, &w.counts, w.rng)
		}
	}

	w.recountCounts()
}
