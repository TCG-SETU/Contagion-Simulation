package main

import (
	"fmt"
	"testing"
)

func TestNewStepperPanicsOnUnknownMode(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for unknown stepper mode")
		}
	}()
	NewStepper("unknown", 4)
}

func TestParallelDeterminism(t *testing.T) {
	baseCfg := Config{
		Width:             200,
		Height:            200,
		Agents:            2000,
		InitialInfected:   100,
		InfectionChance:   0.3,
		DeathChance:       0.001,
		InfectionDuration: 50,
		Seed:              42,
		Mode:              "parallel",
		Workers:           1,
	}

	baseline := New(baseCfg)
	for !baseline.Done() && baseline.iteration < 150 {
		baseline.Step()
	}

	for _, workers := range []int{2, 4, 8} {
		t.Run(fmt.Sprintf("workers=%d", workers), func(t *testing.T) {
			cfg := baseCfg
			cfg.Workers = workers

			w := New(cfg)
			for !w.Done() && w.iteration < 150 {
				w.Step()
			}

			if w.iteration != baseline.iteration {
				t.Fatalf("iteration = %d, want %d", w.iteration, baseline.iteration)
			}
			if w.Counts() != baseline.Counts() {
				t.Fatalf("counts = %+v, want %+v", w.Counts(), baseline.Counts())
			}

			gotAgents := w.Agents()
			wantAgents := baseline.Agents()
			for i := range wantAgents {
				if gotAgents[i] != wantAgents[i] {
					t.Fatalf("agent %d diverged: got %+v, want %+v", i, gotAgents[i], wantAgents[i])
				}
			}
		})
	}
}

func TestBothModesPreserveInvariants(t *testing.T) {
	for _, mode := range []string{"serial", "parallel"} {
		t.Run(mode, func(t *testing.T) {
			cfg := Config{
				Width:             60,
				Height:            60,
				Agents:            600,
				InitialInfected:   30,
				InfectionChance:   0.25,
				DeathChance:       0.01,
				InfectionDuration: 20,
				Seed:              99,
				Mode:              mode,
				Workers:           4,
			}
			w := New(cfg)

			for step := range 100 {
				if w.Done() {
					break
				}
				w.Step()

				c := w.Counts()
				if total := c.Healthy + c.Infected + c.Immune + c.Dead; total != cfg.Agents {
					t.Fatalf("step %d: total population = %d, want %d", step, total, cfg.Agents)
				}

				for i, a := range w.Agents() {
					if a.x < 0 || a.x >= cfg.Width || a.y < 0 || a.y >= cfg.Height {
						t.Fatalf("step %d: agent %d out of bounds (%d,%d)", step, i, a.x, a.y)
					}
					if a.state != StateDead && w.grid[a.y*w.w+a.x] != int32(i) {
						t.Fatalf("step %d: grid mismatch for agent %d at (%d,%d)", step, i, a.x, a.y)
					}
				}
			}
		})
	}
}

func BenchmarkStep(b *testing.B) {
	cases := []struct {
		name    string
		mode    string
		workers int
	}{
		{"serial", "serial", 1},
		{"parallel/workers=1", "parallel", 1},
		{"parallel/workers=2", "parallel", 2},
		{"parallel/workers=4", "parallel", 4},
		{"parallel/workers=8", "parallel", 8},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			cfg := Config{
				Width:             500,
				Height:            400,
				Agents:            10000,
				InitialInfected:   300,
				InfectionChance:   0.3,
				DeathChance:       0.00001,
				InfectionDuration: 200,
				Seed:              42,
				Mode:              tc.mode,
				Workers:           tc.workers,
			}
			w := New(cfg)
			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				if w.Done() {
					b.StopTimer()
					w = New(cfg)
					b.StartTimer()
				}
				w.Step()
			}
		})
	}
}
