package main

import (
	"fmt"
	"image/color"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"golang.org/x/image/colornames"
)

type GameState int

const (
	simulationState GameState = iota
	pauseState
)

const (
	UP    = -1
	DOWN  = 1
	RIGHT = 1
	LEFT  = -1
)

const (
	screenWidth  = 600
	screenHeight = 500
	gridOffset   = 50
)

type agentSnapshot struct {
	x, y  int
	state HealthState
}

type renderSnapshot struct {
	agents    []agentSnapshot
	counts    Counts
	iteration int
	done      bool
}

// snapshotTripleBuffer exchanges snapshots between the background simulation
// goroutine and Ebitengine's Draw thread without blocking or allocating.
type snapshotTripleBuffer struct {
	mu      sync.Mutex
	buffers [3]renderSnapshot
	ready   int
	reading int
	writing int
}

func newSnapshotTripleBuffer(w *World) *snapshotTripleBuffer {
	tb := &snapshotTripleBuffer{
		ready:   0,
		reading: -1,
		writing: 1,
	}
	for i := range tb.buffers {
		tb.buffers[i].agents = make([]agentSnapshot, len(w.agents))
	}
	tb.fillBuffer(0, w)
	return tb
}

func (tb *snapshotTripleBuffer) fillBuffer(idx int, w *World) {
	buf := &tb.buffers[idx]
	for i := range w.agents {
		buf.agents[i] = agentSnapshot{
			x:     w.agents[i].x,
			y:     w.agents[i].y,
			state: w.agents[i].state,
		}
	}
	buf.counts = w.Counts()
	buf.iteration = w.iteration
	buf.done = w.Done()
}

func (tb *snapshotTripleBuffer) publish(w *World) {
	tb.mu.Lock()
	idx := tb.writing
	tb.mu.Unlock()

	tb.fillBuffer(idx, w)

	tb.mu.Lock()
	tb.ready, tb.writing = idx, tb.ready
	if tb.writing == tb.reading {
		tb.writing = 3 - tb.ready - tb.reading
	}
	tb.mu.Unlock()
}

func (tb *snapshotTripleBuffer) acquireRead() *renderSnapshot {
	tb.mu.Lock()
	idx := tb.ready
	tb.reading = idx
	tb.mu.Unlock()
	return &tb.buffers[idx]
}

func (tb *snapshotTripleBuffer) releaseRead() {
	tb.mu.Lock()
	tb.reading = -1
	tb.mu.Unlock()
}

type Game struct {
	world     *World
	snapshots *snapshotTripleBuffer
	pixels    []byte
	bgPixels  []byte
	hideDead  bool

	mu       sync.Mutex
	cond     *sync.Cond
	paused   bool
	stepOnce bool
	closed   bool
	simDone  chan struct{}
}

func newGame(cfg Config) *Game {
	w := New(cfg)
	bg := color.RGBA{R: 46, G: 7, B: 29, A: 0xFF}
	pixelLen := screenWidth * screenHeight * 4
	bgPixels := make([]byte, pixelLen)
	for i := 0; i < pixelLen; i += 4 {
		bgPixels[i] = bg.R
		bgPixels[i+1] = bg.G
		bgPixels[i+2] = bg.B
		bgPixels[i+3] = bg.A
	}

	g := &Game{
		world:     w,
		snapshots: newSnapshotTripleBuffer(w),
		pixels:    make([]byte, pixelLen),
		bgPixels:  bgPixels,
		hideDead:  cfg.HideDead,
		simDone:   make(chan struct{}),
	}
	g.cond = sync.NewCond(&g.mu)

	go g.runSimulation()
	return g
}

func (g *Game) runSimulation() {
	defer close(g.simDone)
	for {
		g.mu.Lock()
		for !g.closed && (g.paused && !g.stepOnce) {
			g.cond.Wait()
		}
		if g.closed {
			g.mu.Unlock()
			return
		}
		g.stepOnce = false
		g.mu.Unlock()

		if g.world.Done() {
			g.snapshots.publish(g.world)
			return
		}

		g.world.Step()
		g.snapshots.publish(g.world)
	}
}

func (g *Game) Close() {
	g.mu.Lock()
	g.closed = true
	g.cond.Broadcast()
	g.mu.Unlock()
	<-g.simDone
}

func (g *Game) Draw(screen *ebiten.Image) {
	snap := g.snapshots.acquireRead()
	defer g.snapshots.releaseRead()

	copy(g.pixels, g.bgPixels)

	for _, agent := range snap.agents {
		if g.hideDead && agent.state == StateDead {
			continue
		}

		px := agent.x + gridOffset
		py := agent.y + gridOffset
		if px < 0 || px >= screenWidth || py < 0 || py >= screenHeight {
			continue
		}

		var c color.RGBA
		switch agent.state {
		case StateInfected:
			c = colornames.Red
		case StateDead:
			c = colornames.Darkgrey
		case StateImmune:
			c = colornames.Cyan
		default:
			c = colornames.Green
		}

		offset := (py*screenWidth + px) * 4
		g.pixels[offset] = c.R
		g.pixels[offset+1] = c.G
		g.pixels[offset+2] = c.B
		g.pixels[offset+3] = c.A
	}

	screen.WritePixels(g.pixels)

	c := snap.counts
	status := ""
	switch {
	case c.Infected == 0:
		status = "\nEveryone is healthy!"
	case c.Healthy == 0 && c.Dead == 0:
		status = "\nEveryone is infected!"
	}

	g.mu.Lock()
	isPaused := g.paused
	g.mu.Unlock()

	paused := ""
	if isPaused {
		paused = "  [PAUSED - N to step]"
	}

	ebitenutil.DebugPrint(screen, fmt.Sprintf(
		"TPS: %0.1f  FPS: %0.1f%s\n"+
			"Iteration: %d\n"+
			"Healthy:  %d\n"+
			"Infected: %d\n"+
			"Immune:   %d\n"+
			"Dead:     %d\n"+
			"Total:    %d%s",
		ebiten.ActualTPS(), ebiten.ActualFPS(), paused,
		snap.iteration, c.Healthy, c.Infected, c.Immune, c.Dead,
		c.Healthy+c.Infected+c.Dead+c.Immune, status,
	))
}

func (g *Game) Layout(int, int) (int, int) {
	return screenWidth, screenHeight
}

func (g *Game) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.mu.Lock()
		g.paused = !g.paused
		if g.paused {
			g.world.gameState = pauseState
		} else {
			g.world.gameState = simulationState
		}
		g.cond.Broadcast()
		g.mu.Unlock()
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyN) {
		g.mu.Lock()
		if g.paused {
			g.stepOnce = true
			g.cond.Broadcast()
		}
		g.mu.Unlock()
	}

	return nil
}

func (g *Game) stats() string {
	c := g.world.Counts()

	return fmt.Sprintf(
		"Game Stats: Size: {%d, %d}  Agents: %d  Starting-Infected: %d  Infection Rate: %f  Infection Duration: %d \nEnd-Agents: %d End-Infected: %d",
		g.world.w, g.world.h, g.world.agentsCount, g.world.initialInfected, g.world.infectionChance, g.world.infectionDuration, g.world.agentsCount, c.Infected)
}
