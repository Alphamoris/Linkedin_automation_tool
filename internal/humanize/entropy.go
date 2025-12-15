package humanize

import (
	"math/rand"
	"time"

	"github.com/go-rod/rod"
)

type EntropyInjector struct {
	page             *rod.Page
	mouse            *MouseController
	scroll           *ScrollController
	timing           *TimingController
	refreshChance    float64
	backNavChance    float64
	overscrollChance float64
}

func NewEntropyInjector(page *rod.Page, mouse *MouseController, scroll *ScrollController, timing *TimingController) *EntropyInjector {
	return &EntropyInjector{
		page:             page,
		mouse:            mouse,
		scroll:           scroll,
		timing:           timing,
		refreshChance:    0.02,
		backNavChance:    0.03,
		overscrollChance: 0.05,
	}
}

func NewEntropyInjectorWithConfig(mouse *MouseController, scroll *ScrollController, timing *TimingController) *EntropyInjector {
	return &EntropyInjector{
		page:             nil,
		mouse:            mouse,
		scroll:           scroll,
		timing:           timing,
		refreshChance:    0.02,
		backNavChance:    0.03,
		overscrollChance: 0.05,
	}
}

func (e *EntropyInjector) SetPage(page *rod.Page) {
	e.page = page
}

func (e *EntropyInjector) MaybeInjectEntropy() error {
	r := rand.Float64()

	switch {
	case r < e.refreshChance:
		return e.randomRefresh()
	case r < e.refreshChance+e.backNavChance:
		return e.backAndForward()
	case r < e.refreshChance+e.backNavChance+e.overscrollChance:
		return e.accidentalOverscroll()
	case r < 0.15:
		return e.randomPause()
	case r < 0.25:
		return e.cursorWander()
	}

	return nil
}

func (e *EntropyInjector) randomRefresh() error {
	e.timing.ThinkingPause()

	if err := e.page.Reload(); err != nil {
		return err
	}

	e.timing.PageTransitionWait()
	return e.page.WaitIdle(30 * time.Second)
}

func (e *EntropyInjector) backAndForward() error {
	e.timing.ThinkingPause()

	if err := e.page.NavigateBack(); err != nil {
		return nil
	}

	e.timing.WaitBetween(1000, 3000)

	if err := e.page.NavigateForward(); err != nil {
		return nil
	}

	e.timing.PageTransitionWait()
	return nil
}

func (e *EntropyInjector) accidentalOverscroll() error {
	overscrollAmount := 200 + rand.Intn(300)

	if err := e.scroll.ScrollDown(overscrollAmount); err != nil {
		return err
	}

	e.timing.WaitBetween(300, 800)

	correctionAmount := overscrollAmount + rand.Intn(50) - 25
	return e.scroll.ScrollUp(correctionAmount)
}

func (e *EntropyInjector) randomPause() error {
	pauseType := rand.Intn(3)

	switch pauseType {
	case 0:
		e.timing.ShortPause()
	case 1:
		e.timing.ThinkingPause()
	case 2:
		e.timing.LongPause()
	}

	return nil
}

func (e *EntropyInjector) cursorWander() error {
	wanderDistance := Point{
		X: float64(50 + rand.Intn(200)),
		Y: float64(50 + rand.Intn(150)),
	}

	return e.mouse.RandomWander(wanderDistance)
}

func (e *EntropyInjector) SimulateReading(contentLength int) error {
	e.timing.ReadingPause(contentLength)

	if rand.Float64() < 0.3 {
		smallScroll := 50 + rand.Intn(100)
		if rand.Float64() < 0.5 {
			return e.scroll.ScrollDown(smallScroll)
		}
		return e.scroll.ScrollUp(smallScroll)
	}

	return nil
}

func (e *EntropyInjector) SimulateDistraction() error {
	distractionTime := time.Duration(5000+rand.Intn(15000)) * time.Millisecond
	time.Sleep(distractionTime)

	if rand.Float64() < 0.3 {
		return e.cursorWander()
	}

	return nil
}

func (e *EntropyInjector) HoverRandomElement() error {
	scripts := []string{
		`document.querySelector('a')`,
		`document.querySelector('button')`,
		`document.querySelector('img')`,
		`document.querySelector('.pv-top-card')`,
	}

	script := scripts[rand.Intn(len(scripts))]
	el, err := e.page.Element(script)
	if err != nil || el == nil {
		return nil
	}

	hoverDuration := time.Duration(500+rand.Intn(1500)) * time.Millisecond
	return e.mouse.HoverWithMicroMovements(el, hoverDuration)
}

func (e *EntropyInjector) PartialFormFill(el *rod.Element, text string) error {
	partialLength := len(text)/2 + rand.Intn(len(text)/3)
	partialText := text[:partialLength]

	if err := el.Input(partialText); err != nil {
		return err
	}

	e.timing.ThinkingPause()

	return el.Input(text[partialLength:])
}

func (e *EntropyInjector) DoubleCheckAction() error {
	e.timing.WaitBetween(500, 1500)

	smallMove := Point{
		X: float64(rand.Intn(20) - 10),
		Y: float64(rand.Intn(20) - 10),
	}
	return e.mouse.RandomWander(smallMove)
}

func (e *EntropyInjector) SimulateTabSwitch() error {
	if rand.Float64() < 0.1 {
		e.timing.WaitBetween(3000, 10000)
	}
	return nil
}

func (e *EntropyInjector) InjectBeforeAction() error {
	actions := []func() error{
		e.randomPause,
		e.cursorWander,
		func() error { return nil },
		func() error { return nil },
	}

	action := actions[rand.Intn(len(actions))]
	return action()
}

func (e *EntropyInjector) InjectAfterAction() error {
	if rand.Float64() < 0.7 {
		return nil
	}

	actions := []func() error{
		e.randomPause,
		func() error { return e.SimulateReading(100) },
		e.cursorWander,
	}

	action := actions[rand.Intn(len(actions))]
	return action()
}

type SessionFatigue struct {
	startTime   time.Time
	actionCount int
}

func NewSessionFatigue() *SessionFatigue {
	return &SessionFatigue{
		startTime:   time.Now(),
		actionCount: 0,
	}
}

func (s *SessionFatigue) RecordAction() {
	s.actionCount++
}

func (s *SessionFatigue) GetFatigueMultiplier() float64 {
	sessionDuration := time.Since(s.startTime)
	hours := sessionDuration.Hours()

	fatigueFromTime := 1.0 + (hours * 0.1)
	fatigueFromActions := 1.0 + (float64(s.actionCount) * 0.005)

	multiplier := fatigueFromTime * fatigueFromActions
	if multiplier > 2.0 {
		multiplier = 2.0
	}

	return multiplier
}

func (s *SessionFatigue) ShouldTakeBreak() bool {
	if s.actionCount > 50 {
		return rand.Float64() < 0.1
	}
	if time.Since(s.startTime) > 2*time.Hour {
		return rand.Float64() < 0.2
	}
	return false
}

func (s *SessionFatigue) Reset() {
	s.startTime = time.Now()
	s.actionCount = 0
}
