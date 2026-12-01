package simulation_test

import (
	"Contagion-Simulation/simulation"
)

func testMap(width, height int) *simulation.Map {
	safe := make([]bool, width*height)
	for i := range safe {
		safe[i] = true
	}
	return simulation.NewMap(width, height, safe)
}

func newTestWorld(cfg simulation.Config) *simulation.World {
	if cfg.Map == nil {
		cfg.Map = testMap(cfg.Width, cfg.Height)
	}
	return simulation.New(cfg)
}
