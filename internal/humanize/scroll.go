package humanize

import (
	"math"
	"math/rand"
	"time"

	"github.com/go-rod/rod"
)

type ScrollController struct {
	page     *rod.Page
	minDelay int
	maxDelay int
}

func NewScrollController(page *rod.Page, minDelay, maxDelay int) *ScrollController {
	return &ScrollController{
		page:     page,
		minDelay: minDelay,
		maxDelay: maxDelay,
	}
}

func NewScrollControllerWithConfig(minDelay, maxDelay int) *ScrollController {
	return &ScrollController{
		page:     nil,
		minDelay: minDelay,
		maxDelay: maxDelay,
	}
}

func (s *ScrollController) SetPage(page *rod.Page) {
	s.page = page
}

func (s *ScrollController) ScrollDown(distance int) error {
	return s.smoothScroll(distance, true)
}

func (s *ScrollController) ScrollUp(distance int) error {
	return s.smoothScroll(distance, false)
}

func (s *ScrollController) smoothScroll(totalDistance int, down bool) error {
	steps := 10 + rand.Intn(20)
	stepDistances := s.generateScrollSteps(totalDistance, steps)

	for i, dist := range stepDistances {
		scrollAmount := dist
		if !down {
			scrollAmount = -dist
		}

		err := s.page.Mouse.Scroll(0, float64(scrollAmount), 1)
		if err != nil {
			return err
		}

		delay := s.calculateScrollDelay(i, len(stepDistances))
		time.Sleep(delay)
	}

	if rand.Float64() < 0.15 {
		return s.microCorrection(!down)
	}

	return nil
}

func (s *ScrollController) generateScrollSteps(total, steps int) []int {
	distances := make([]int, steps)
	remaining := total

	for i := 0; i < steps; i++ {
		progress := float64(i) / float64(steps)

		var factor float64
		if progress < 0.3 {
			factor = easeInQuad(progress / 0.3)
		} else if progress > 0.7 {
			factor = easeOutQuad((progress - 0.7) / 0.3)
		} else {
			factor = 1.0
		}

		avgStep := float64(remaining) / float64(steps-i)
		step := int(avgStep * (0.7 + factor*0.6))
		step += rand.Intn(10) - 5

		if step < 5 {
			step = 5
		}
		if step > remaining {
			step = remaining
		}

		distances[i] = step
		remaining -= step
	}

	if remaining > 0 {
		distances[steps-1] += remaining
	}

	return distances
}

func easeInQuad(t float64) float64 {
	return t * t
}

func (s *ScrollController) calculateScrollDelay(step, total int) time.Duration {
	baseDelay := s.minDelay + rand.Intn(s.maxDelay-s.minDelay)

	progress := float64(step) / float64(total)
	if progress < 0.2 || progress > 0.8 {
		baseDelay = int(float64(baseDelay) * 1.3)
	}

	return time.Duration(baseDelay) * time.Millisecond
}

func (s *ScrollController) microCorrection(up bool) error {
	correctionAmount := 20 + rand.Intn(40)
	if up {
		correctionAmount = -correctionAmount
	}

	time.Sleep(time.Duration(100+rand.Intn(200)) * time.Millisecond)
	return s.page.Mouse.Scroll(0, float64(correctionAmount), 1)
}

func (s *ScrollController) ScrollToElement(el *rod.Element) error {
	if err := el.ScrollIntoView(); err != nil {
		return err
	}

	offset := rand.Intn(100) - 50
	if offset != 0 {
		time.Sleep(time.Duration(200+rand.Intn(300)) * time.Millisecond)
		return s.page.Mouse.Scroll(0, float64(offset), 1)
	}

	return nil
}

func (s *ScrollController) ScrollPage(pages float64) error {
	info, err := s.page.Info()
	if err != nil {
		return err
	}

	_ = info
	viewportHeight := 800
	distance := int(float64(viewportHeight) * pages)

	return s.ScrollDown(distance)
}

func (s *ScrollController) ScrollToBottom() error {
	maxScrolls := 20

	for i := 0; i < maxScrolls; i++ {
		prevHeight, err := s.getScrollHeight()
		if err != nil {
			return err
		}

		if err := s.ScrollDown(500 + rand.Intn(300)); err != nil {
			return err
		}

		time.Sleep(time.Duration(500+rand.Intn(500)) * time.Millisecond)

		newHeight, err := s.getScrollHeight()
		if err != nil {
			return err
		}

		if newHeight == prevHeight {
			break
		}
	}

	return nil
}

func (s *ScrollController) getScrollHeight() (int, error) {
	result, err := s.page.Eval(`() => document.documentElement.scrollHeight`)
	if err != nil {
		return 0, err
	}
	return int(result.Value.Int()), nil
}

func (s *ScrollController) RandomScroll() error {
	direction := rand.Float64() < 0.7
	distance := 100 + rand.Intn(400)

	if direction {
		return s.ScrollDown(distance)
	}
	return s.ScrollUp(distance)
}

func (s *ScrollController) ReadingScroll(contentHeight int) error {
	scrolled := 0

	for scrolled < contentHeight {
		readTime := time.Duration(1000+rand.Intn(3000)) * time.Millisecond
		time.Sleep(readTime)

		scrollAmount := 100 + rand.Intn(200)
		if scrolled+scrollAmount > contentHeight {
			scrollAmount = contentHeight - scrolled
		}

		if err := s.ScrollDown(scrollAmount); err != nil {
			return err
		}
		scrolled += scrollAmount

		if rand.Float64() < 0.1 {
			backAmount := 30 + rand.Intn(70)
			time.Sleep(time.Duration(300+rand.Intn(500)) * time.Millisecond)
			if err := s.ScrollUp(backAmount); err != nil {
				return err
			}
			time.Sleep(time.Duration(500+rand.Intn(1000)) * time.Millisecond)
			if err := s.ScrollDown(backAmount); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *ScrollController) WheelScroll(deltaY float64) error {
	steps := int(math.Abs(deltaY) / 50)
	if steps < 3 {
		steps = 3
	}

	for i := 0; i < steps; i++ {
		stepDelta := deltaY / float64(steps)
		if err := s.page.Mouse.Scroll(0, stepDelta, 1); err != nil {
			return err
		}
		time.Sleep(time.Duration(20+rand.Intn(40)) * time.Millisecond)
	}

	return nil
}
