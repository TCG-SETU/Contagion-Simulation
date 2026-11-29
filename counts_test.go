package main

import "testing"

func TestCountsTotal(t *testing.T) {
	c := Counts{Healthy: 1, Infectious: 2, Infected: 3, Dead: 4, Immune: 5}
	if got := c.Total(); got != 15 {
		t.Errorf("Total = %d, want 15", got)
	}
}

func TestCountsUpdate(t *testing.T) {
	c := Counts{Healthy: 10, Infected: 2}
	delta := Counts{Healthy: -3, Infectious: 2, Infected: 1, Dead: 1}

	c.Update(delta)

	want := Counts{Healthy: 7, Infectious: 2, Infected: 3, Dead: 1, Immune: 0}
	if c != want {
		t.Errorf("got %+v, want %+v", c, want)
	}
}
