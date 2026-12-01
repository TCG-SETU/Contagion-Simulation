package main

import (
	"flag"
	"fmt"
	"log"

	"Contagion-Simulation/simulation"

	"github.com/hajimehoshi/ebiten/v2"
)

// simulationWorkers controls the number of parallel simulation workers.
// Set to 0 to use runtime.GOMAXPROCS(0).
var simulationWorkers = 0

// main centralises configuration and startup so command-line options can select either graphical or headless execution.
func main() {

	// Defines the command line flags.
	headless := flag.Bool("headless", false, "run without a window")
	maxSteps := flag.Int("max-steps", 10000, "step limit in headless mode")
	seed := flag.Int64("seed", 42, "RNG seed")
	hideDead := flag.Bool("hide-dead", false, "hide dead window")
	mode := flag.String("mode", "parallel", "simulation mode: serial or parallel")
	workers := flag.Int("workers", simulationWorkers, "worker count in parallel mode (0 = GOMAXPROCS)")
	flag.Parse()

	cfg := simulation.Config{
		Width:             1000 * simulation.MapScale,
		Height:            1000 * simulation.MapScale,
		Agents:            65000,
		InitialInfected:   100,
		InfectionChance:   0.3,
		DeathChance:       0.00001,
		InfectionDuration: 300,
		Seed:              *seed,
		Mode:              *mode,
		Workers:           *workers,
		HideDead:          *hideDead,
	}

	if *headless {
		simulation.RunHeadless(simulation.New(cfg), *maxSteps)
		return
	}

	game := simulation.NewGame(cfg)

	ebiten.SetWindowSize(simulation.ScreenWidth, simulation.ScreenHeight)
	ebiten.SetWindowTitle("Contagion")

	err := ebiten.RunGame(game)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(game.Stats())
}
