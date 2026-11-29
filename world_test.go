package main

import "testing"

func TestNewTooManyAgents(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("expected a panic, got none")
		}
	}()
	New(Config{Width: 2, Height: 2, Agents: 5})
}

func TestSpawnPos(t *testing.T) {
	safe := make([]bool, 100)
	for i := range safe {
		safe[i] = true
	}
	w := &World{w: 10, h: 10, m: &Map{mw: 10, mh: 10, safe: safe}}
	w.grid = make([][]*Agent, 10)
	for i := range w.grid {
		w.grid[i] = make([]*Agent, 10)
	}
	w.grid[5][5] = &Agent{}
	town := Town{cx: 5, cy: 5, radius: 4}

	for i := 0; i < 100; i++ {
		x, y := w.spawnPos(town)
		if x < 0 || x >= 10 || y < 0 || y >= 10 {
			t.Errorf("(%d, %d) is outside the world", x, y)
		}
		if x == 5 && y == 5 {
			t.Errorf("spawned on an occupied square")
		}
	}
}

func TestStepSkipsDeadAndNil(t *testing.T) {
	dead := &Agent{state: StateDead, x: 3, y: 3}
	w := &World{agents: []*Agent{dead, nil}}

	w.Step()

	if w.iteration != 1 {
		t.Errorf("iteration = %d, want 1", w.iteration)
	}
	if dead.x != 3 || dead.y != 3 {
		t.Errorf("dead agent should not move, got (%d, %d)", dead.x, dead.y)
	}
}

func TestWorldCounts(t *testing.T) {
	w := &World{agents: []*Agent{
		{state: StateHealthy},
		{state: StateHealthy},
		{state: StateInfectious},
		{state: StateInfected},
		{state: StateDead},
		{state: StateImmune},
	}}

	got := w.Counts()

	want := Counts{Healthy: 2, Infectious: 1, Infected: 1, Dead: 1, Immune: 1}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestWorldAgents(t *testing.T) {
	first := &Agent{x: 1}
	w := &World{agents: []*Agent{first, {x: 2}}}

	got := w.Agents()

	if len(got) != 2 || got[0] != first {
		t.Errorf("Agents() did not return the world's agents")
	}
}

func TestDone(t *testing.T) {
	tests := []struct {
		name   string
		counts Counts
		want   bool
	}{
		{"nobody sick", Counts{Healthy: 10}, true},
		{"epidemic still running", Counts{Healthy: 5, Infected: 3, Dead: 2}, false},
		{"only infectious left", Counts{Healthy: 9, Infectious: 1}, false},
		{"everyone infected or dead", Counts{Infected: 4, Dead: 6}, true},
	}
	for _, tc := range tests {
		w := &World{agentsCount: 10, agentStatsCount: tc.counts}
		if got := w.Done(); got != tc.want {
			t.Errorf("%s: Done = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestClamp(t *testing.T) {
	tests := []struct {
		name string
		a    int
		want int
	}{
		{"below min", -5, 0},
		{"inside range", 5, 5},
		{"above max", 15, 10},
		{"exactly min", 0, 0},
		{"exactly max", 10, 10},
	}
	for _, tc := range tests {
		if got := clamp(tc.a, 0, 10); got != tc.want {
			t.Errorf("%s: clamp(%d, 0, 10) = %d, want %d", tc.name, tc.a, got, tc.want)
		}
	}
}

func TestClampBorders(t *testing.T) {
	x, y := clampBorders(10, -1, 10, 20)
	if x != 9 || y != 0 {
		t.Errorf("got (%d, %d), want (9, 0)", x, y)
	}
}

func TestClampToMapSlides(t *testing.T) {
	m := &Map{mw: 3, mh: 3, safe: []bool{
		true, false, true,
		true, true, true,
		true, true, true,
	}}

	x, y := clampToMap(m, 0, 0, 1, 1)

	if x != 0 || y != 1 {
		t.Errorf("got (%d, %d), want (0, 1)", x, y)
	}
}

func TestLocationToDirection(t *testing.T) {
	if got := locationToDirection(5, 3, 1, -1); got != 1 {
		t.Errorf("a > b: got %d, want 1", got)
	}
	if got := locationToDirection(3, 5, 1, -1); got != -1 {
		t.Errorf("a < b: got %d, want -1", got)
	}
	if got := locationToDirection(4, 4, 1, -1); got != 0 {
		t.Errorf("a == b: got %d, want 0", got)
	}
}
