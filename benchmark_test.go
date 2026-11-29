package main

import "testing"

func BenchmarkSimulation(b *testing.B) {
	config := Config{
		Width:             50,
		Height:            50,
		Agents:            100,
		InitialInfected:   5,
		InfectionChance:   0.05,
		DeathChance:       0.01,
		InfectionDuration: 10,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		world := New(config)
		for !world.Done() {
			world.Step()
		}
	}
}
