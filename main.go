package main

import (
	"flag"
	"fmt"
	"log"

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
	mode := flag.String("mode", "serial", "simulation mode: serial or parallel")
	workers := flag.Int("workers", simulationWorkers, "worker count in parallel mode (0 = GOMAXPROCS)")
	flag.Parse()

	cfg := Config{
		Width:             1000 * mapScale,
		Height:            1000 * mapScale,
		Agents:            100000,
		InitialInfected:   100,
		InfectionChance:   0.3,
		DeathChance:       0.00001,
		InfectionDuration: 300,
		Seed:              *seed,
		Mode:              *mode,
		Workers:           *workers,
		HideDead:          *hideDead,
	}

	rng = rand.New(rand.NewSource(cfg.Seed))

	if *headless {
		runHeadless(New(cfg), *maxSteps)
		return
	}

	game := newGame(cfg)

	ebiten.SetWindowSize(screenWidth, screenHeight)
	ebiten.SetWindowTitle("Contagion")

	err := ebiten.RunGame(game)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(game.stats())
}
