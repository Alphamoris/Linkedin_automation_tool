package humanize

import (
	"math/rand"
	"time"
	"unicode"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/proto"
)

type KeyboardController struct {
	page           *rod.Page
	minDelay       int
	maxDelay       int
	typoChance     float64
	thinkingChance float64
}

func NewKeyboardController(page *rod.Page, minDelay, maxDelay int, typoChance, thinkingChance float64) *KeyboardController {
	return &KeyboardController{
		page:           page,
		minDelay:       minDelay,
		maxDelay:       maxDelay,
		typoChance:     typoChance,
		thinkingChance: thinkingChance,
	}
}

func NewKeyboardControllerWithConfig(minDelay, maxDelay int, typoChance, thinkingChance float64) *KeyboardController {
	return &KeyboardController{
		page:           nil,
		minDelay:       minDelay,
		maxDelay:       maxDelay,
		typoChance:     typoChance,
		thinkingChance: thinkingChance,
	}
}

func (k *KeyboardController) SetPage(page *rod.Page) {
	k.page = page
}

func (k *KeyboardController) Type(text string) error {
	for i, char := range text {
		if rand.Float64() < k.typoChance {
			if err := k.injectTypo(char); err != nil {
				return err
			}
		}

		if err := k.typeChar(char); err != nil {
			return err
		}

		delay := k.calculateDelay(i, len(text), char)
		time.Sleep(delay)

		if rand.Float64() < k.thinkingChance {
			time.Sleep(time.Duration(200+rand.Intn(500)) * time.Millisecond)
		}
	}
	return nil
}

func (k *KeyboardController) typeChar(char rune) error {
	return k.page.MustElement("body").Input(string(char))
}

func (k *KeyboardController) injectTypo(intended rune) error {
	typo := k.getAdjacentKey(intended)
	if typo == 0 {
		return nil
	}

	if err := k.page.Keyboard.Type(input.Key(typo)); err != nil {
		return err
	}

	time.Sleep(time.Duration(50+rand.Intn(150)) * time.Millisecond)

	pauseBeforeCorrection := time.Duration(100+rand.Intn(300)) * time.Millisecond
	time.Sleep(pauseBeforeCorrection)

	return k.page.Keyboard.Type(input.Backspace)
}

func (k *KeyboardController) getAdjacentKey(char rune) rune {
	adjacentKeys := map[rune][]rune{
		'a': {'s', 'q', 'z', 'w'},
		'b': {'v', 'n', 'g', 'h'},
		'c': {'x', 'v', 'd', 'f'},
		'd': {'s', 'f', 'e', 'r', 'x', 'c'},
		'e': {'w', 'r', 'd', 's'},
		'f': {'d', 'g', 'r', 't', 'c', 'v'},
		'g': {'f', 'h', 't', 'y', 'v', 'b'},
		'h': {'g', 'j', 'y', 'u', 'b', 'n'},
		'i': {'u', 'o', 'k', 'j'},
		'j': {'h', 'k', 'u', 'i', 'n', 'm'},
		'k': {'j', 'l', 'i', 'o', 'm'},
		'l': {'k', 'o', 'p'},
		'm': {'n', 'j', 'k'},
		'n': {'b', 'm', 'h', 'j'},
		'o': {'i', 'p', 'k', 'l'},
		'p': {'o', 'l'},
		'q': {'w', 'a'},
		'r': {'e', 't', 'd', 'f'},
		's': {'a', 'd', 'w', 'e', 'z', 'x'},
		't': {'r', 'y', 'f', 'g'},
		'u': {'y', 'i', 'h', 'j'},
		'v': {'c', 'b', 'f', 'g'},
		'w': {'q', 'e', 'a', 's'},
		'x': {'z', 'c', 's', 'd'},
		'y': {'t', 'u', 'g', 'h'},
		'z': {'a', 's', 'x'},
	}

	lower := unicode.ToLower(char)
	if adjacent, ok := adjacentKeys[lower]; ok && len(adjacent) > 0 {
		typo := adjacent[rand.Intn(len(adjacent))]
		if unicode.IsUpper(char) {
			return unicode.ToUpper(typo)
		}
		return typo
	}
	return 0
}

func (k *KeyboardController) calculateDelay(position, total int, char rune) time.Duration {
	baseDelay := k.minDelay + rand.Intn(k.maxDelay-k.minDelay)

	if unicode.IsSpace(char) {
		baseDelay = int(float64(baseDelay) * 0.7)
	}

	if unicode.IsUpper(char) {
		baseDelay = int(float64(baseDelay) * 1.3)
	}

	if char == '.' || char == ',' || char == '!' || char == '?' {
		baseDelay = int(float64(baseDelay) * 1.5)
	}

	if position > 0 && position < total-1 {
		if rand.Float64() < 0.1 {
			baseDelay = int(float64(baseDelay) * (1.5 + rand.Float64()))
		}
	}

	return time.Duration(baseDelay) * time.Millisecond
}

func (k *KeyboardController) TypeInElement(el *rod.Element, text string) error {
	if err := el.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return err
	}

	time.Sleep(time.Duration(100+rand.Intn(200)) * time.Millisecond)

	return k.TypeDirect(text)
}

func (k *KeyboardController) TypeDirect(text string) error {
	for i, char := range text {
		if rand.Float64() < k.typoChance {
			typo := k.getAdjacentKey(char)
			if typo != 0 {
				if err := k.page.Keyboard.Type(input.Key(typo)); err != nil {
					return err
				}
				time.Sleep(time.Duration(50+rand.Intn(150)) * time.Millisecond)
				time.Sleep(time.Duration(100+rand.Intn(300)) * time.Millisecond)
				if err := k.page.Keyboard.Type(input.Backspace); err != nil {
					return err
				}
				time.Sleep(time.Duration(30+rand.Intn(70)) * time.Millisecond)
			}
		}

		if err := k.page.Keyboard.Type(input.Key(char)); err != nil {
			return err
		}

		delay := k.calculateDelay(i, len(text), char)
		time.Sleep(delay)

		if rand.Float64() < k.thinkingChance {
			time.Sleep(time.Duration(200+rand.Intn(500)) * time.Millisecond)
		}
	}
	return nil
}

func (k *KeyboardController) ClearField(el *rod.Element) error {
	if err := el.Click(proto.InputMouseButtonLeft, 3); err != nil {
		return err
	}
	time.Sleep(time.Duration(50+rand.Intn(100)) * time.Millisecond)
	return k.page.Keyboard.Type(input.Backspace)
}

func (k *KeyboardController) PressEnter() error {
	time.Sleep(time.Duration(100+rand.Intn(200)) * time.Millisecond)
	return k.page.Keyboard.Type(input.Enter)
}

func (k *KeyboardController) PressTab() error {
	time.Sleep(time.Duration(50+rand.Intn(100)) * time.Millisecond)
	return k.page.Keyboard.Type(input.Tab)
}

func (k *KeyboardController) PressEscape() error {
	return k.page.Keyboard.Type(input.Escape)
}

func (k *KeyboardController) SelectAll() error {
	return k.page.KeyActions().Press(input.ControlLeft).Type(input.KeyA).Release(input.ControlLeft).Do()
}

func (k *KeyboardController) TypeWithVariation(el *rod.Element, text string) error {
	if err := el.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return err
	}
	time.Sleep(time.Duration(100+rand.Intn(200)) * time.Millisecond)
	return k.TypeDirect(text)
}
