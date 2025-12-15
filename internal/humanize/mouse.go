package humanize

import (
	"math"
	"math/rand"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

type Point struct {
	X, Y float64
}

type MouseController struct {
	page            *rod.Page
	overshootFactor float64
	currentPos      Point
}

func NewMouseController(page *rod.Page, overshootFactor float64) *MouseController {
	return &MouseController{
		page:            page,
		overshootFactor: overshootFactor,
		currentPos:      Point{X: 0, Y: 0},
	}
}

func NewMouseControllerWithConfig(overshootFactor float64) *MouseController {
	return &MouseController{
		page:            nil,
		overshootFactor: overshootFactor,
		currentPos:      Point{X: 0, Y: 0},
	}
}

func (m *MouseController) SetPage(page *rod.Page) {
	m.page = page
}

func (m *MouseController) MoveToElement(el *rod.Element) error {
	box, err := el.Shape()
	if err != nil {
		return err
	}

	quads := box.Quads
	if len(quads) == 0 || len(quads[0]) < 8 {
		return el.ScrollIntoView()
	}

	centerX := (quads[0][0] + quads[0][2] + quads[0][4] + quads[0][6]) / 4
	centerY := (quads[0][1] + quads[0][3] + quads[0][5] + quads[0][7]) / 4

	offsetX := (rand.Float64() - 0.5) * 10
	offsetY := (rand.Float64() - 0.5) * 10

	target := Point{X: centerX + offsetX, Y: centerY + offsetY}
	return m.MoveTo(target)
}

func (m *MouseController) MoveTo(target Point) error {
	points := m.generateBezierPath(m.currentPos, target)

	if rand.Float64() < m.overshootFactor {
		overshoot := m.calculateOvershoot(target)
		points = append(points, m.generateBezierPath(target, overshoot)...)
		points = append(points, m.generateCorrectionPath(overshoot, target)...)
	}

	for i, pt := range points {
		delay := m.calculateStepDelay(i, len(points))
		time.Sleep(delay)

		err := m.page.Mouse.MoveTo(proto.NewPoint(pt.X, pt.Y))
		if err != nil {
			return err
		}
	}

	m.currentPos = target
	return nil
}

func (m *MouseController) generateBezierPath(start, end Point) []Point {
	numPoints := 20 + rand.Intn(30)

	cp1 := Point{
		X: start.X + (end.X-start.X)*0.25 + (rand.Float64()-0.5)*50,
		Y: start.Y + (end.Y-start.Y)*0.1 + (rand.Float64()-0.5)*30,
	}
	cp2 := Point{
		X: start.X + (end.X-start.X)*0.75 + (rand.Float64()-0.5)*50,
		Y: start.Y + (end.Y-start.Y)*0.9 + (rand.Float64()-0.5)*30,
	}

	points := make([]Point, numPoints)
	for i := 0; i < numPoints; i++ {
		t := float64(i) / float64(numPoints-1)
		points[i] = cubicBezier(start, cp1, cp2, end, t)

		points[i].X += (rand.Float64() - 0.5) * 2
		points[i].Y += (rand.Float64() - 0.5) * 2
	}

	return points
}

func cubicBezier(p0, p1, p2, p3 Point, t float64) Point {
	u := 1 - t
	tt := t * t
	uu := u * u
	uuu := uu * u
	ttt := tt * t

	x := uuu*p0.X + 3*uu*t*p1.X + 3*u*tt*p2.X + ttt*p3.X
	y := uuu*p0.Y + 3*uu*t*p1.Y + 3*u*tt*p2.Y + ttt*p3.Y

	return Point{X: x, Y: y}
}

func (m *MouseController) calculateOvershoot(target Point) Point {
	distance := math.Sqrt(math.Pow(target.X-m.currentPos.X, 2) + math.Pow(target.Y-m.currentPos.Y, 2))
	overshootDistance := distance * (0.05 + rand.Float64()*0.1)

	angle := math.Atan2(target.Y-m.currentPos.Y, target.X-m.currentPos.X)
	angle += (rand.Float64() - 0.5) * 0.3

	return Point{
		X: target.X + overshootDistance*math.Cos(angle),
		Y: target.Y + overshootDistance*math.Sin(angle),
	}
}

func (m *MouseController) generateCorrectionPath(start, end Point) []Point {
	numPoints := 5 + rand.Intn(10)
	points := make([]Point, numPoints)

	for i := 0; i < numPoints; i++ {
		t := float64(i) / float64(numPoints-1)
		t = easeOutQuad(t)

		points[i] = Point{
			X: start.X + (end.X-start.X)*t + (rand.Float64()-0.5)*1,
			Y: start.Y + (end.Y-start.Y)*t + (rand.Float64()-0.5)*1,
		}
	}

	return points
}

func easeOutQuad(t float64) float64 {
	return 1 - (1-t)*(1-t)
}

func (m *MouseController) calculateStepDelay(step, total int) time.Duration {
	baseDelay := 5 + rand.Intn(15)

	progress := float64(step) / float64(total)
	if progress < 0.2 {
		baseDelay = int(float64(baseDelay) * (1 + (0.2-progress)*2))
	} else if progress > 0.8 {
		baseDelay = int(float64(baseDelay) * (1 + (progress-0.8)*2))
	}

	return time.Duration(baseDelay) * time.Millisecond
}

func (m *MouseController) Click() error {
	time.Sleep(time.Duration(30+rand.Intn(70)) * time.Millisecond)
	return m.page.Mouse.Click(proto.InputMouseButtonLeft, 1)
}

func (m *MouseController) ClickElement(el *rod.Element) error {
	if err := m.MoveToElement(el); err != nil {
		return err
	}

	time.Sleep(time.Duration(100+rand.Intn(200)) * time.Millisecond)

	return m.Click()
}

func (m *MouseController) Hover(duration time.Duration) error {
	jitter := time.Duration(rand.Intn(500)) * time.Millisecond
	time.Sleep(duration + jitter)
	return nil
}

func (m *MouseController) RandomWander(bounds Point) error {
	target := Point{
		X: m.currentPos.X + (rand.Float64()-0.5)*bounds.X,
		Y: m.currentPos.Y + (rand.Float64()-0.5)*bounds.Y,
	}
	return m.MoveTo(target)
}

func (m *MouseController) HoverWithMicroMovements(el *rod.Element, duration time.Duration) error {
	if err := m.MoveToElement(el); err != nil {
		return err
	}

	startTime := time.Now()
	for time.Since(startTime) < duration {
		microMove := Point{
			X: m.currentPos.X + (rand.Float64()-0.5)*3,
			Y: m.currentPos.Y + (rand.Float64()-0.5)*3,
		}
		if err := m.page.Mouse.MoveTo(proto.NewPoint(microMove.X, microMove.Y)); err != nil {
			return err
		}
		time.Sleep(time.Duration(50+rand.Intn(100)) * time.Millisecond)
	}

	return nil
}
