package browser

import (
	"fmt"
	"math/rand"

	"github.com/go-rod/rod"
	"github.com/user/linkedin-automation/internal/config"
)

type StealthInjector struct {
	cfg *config.BrowserConfig
}

func NewStealthInjector(cfg *config.BrowserConfig) *StealthInjector {
	return &StealthInjector{cfg: cfg}
}

func (s *StealthInjector) Apply(page *rod.Page) error {
	scripts := []string{
		s.webdriverScript(),
		s.chromeRuntimeScript(),
		s.permissionsScript(),
		s.pluginsScript(),
		s.languagesScript(),
		s.canvasNoiseScript(),
		s.webglScript(),
		s.batteryScript(),
		s.screenResolutionScript(),
		s.hardwareConcurrencyScript(),
		s.deviceMemoryScript(),
	}

	for _, script := range scripts {
		if _, err := page.Eval(script); err != nil {
			return fmt.Errorf("injecting stealth script: %w", err)
		}
	}

	return nil
}

func (s *StealthInjector) webdriverScript() string {
	return `() => {
		Object.defineProperty(navigator, 'webdriver', {
			get: () => undefined
		});
		
		delete navigator.__proto__.webdriver;
		
		const originalQuery = window.navigator.permissions.query;
		window.navigator.permissions.query = (parameters) => (
			parameters.name === 'notifications' ?
				Promise.resolve({ state: Notification.permission }) :
				originalQuery(parameters)
		);
	}`
}

func (s *StealthInjector) chromeRuntimeScript() string {
	return `() => {
		window.chrome = {
			runtime: {
				connect: () => {},
				sendMessage: () => {},
				onMessage: {
					addListener: () => {},
					removeListener: () => {}
				}
			},
			loadTimes: function() {},
			csi: function() {},
			app: {}
		};
	}`
}

func (s *StealthInjector) permissionsScript() string {
	return `() => {
		const originalQuery = window.navigator.permissions.query;
		window.navigator.permissions.query = (parameters) => {
			if (parameters.name === 'notifications') {
				return Promise.resolve({ state: Notification.permission });
			}
			return originalQuery(parameters);
		};
	}`
}

func (s *StealthInjector) pluginsScript() string {
	return `() => {
		Object.defineProperty(navigator, 'plugins', {
			get: () => {
				const plugins = [
					{name: 'Chrome PDF Plugin', filename: 'internal-pdf-viewer', description: 'Portable Document Format'},
					{name: 'Chrome PDF Viewer', filename: 'mhjfbmdgcfjbbpaeojofohoefgiehjai', description: ''},
					{name: 'Native Client', filename: 'internal-nacl-plugin', description: ''}
				];
				plugins.item = (index) => plugins[index];
				plugins.namedItem = (name) => plugins.find(p => p.name === name);
				plugins.refresh = () => {};
				return plugins;
			}
		});

		Object.defineProperty(navigator, 'mimeTypes', {
			get: () => {
				const mimeTypes = [
					{type: 'application/pdf', suffixes: 'pdf', description: 'Portable Document Format'},
					{type: 'application/x-google-chrome-pdf', suffixes: 'pdf', description: 'Portable Document Format'}
				];
				mimeTypes.item = (index) => mimeTypes[index];
				mimeTypes.namedItem = (name) => mimeTypes.find(m => m.type === name);
				return mimeTypes;
			}
		});
	}`
}

func (s *StealthInjector) languagesScript() string {
	return `() => {
		Object.defineProperty(navigator, 'languages', {
			get: () => ['en-US', 'en']
		});
	}`
}

func (s *StealthInjector) canvasNoiseScript() string {
	noise := rand.Float64()*0.0001 + 0.0001
	return fmt.Sprintf(`() => {
		const originalToDataURL = HTMLCanvasElement.prototype.toDataURL;
		HTMLCanvasElement.prototype.toDataURL = function(type) {
			if (type === 'image/png') {
				const context = this.getContext('2d');
				if (context) {
					const imageData = context.getImageData(0, 0, this.width, this.height);
					for (let i = 0; i < imageData.data.length; i += 4) {
						imageData.data[i] += Math.floor(Math.random() * %f * 255);
					}
					context.putImageData(imageData, 0, 0);
				}
			}
			return originalToDataURL.apply(this, arguments);
		};

		const originalGetImageData = CanvasRenderingContext2D.prototype.getImageData;
		CanvasRenderingContext2D.prototype.getImageData = function() {
			const imageData = originalGetImageData.apply(this, arguments);
			for (let i = 0; i < imageData.data.length; i += 4) {
				imageData.data[i] += Math.floor(Math.random() * 2);
			}
			return imageData;
		};
	}`, noise)
}

