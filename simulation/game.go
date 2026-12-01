package simulation

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type GameState int

const (
	simulationState GameState = iota
	pauseState
)

// Screen dimensions constants
const (
	screenWidth  = 1080
	screenHeight = 1080
	ScreenWidth  = screenWidth
	ScreenHeight = screenHeight
)

// Game constants
type Game struct {
	world *World
	cam   *Camera
}

// Draw displays the town boundary using the camera transform so its position and size remain correct at different zoom levels.
func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{R: 46, G: 7, B: 29, A: 0xFF})
	x0, y0 := g.cam.WorldToScreen(0, 0)

	vector.StrokeRect(screen, x0, y0,
		float32(g.world.w)*g.cam.Zoom, float32(g.world.h)*g.cam.Zoom,
		1, color.RGBA{R: 80, G: 80, B: 80, A: 255}, false)

	g.world.m.Draw(screen, g.cam, g.world.w, g.world.h)
	for _, town := range g.world.towns {
		town.Draw(screen, g.cam)
	}
	for i := range g.world.agents {
		agent := &g.world.agents[i]
		if !(g.world.hideDead && agent.state == StateDead) {
			agent.Draw(screen, g.cam)
		}
	}

	counts := g.world.Counts()
	status := ""
	switch {
	case counts.Infected == 0 && counts.Infectious == 0:
		status = "\nEveryone is healthy!"
	case counts.Healthy == 0 && counts.Immune == 0:
		status = "\nEveryone is infected!"
	}

	paused := ""
	if g.world.gameState == pauseState {
		paused = "  [PAUSED - N to step]"
	}

	ebitenutil.DebugPrint(screen, fmt.Sprintf(
		"TPS: %0.1f  FPS: %0.1f%s\n"+
			"Iteration: %d\n"+
			"Healthy:  %d\n"+
			"Infected: %d\n"+
			"Infectious: %d\n"+
			"Immune:   %d\n"+
			"Dead:     %d\n"+
			"Total:    %d%s",
		ebiten.ActualTPS(), ebiten.ActualFPS(), paused,
		g.world.iteration, counts.Healthy, counts.Infected, counts.Infectious,
		counts.Immune, counts.Dead, counts.Total(), status,
	))
}

// Layout fixes the game’s logical screen dimensions so rendering uses the same coordinate system regardless of window sizing.
func (g *Game) Layout(int, int) (int, int) {
	return screenWidth, screenHeight
}

// Update handles input before advancing the world so pausing and single-step controls take effect immediately.
func (g *Game) Update() error {
	g.cam.Update(g.world.w, g.world.h)

	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		if g.world.gameState == simulationState {
			g.world.gameState = pauseState
		} else {
			g.world.gameState = simulationState
		}
	}

	if g.world.Done() {
		return nil
	}
	if g.world.gameState == pauseState {
		if inpututil.IsKeyJustPressed(ebiten.KeyN) {
			g.world.Step()
		}
		return nil
	}

	g.world.Step()
	return nil
}

// NewGame builds the world and its camera together so both are initialised from the same configuration.
func NewGame(cfg Config) *Game {
	world := New(cfg)

	return &Game{
		world: world,
		cam:   NewCamera(world.w, world.h),
	}
}

// Stats gathers the final settings and population results into one string so the graphical run can report its outcome.
func (g *Game) Stats() string {
	counts := g.world.Counts()
	return fmt.Sprintf(
		"Game Stats: Size: {%d, %d}  Agents: %d  Starting-Infected: %d  Infection Rate: %f  Infection Duration: %d\nEnd-Agents: %d End-Infected: %d",
		g.world.w, g.world.h, g.world.agentsCount, g.world.initialInfected,
		g.world.infectionChance, g.world.infectionDuration, g.world.agentsCount, counts.Infected,
	)
}
