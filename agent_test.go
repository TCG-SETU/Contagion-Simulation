package main

import (
	"math/rand"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	rng = rand.New(rand.NewSource(1))
	os.Exit(m.Run())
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
		a := Agent{state: tc.state}
		if got := a.isInfected(); got != tc.want {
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
		{"on the edge", 15, 10, true},          // 25 <= 25
		{"diagonal on the edge", 13, 14, true}, // 9 + 16 = 25 <= 25
		{"just outside", 16, 10, false},        // 36 > 25
	}
	for _, tc := range tests {
		a := Agent{x: tc.x, y: tc.y}
		if got := a.inTown(town); got != tc.want {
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
		a := Agent{home: 0, dest: 1, mode: tc.mode}
		if got := a.anchor(w); got.cx != tc.wantCx {
			t.Errorf("%s: got town cx %d, want %d", tc.name, got.cx, tc.wantCx)
		}
	}
}

func TestUpdateTravelOutboundArrives(t *testing.T) {
	w := &World{}
	w.towns[1] = Town{cx: 10, cy: 10, radius: 5}
	a := Agent{x: 10, y: 10, mode: Outbound, dest: 1}

	a.updateTravel(w)

	if a.mode != Visiting {
		t.Errorf("mode = %d, want Visiting", a.mode)
	}
	if a.stayTimer < 50 || a.stayTimer > 149 {
		t.Errorf("stayTimer = %d, want between 50 and 149", a.stayTimer)
	}
}

func TestWanderInsideTownIsOneStep(t *testing.T) {
	w := &World{}
	w.towns[0] = Town{cx: 10, cy: 10, radius: 5}
	a := Agent{x: 10, y: 10, mode: Local, home: 0}

	for i := 0; i < 100; i++ {
		dx, dy := a.wander(w)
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
	w := &World{w: 5, h: 5, m: m}
	w.grid = make([][]*Agent, 5)
	for i := range w.grid {
		w.grid[i] = make([]*Agent, 5)
	}
	w.towns[0].flowField = []int32{
		-1, -1, -1, -1, -1,
		-1, 1, 1, 1, -1,
		-1, 1, 0, 1, -1,
		-1, 1, 1, 1, -1,
		-1, -1, -1, -1, -1,
	}
	a := Agent{x: 1, y: 1}

	dx, dy := a.flowStep(w, 0)

	if dx != 1 || dy != 1 {
		t.Errorf("got (%d, %d), want (1, 1)", dx, dy)
	}
}

func TestHandleInfectionTimerBecomesInfected(t *testing.T) {
	a := Agent{state: StateInfectious, contagiousTimer: 1}
	w := &World{}
	c := &Counts{Infectious: 1}

	a.handleInfectionTimer(w, c)

	if a.state != StateInfected {
		t.Errorf("state = %d, want StateInfected", a.state)
	}
	if c.Infected != 1 || c.Infectious != 0 {
		t.Errorf("counts wrong, got %+v", *c)
	}
}

func TestCheckDirectionInfectsHealthy(t *testing.T) {
	w := &World{w: 3, h: 3, infectionChance: 1, infectionDuration: 50}
	w.grid = [][]*Agent{{nil, nil, nil}, {nil, nil, nil}, {nil, nil, nil}}
	target := &Agent{state: StateHealthy}
	w.grid[1][1] = target
	c := &Counts{Healthy: 1}

	checkDirection(w, 1, 1, c)

	if target.state != StateInfectious {
		t.Errorf("state = %d, want StateInfectious", target.state)
	}
	if target.infectionTimer != 50 || target.contagiousTimer != contagiousTimer {
		t.Errorf("timers wrong: %d and %d", target.infectionTimer, target.contagiousTimer)
	}
	if c.Infectious != 1 || c.Healthy != 0 {
		t.Errorf("counts wrong, got %+v", *c)
	}
}

func TestAttemptInfection(t *testing.T) {
	w := &World{w: 5, h: 5, infectionChance: 1, infectionDuration: 50}
	w.grid = make([][]*Agent, 5)
	for i := range w.grid {
		w.grid[i] = make([]*Agent, 5)
	}
	a := &Agent{x: 2, y: 2, state: StateInfectious, contagiousTimer: 100}
	near1 := &Agent{state: StateHealthy}
	near2 := &Agent{state: StateHealthy}
	far := &Agent{state: StateHealthy}
	w.grid[1][1] = near1
	w.grid[3][3] = near2
	w.grid[4][4] = far
	c := &Counts{}

	a.attemptInfection(w, c)

	if near1.state != StateInfectious || near2.state != StateInfectious {
		t.Errorf("both neighbours should be infectious")
	}
	if far.state != StateHealthy {
		t.Errorf("far agent should stay healthy")
	}
	if a.contagiousTimer != 99 {
		t.Errorf("contagiousTimer = %d, want 99", a.contagiousTimer)
	}
	if c.Infectious != 2 || c.Healthy != -2 {
		t.Errorf("counts wrong, got %+v", *c)
	}
}

func TestEscapeMovesAway(t *testing.T) {
	w := &World{w: 10, h: 10}
	w.grid = make([][]*Agent, 10)
	for i := range w.grid {
		w.grid[i] = make([]*Agent, 10)
	}
	w.grid[6][6] = &Agent{state: StateInfected}
	a := Agent{x: 5, y: 5}

	x, y, found := a.escape(w)

	if x != 4 || y != 4 || !found {
		t.Errorf("got (%d, %d, %v), want (4, 4, true)", x, y, found)
	}
}

func TestFindPicksNearest(t *testing.T) {
	w := &World{w: 7, h: 7}
	w.grid = make([][]*Agent, 7)
	for i := range w.grid {
		w.grid[i] = make([]*Agent, 7)
	}
	a := Agent{x: 3, y: 3}
	w.grid[5][3] = &Agent{state: StateHealthy}
	w.grid[4][3] = &Agent{state: StateHealthy}

	tx, ty, found := a.find(w)

	if !found || tx != 4 || ty != 3 {
		t.Errorf("got (%d, %d, %v), want (4, 3, true)", tx, ty, found)
	}
}
