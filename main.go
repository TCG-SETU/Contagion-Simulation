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

func clamp(a, min, max int) int {
	if a < min {
		a = min
	}
	if a > max {
		a = max
	}
	return a
}

func clampBorders(x, y, w, h int) (int, int) {
	x = clamp(x, 0, w-1)
	y = clamp(y, 0, h-1)
	return x, y
}

func locationToDirection(a, b, positive, negative int) int {
	val := 0
	if a > b {
		val = positive
	} else if a < b {
		val = negative
	}
	return val
}

func main() {
	headless := flag.Bool("headless", false, "run without a window")
	maxSteps := flag.Int("max-steps", 10000, "step limit in headless mode")
	seed := flag.Int64("seed", 42, "RNG seed")
	hideDead := flag.Bool("hide-dead", false, "hide dead window")
	mode := flag.String("mode", "parallel", "simulation mode: serial or parallel")
	workers := flag.Int("workers", simulationWorkers, "worker count in parallel mode (0 = GOMAXPROCS)")
	flag.Parse()

	cfg := Config{
		Width:             500,
		Height:            400,
		Agents:            10000,
		InitialInfected:   300,
		InfectionChance:   0.3,
		DeathChance:       0.00001,
		InfectionDuration: 200,
		Seed:              *seed,
		Mode:              *mode,
		Workers:           *workers,
		HideDead:          *hideDead,
	}
	if *headless {
		runHeadless(New(cfg), *maxSteps)
		return
	}

	game := newGame(cfg)

	ebiten.SetWindowSize(screenWidth*2, screenHeight*2)
	ebiten.SetWindowTitle("Contagion")

	err := ebiten.RunGame(game)
	game.Close()
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(game.stats())
}
