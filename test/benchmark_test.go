package simulation_test

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"Contagion-Simulation/simulation"
)

// Full run, from the project root:
//
//	mkdir -p bench
//	BENCH_CSV=test/results.csv go test ./test -run '^$' -bench BenchmarkSimulation -benchtime=1x -count=5 -timeout 0 | tee test/results.txt
//
// Quick run: prefix with BENCH_QUICK=1 (10k and 20k agents, 1 and 4 threads).

const (
	benchDensity         = 0.04
	benchSteps           = 100
	benchSeed            = 42
	benchInitialInfected = 5
)

var csvHeader = []string{"mode", "agents", "threads", "ns_per_step"}

func benchSizes() (agentCounts, threadCounts []int) {
	if os.Getenv("BENCH_QUICK") != "" {
		return []int{10_000, 20_000}, []int{1, 4}
	}
	return []int{10_000, 20_000, 40_000, 80_000, 100_000}, []int{1, 2, 4, 8, 10}
}

func benchConfig(agents int, mode string, workers int) simulation.Config {
	side := int(math.Ceil(math.Sqrt(float64(agents) / benchDensity)))
	return simulation.Config{
		Width:             side,
		Height:            side,
		Agents:            agents,
		InitialInfected:   benchInitialInfected,
		InfectionChance:   0.05,
		DeathChance:       0.01,
		InfectionDuration: 10,
		Seed:              benchSeed,
		Mode:              mode,
		Workers:           workers,
	}
}

// chdirToRepoRoot lets the relative images/ paths resolve; go test runs in test/.
func chdirToRepoRoot(b *testing.B) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		b.Fatal("could not locate benchmark source file")
	}
	root := filepath.Dir(filepath.Dir(file))
	if err := os.Chdir(root); err != nil {
		b.Fatalf("could not chdir to %s: %v", root, err)
	}
}

func BenchmarkSimulation(b *testing.B) {
	chdirToRepoRoot(b)
	agentCounts, threadCounts := benchSizes()

	b.Run("serial", func(b *testing.B) {
		for _, agents := range agentCounts {
			b.Run(fmt.Sprintf("agents=%d", agents), func(b *testing.B) {
				runCase(b, "serial", agents, 1)
			})
		}
	})

	b.Run("parallel", func(b *testing.B) {
		for _, agents := range agentCounts {
			b.Run(fmt.Sprintf("agents=%d", agents), func(b *testing.B) {
				for _, threads := range threadCounts {
					b.Run(fmt.Sprintf("threads=%d", threads), func(b *testing.B) {
						runCase(b, "parallel", agents, threads)
					})
				}
			})
		}
	})
}

func runCase(b *testing.B, mode string, agents, threads int) {
	prev := runtime.GOMAXPROCS(threads)
	defer runtime.GOMAXPROCS(prev)

	cfg := benchConfig(agents, mode, threads)

	b.ReportAllocs()
	b.ResetTimer()

	var w *simulation.World
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		w = nil
		w = simulation.New(cfg)
		runtime.GC()
		b.StartTimer()

		for s := 0; s < benchSteps; s++ {
			w.Step()
		}
	}
	b.StopTimer()

	elapsed := b.Elapsed()
	totalSteps := float64(benchSteps * b.N)
	nsPerStep := float64(elapsed.Nanoseconds()) / totalSteps
	agentStepsPerSec := float64(agents) * totalSteps / elapsed.Seconds()

	b.ReportMetric(nsPerStep, "ns/step")
	b.ReportMetric(agentStepsPerSec, "agent-steps/s")

	appendResult(b, []string{
		mode,
		strconv.Itoa(agents),
		strconv.Itoa(threads),
		strconv.FormatFloat(nsPerStep, 'f', 1, 64),
	})
}

func appendResult(b *testing.B, row []string) {
	path := os.Getenv("BENCH_CSV")
	if path == "" {
		path = "results.csv"
	}

	needHeader := true
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		needHeader = false
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		b.Logf("could not open %s: %v", path, err)
		return
	}
	defer f.Close()

	cw := csv.NewWriter(f)
	if needHeader {
		_ = cw.Write(csvHeader)
	}
	_ = cw.Write(row)
	cw.Flush()
	if err := cw.Error(); err != nil {
		b.Logf("could not write %s: %v", path, err)
	}
}