func (s *StealthInjector) webglScript() string {
	vendors := []string{
		"Google Inc. (Intel)",
		"Google Inc. (NVIDIA)",
		"Google Inc. (AMD)",
	}
	renderers := []string{
		"ANGLE (Intel, Intel(R) UHD Graphics 630 Direct3D11 vs_5_0 ps_5_0)",
		"ANGLE (NVIDIA, NVIDIA GeForce GTX 1660 Direct3D11 vs_5_0 ps_5_0)",
		"ANGLE (AMD, AMD Radeon RX 580 Series Direct3D11 vs_5_0 ps_5_0)",
	}

	idx := rand.Intn(len(vendors))
	vendor := vendors[idx]
	renderer := renderers[idx]

	return fmt.Sprintf(`() => {
		const getParameter = WebGLRenderingContext.prototype.getParameter;
		WebGLRenderingContext.prototype.getParameter = function(parameter) {
			if (parameter === 37445) {
				return '%s';
			}
			if (parameter === 37446) {
				return '%s';
			}
			return getParameter.call(this, parameter);
		};

		const getParameter2 = WebGL2RenderingContext.prototype.getParameter;
		WebGL2RenderingContext.prototype.getParameter = function(parameter) {
			if (parameter === 37445) {
				return '%s';
			}
			if (parameter === 37446) {
				return '%s';
			}
			return getParameter2.call(this, parameter);
		};
	}`, vendor, renderer, vendor, renderer)
}

func (s *StealthInjector) batteryScript() string {
	level := 0.5 + rand.Float64()*0.4
	charging := rand.Float64() > 0.5

	return fmt.Sprintf(`() => {
		navigator.getBattery = async function() {
			return {
				charging: %t,
				chargingTime: Infinity,
				dischargingTime: %d,
				level: %f,
				addEventListener: () => {},
				removeEventListener: () => {}
			};
		};
	}`, charging, 3600+rand.Intn(7200), level)
}

func (s *StealthInjector) screenResolutionScript() string {
	widthOffset := rand.Intn(20) - 10
	heightOffset := rand.Intn(20) - 10

	return fmt.Sprintf(`() => {
		Object.defineProperty(screen, 'width', {
			get: () => %d
		});
		Object.defineProperty(screen, 'height', {
			get: () => %d
		});
		Object.defineProperty(screen, 'availWidth', {
			get: () => %d
		});
		Object.defineProperty(screen, 'availHeight', {
			get: () => %d
		});
		Object.defineProperty(screen, 'colorDepth', {
			get: () => 24
		});
		Object.defineProperty(screen, 'pixelDepth', {
			get: () => 24
		});
	}`, s.cfg.ScreenWidth+widthOffset, s.cfg.ScreenHeight+heightOffset,
		s.cfg.ScreenWidth+widthOffset, s.cfg.ScreenHeight+heightOffset-40)
}

func (s *StealthInjector) hardwareConcurrencyScript() string {
	cores := []int{4, 8, 12, 16}
	return fmt.Sprintf(`() => {
		Object.defineProperty(navigator, 'hardwareConcurrency', {
			get: () => %d
		});
	}`, cores[rand.Intn(len(cores))])
}

func (s *StealthInjector) deviceMemoryScript() string {
	memory := []int{4, 8, 16, 32}
	return fmt.Sprintf(`() => {
		Object.defineProperty(navigator, 'deviceMemory', {
			get: () => %d
		});
	}`, memory[rand.Intn(len(memory))])
}

func (s *StealthInjector) ApplyToPage(page *rod.Page) error {
	page.MustEvalOnNewDocument(s.webdriverScript())
	page.MustEvalOnNewDocument(s.chromeRuntimeScript())
	page.MustEvalOnNewDocument(s.permissionsScript())
	page.MustEvalOnNewDocument(s.pluginsScript())
	page.MustEvalOnNewDocument(s.languagesScript())
	page.MustEvalOnNewDocument(s.canvasNoiseScript())
	page.MustEvalOnNewDocument(s.webglScript())
	page.MustEvalOnNewDocument(s.batteryScript())
	page.MustEvalOnNewDocument(s.screenResolutionScript())
	page.MustEvalOnNewDocument(s.hardwareConcurrencyScript())
	page.MustEvalOnNewDocument(s.deviceMemoryScript())

	return nil
}
