package simulation_test

import (
	"testing"

	"Contagion-Simulation/simulation"
)

func TestIsSafe(t *testing.T) {
	m := simulation.NewMap(2, 2, []bool{true, false, true, true})
	if !m.IsSafe(0, 0) {
		t.Error("(0,0) should be safe")
	}
	if m.IsSafe(1, 0) {
		t.Error("(1,0) should not be safe")
	}
}

func TestCanStep(t *testing.T) {
	m := simulation.NewMap(3, 3, []bool{
		true, false, true,
		true, true, true,
		true, true, true,
	})
	tests := []struct {
		name         string
		x, y, dx, dy int
		want         bool
	}{
		{"step onto a safe square", 0, 0, 0, 1, true},
		{"step onto a blocked square", 0, 0, 1, 0, false},
		{"diagonal cutting a blocked corner", 0, 0, 1, 1, false},
		{"diagonal with both sides free", 0, 1, 1, 1, true},
	}
	for _, tc := range tests {
		if got := m.CanStep(tc.x, tc.y, tc.dx, tc.dy); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestBuildFlowField(t *testing.T) {
	m := simulation.NewMap(5, 5, []bool{
		false, false, false, false, false,
		false, true, true, true, false,
		false, true, true, true, false,
		false, true, true, true, false,
		false, false, false, false, false,
	})

	distances := m.BuildFlowField(2, 2)
	if len(distances) != 25 {
		t.Fatalf("len = %d, want 25", len(distances))
	}
	if distances[12] != 0 {
		t.Errorf("target distance = %d, want 0", distances[12])
	}
	if distances[6] != 1 || distances[18] != 1 {
		t.Errorf("neighbours should be 1, got d[6]=%d d[18]=%d", distances[6], distances[18])
	}
	if distances[0] != -1 {
		t.Errorf("blocked square should be -1, got %d", distances[0])
	}
}

func TestNewMapCopiesSafeCells(t *testing.T) {
	safe := []bool{true, false}
	m := simulation.NewMap(2, 1, safe)
	safe[0] = false
	if !m.IsSafe(0, 0) {
		t.Error("mutating the input slice changed the map")
	}
}
