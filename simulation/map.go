package simulation

import (
	"image"
	"image/color"
	_ "image/jpeg"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

var directions = [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}

const (
	MapScale = 2
	mapScale = MapScale
)

type Map struct {
	Image, ImageMask string
	ebitenImg        *ebiten.Image
	imgMask          image.Image
	safe             []bool
	mw, mh           int
}

func NewMap(width, height int, safe []bool) *Map {
	if width <= 0 || height <= 0 || len(safe) != width*height {
		panic("invalid map dimensions or safe-cell count")
	}
	return &Map{
		mw:   width,
		mh:   height,
		safe: append([]bool(nil), safe...),
	}
}

func (m *Map) Width() int {
	return m.mw
}

func (m *Map) Height() int {
	return m.mh
}

// Draw applies the camera transform and dims the background so agents remain visible against the map.
func (m *Map) Draw(screen *ebiten.Image, cam *Camera, worldW, worldH int) {
	if m.ebitenImg == nil {
		var err error
		m.ebitenImg, _, err = ebitenutil.NewImageFromFile(m.Image)
		if err != nil {
			panic(err)
		}
	}

	imgW, imgH := m.ebitenImg.Bounds().Dx(), m.ebitenImg.Bounds().Dy()

	imgOptions := ebiten.DrawImageOptions{}
	imgOptions.GeoM.Scale(float64(worldW)/float64(imgW), float64(worldH)/float64(imgH))
	imgOptions.GeoM.Scale(float64(cam.Zoom), float64(cam.Zoom))
	sx, sy := cam.WorldToScreen(0, 0)
	imgOptions.GeoM.Translate(float64(sx), float64(sy))
	imgOptions.Filter = ebiten.FilterLinear
	imgOptions.ColorScale.SetWithColor(color.RGBA{R: 100, G: 100, B: 100, A: 200})
	screen.DrawImage(m.ebitenImg, &imgOptions)
}

// LoadMask converts the collision image into a boolean lookup table so movement checks can test safe cells without repeatedly decoding pixel colours.
func (m *Map) LoadMask() {

	mapImageMaskFile, err := os.Open(m.ImageMask)
	if err != nil {
		panic(err)
	}

	defer func(mapImageMaskFile *os.File) {
		err := mapImageMaskFile.Close()
		if err != nil {
			panic(err)
		}
	}(mapImageMaskFile)

	m.imgMask, _, err = image.Decode(mapImageMaskFile)
	if err != nil {
		panic(err)
	}

	// Save safe squares at load-time to prevent RGBA.at() overhead
	bounds := m.imgMask.Bounds()
	m.mw, m.mh = bounds.Dx()*mapScale, bounds.Dy()*mapScale
	m.safe = make([]bool, m.mw*m.mh)

	for y := 0; y < m.mh; y++ {
		for x := 0; x < m.mw; x++ {
			r, g, b, _ := m.imgMask.At(bounds.Min.X+x/mapScale, bounds.Min.Y+y/mapScale).RGBA()
			m.safe[y*m.mw+x] = !(r == 0 && g == 0 && b == 0)
		}
	}
}

// Resize adjusts the map's dimensions while preserving the existing safe and unsafe areas as closely as possible.
func (m *Map) Resize(width, height int) {
	if width <= 0 || height <= 0 {
		panic("map dimensions must be positive")
	}
	if width == m.mw && height == m.mh {
		return
	}

	oldWidth, oldHeight, oldSafe := m.mw, m.mh, m.safe
	m.safe = make([]bool, width*height)
	for y := range height {
		sourceY := y * oldHeight / height
		for x := range width {
			sourceX := x * oldWidth / width
			m.safe[y*width+x] = oldSafe[sourceY*oldWidth+sourceX]
		}
	}
	m.mw, m.mh = width, height
}

// IsSafe checks whether a location can be used for movement, preventing agents from entering blocked areas.
func (m *Map) IsSafe(x, y int) bool {

	if x < 0 || x >= m.mw {
		panic("x is out of bounds")
	}
	if y < 0 || y >= m.mh {
		panic("y is out of bounds")
	}

	return m.safe[y*m.mw+x]
}

// Used to prevent invalid paths when building the Flow Fields
func (m *Map) canStep(x, y, dx, dy int) bool {
	nx, ny := x+dx, y+dy
	if nx < 0 || nx >= m.mw || ny < 0 || ny >= m.mh || !m.IsSafe(nx, ny) {
		return false
	}
	if dx != 0 && dy != 0 { // no corner cutting
		return m.IsSafe(nx, y) && m.IsSafe(x, ny)
	}
	return true
}

func (m *Map) CanStep(x, y, dx, dy int) bool {
	return m.canStep(x, y, dx, dy)
}

func (m *Map) BuildFlowField(cx, cy int) []int32 {
	distances := make([]int32, m.mw*m.mh)
	for i := range distances {
		distances[i] = -1
	}

	// BFS (Breadth First Search) each tile to the town centre (cx, cy)
	queue := make([]int32, 0, m.mw*m.mh)
	start := cy*m.mw + cx
	distances[start] = 0
	queue = append(queue, int32(start))

	for head := 0; head < len(queue); head++ {
		current := int(queue[head])
		x, y := current%m.mw, current/m.mw
		for _, d := range directions {
			if !m.canStep(x, y, d[0], d[1]) {
				continue
			}
			ni := (y+d[1])*m.mw + (x + d[0])
			if distances[ni] == -1 {
				distances[ni] = distances[current] + 1
				queue = append(queue, int32(ni))
			}
		}
	}
	return distances
}
