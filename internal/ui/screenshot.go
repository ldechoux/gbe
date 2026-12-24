package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ldechoux/gbe/internal/gb"
)

// DefaultScreenshotDir is ~/Pictures/gbe.
func DefaultScreenshotDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "screenshots"
	}
	return filepath.Join(home, "Pictures", "gbe")
}

// Screenshot renders the last frame of the console (DMG shades through pal,
// CGB colors corrected or not), each Game Boy pixel becoming a scale x scale
// block.
func Screenshot(console *gb.GameBoy, pal *Palette, correct bool, scale int) *image.RGBA {
	pix := make([]byte, gb.ScreenWidth*gb.ScreenHeight*4)
	frameRGBA(pix, consoleFrame(console), pal, correct)
	return scaleImage(pix, scale)
}

// scaleImage turns a 160x144 RGBA frame into an image scaled scale times.
func scaleImage(pix []byte, scale int) *image.RGBA {
	scale = max(1, scale)
	img := image.NewRGBA(image.Rect(0, 0, gb.ScreenWidth*scale, gb.ScreenHeight*scale))
	for y := range gb.ScreenHeight * scale {
		row := img.Pix[y*img.Stride:]
		for x := range gb.ScreenWidth * scale {
			copy(row[x*4:x*4+4], pix[((y/scale)*gb.ScreenWidth+x/scale)*4:])
		}
	}
	return img
}

// screenshotFolder is where the screenshots go: the folder given at launch,
// or chosen in the menu, or the default one.
func (g *Game) screenshotFolder() string {
	return firstDir(g.shotDir, g.cfg.ScreenshotDir, DefaultScreenshotDir)
}

// firstDir is the folder given, else the one chosen, else the default one.
func firstDir(given, chosen string, def func() string) string {
	switch {
	case given != "":
		return given
	case chosen != "":
		return chosen
	}
	return def()
}

// captureName builds "<title>-YYYYMMDD-HHMMSS" from the game title.
func captureName(title string, t time.Time) string {
	slug := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		}
		return '-'
	}, strings.TrimSpace(title))
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "gbe"
	}
	return fmt.Sprintf("%s-%s", slug, t.Format("20060102-150405"))
}

// newCapture creates a file named after the game in dir, with create, which
// must fail when the file exists: another name is then tried. It returns the
// path used.
func newCapture(dir, title, ext string, now time.Time, create func(path string) error) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := captureName(title, now)
	for i := 1; ; i++ {
		name := base + ext
		if i > 1 {
			name = fmt.Sprintf("%s-%d%s", base, i, ext)
		}
		path := filepath.Join(dir, name)
		if err := create(path); !os.IsExist(err) {
			return path, err
		}
	}
}

// saveScreenshot writes img into dir without overwriting an existing file
// and returns the path used.
func saveScreenshot(dir, title string, img image.Image, now time.Time) (string, error) {
	return newCapture(dir, title, ".png", now, func(path string) error {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	})
}
