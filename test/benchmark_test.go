package simulation_test

import (
	"testing"

	"Contagion-Simulation/simulation"
)

func BenchmarkSimulation(b *testing.B) {
	config := simulation.Config{
		Width:             50,
		Height:            50,
		Agents:            100,
		InitialInfected:   5,
		InfectionChance:   0.05,
		DeathChance:       0.01,
		InfectionDuration: 10,
	}
	config.Map = testMap(config.Width, config.Height)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		world := simulation.New(config)
		for !world.Done() {
			world.Step()
		}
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
			cfg := simulation.Config{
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
			cfg.Map = testMap(cfg.Width, cfg.Height)
			world := simulation.New(cfg)
			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				if world.Done() {
					b.StopTimer()
					world = simulation.New(cfg)
					b.StartTimer()
				}
				world.Step()
			}
		})
	}
}
