package main

import "testing"

func defaultTestConfig(workers int) Config {
	return Config{
		Width:             500,
		Height:            400,
		Agents:            10000,
		InitialInfected:   300,
		InfectionChance:   0.3,
		DeathChance:       0.00001,
		InfectionDuration: 200,
		Seed:              42,
		Workers:           workers,
	}
}

func TestDeterminism(t *testing.T) {
	const steps = 250

	baseline := New(defaultTestConfig(1))
	for !baseline.Done() && baseline.iteration < steps {
		baseline.Step()
	}
	wantCounts := baseline.Counts()
	wantIter := baseline.iteration

	for _, workers := range []int{2, 4, 8} {
		w := New(defaultTestConfig(workers))
		for !w.Done() && w.iteration < steps {
			w.Step()
		}

		if w.iteration != wantIter {
			t.Fatalf("workers=%d: iteration = %d, want %d", workers, w.iteration, wantIter)
		}
		if got := w.Counts(); got != wantCounts {
			t.Fatalf("workers=%d: counts = %+v, want %+v", workers, got, wantCounts)
		}
		for i := range baseline.agents {
			if w.agents[i] != baseline.agents[i] {
				t.Fatalf("workers=%d: agent %d = %+v, want %+v", workers, i, w.agents[i], baseline.agents[i])
			}
		}
	}
}

func benchmarkWorkers(b *testing.B, workers int) {
	cfg := defaultTestConfig(workers)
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
}

func BenchmarkStepWorkers1(b *testing.B) { benchmarkWorkers(b, 1) }
func BenchmarkStepWorkers2(b *testing.B) { benchmarkWorkers(b, 2) }
func BenchmarkStepWorkers4(b *testing.B) { benchmarkWorkers(b, 4) }
func BenchmarkStepWorkers8(b *testing.B) { benchmarkWorkers(b, 8) }
