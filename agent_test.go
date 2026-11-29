package main

import (
	"math/rand/v2"
	"testing"
)

func testAgentRNG() *rand.Rand {
	return rand.New(rand.NewPCG(1, 0))
}

func TestIsInfected(t *testing.T) {
	tests := []struct {
		state HealthState
		want  bool
	}{
		{StateHealthy, false},
		{StateInfectious, false},
		{StateInfected, true},
		{StateImmune, false},
		{StateDead, false},
	}
	for _, tc := range tests {
		if got := (&Agent{state: tc.state}).isInfected(); got != tc.want {
			t.Errorf("state %d: isInfected = %v, want %v", tc.state, got, tc.want)
		}
	}
}

func TestInTown(t *testing.T) {
	town := Town{cx: 10, cy: 10, radius: 5}
	tests := []struct {
		name string
		x, y int
		want bool
	}{
		{"centre", 10, 10, true},
		{"on the edge", 15, 10, true},
		{"diagonal on the edge", 13, 14, true},
		{"just outside", 16, 10, false},
	}
	for _, tc := range tests {
		agent := Agent{x: tc.x, y: tc.y}
		if got := agent.inTown(town); got != tc.want {
			t.Errorf("%s: inTown = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAnchor(t *testing.T) {
	w := &World{}
	w.towns[0] = Town{cx: 1}
	w.towns[1] = Town{cx: 2}

	tests := []struct {
		name   string
		mode   TravelMode
		wantCx int
	}{
		{"local uses home", Local, 1},
		{"returning uses home", Returning, 1},
		{"outbound uses destination", Outbound, 2},
		{"visiting uses destination", Visiting, 2},
	}
	for _, tc := range tests {
		agent := Agent{home: 0, dest: 1, mode: tc.mode}
		if got := agent.anchor(w); got.cx != tc.wantCx {
			t.Errorf("%s: got town cx %d, want %d", tc.name, got.cx, tc.wantCx)
		}
	}
}

func TestUpdateTravelOutboundArrives(t *testing.T) {
	w := &World{}
	w.towns[1] = Town{cx: 10, cy: 10, radius: 5}
	agent := Agent{x: 10, y: 10, mode: Outbound, dest: 1}

	agent.updateTravel(w, testAgentRNG())

	if agent.mode != Visiting {
		t.Errorf("mode = %d, want Visiting", agent.mode)
	}
	if agent.stayTimer < 50 || agent.stayTimer > 149 {
		t.Errorf("stayTimer = %d, want between 50 and 149", agent.stayTimer)
	}
}

func TestWanderInsideTownIsOneStep(t *testing.T) {
	w := &World{}
	w.towns[0] = Town{cx: 10, cy: 10, radius: 5}
	agent := Agent{x: 10, y: 10, mode: Local, home: 0}
	rng := testAgentRNG()

	for range 100 {
		dx, dy := agent.wander(w, rng)
		if dx < -1 || dx > 1 || dy < -1 || dy > 1 {
			t.Errorf("step (%d, %d) is more than 1 square", dx, dy)
		}
	}
}

func TestFlowStepMovesTowardsTarget(t *testing.T) {
	m := &Map{mw: 5, mh: 5, safe: []bool{
		false, false, false, false, false,
		false, true, true, true, false,
		false, true, true, true, false,
		false, true, true, true, false,
		false, false, false, false, false,
	}}
	w := &World{w: 5, h: 5, m: m, grid: make([]int32, 25)}
	for i := range w.grid {
		w.grid[i] = emptyCell
	}
	w.towns[0].flowField = []int32{
		-1, -1, -1, -1, -1,
		-1, 1, 1, 1, -1,
		-1, 1, 0, 1, -1,
		-1, 1, 1, 1, -1,
		-1, -1, -1, -1, -1,
	}
	agent := Agent{x: 1, y: 1}

	dx, dy := agent.flowStep(w, 0, testAgentRNG())

	if dx != 1 || dy != 1 {
		t.Errorf("got (%d, %d), want (1, 1)", dx, dy)
	}
}

func TestHandleInfectionTimerBecomesInfected(t *testing.T) {
	agent := Agent{state: StateInfectious, contagiousTimer: 1}
	world := &World{}
	counts := &Counts{Infectious: 1}

	agent.handleInfectionTimer(world, counts, testAgentRNG())

	if agent.state != StateInfected {
		t.Errorf("state = %d, want StateInfected", agent.state)
	}
	if counts.Infected != 1 || counts.Infectious != 0 {
		t.Errorf("counts wrong, got %+v", *counts)
	}
}

func TestCheckDirectionInfectsHealthy(t *testing.T) {
	world := &World{
		w:                 3,
		h:                 3,
		grid:              make([]int32, 9),
		agents:            []Agent{{state: StateHealthy}},
		infectionChance:   1,
		infectionDuration: 50,
	}
	for i := range world.grid {
		world.grid[i] = emptyCell
	}
	world.grid[4] = 0
	counts := &Counts{Healthy: 1}

	checkDirection(world, 1, 1, counts, testAgentRNG())

	target := world.agents[0]
	if target.state != StateInfectious {
		t.Errorf("state = %d, want StateInfectious", target.state)
	}
	if target.infectionTimer != 50 || target.contagiousTimer != contagiousTimer {
		t.Errorf("timers wrong: %d and %d", target.infectionTimer, target.contagiousTimer)
	}
	if counts.Infectious != 1 || counts.Healthy != 0 {
		t.Errorf("counts wrong, got %+v", *counts)
	}
}

func TestAttemptInfection(t *testing.T) {
	world := &World{
		w:                 5,
		h:                 5,
		grid:              make([]int32, 25),
		agents:            []Agent{{}, {state: StateHealthy}, {state: StateHealthy}, {state: StateHealthy}},
		infectionChance:   1,
		infectionDuration: 50,
	}
	for i := range world.grid {
		world.grid[i] = emptyCell
	}
	agent := &Agent{x: 2, y: 2, state: StateInfectious, contagiousTimer: 100}
	world.grid[1*5+1] = 1
	world.grid[3*5+3] = 2
	world.grid[4*5+4] = 3
	counts := &Counts{}

	agent.attemptInfection(world, counts, testAgentRNG())

	if world.agents[1].state != StateInfectious || world.agents[2].state != StateInfectious {
		t.Error("both neighbours should be infectious")
	}
	if world.agents[3].state != StateHealthy {
		t.Error("far agent should stay healthy")
	}
	if agent.contagiousTimer != 99 {
		t.Errorf("contagiousTimer = %d, want 99", agent.contagiousTimer)
	}
	if counts.Infectious != 2 || counts.Healthy != -2 {
		t.Errorf("counts wrong, got %+v", *counts)
	}
}
