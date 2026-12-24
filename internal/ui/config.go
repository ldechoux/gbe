package ui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/ldechoux/gbe/internal/audiofx"
	"github.com/ldechoux/gbe/internal/gb"
	"github.com/ldechoux/gbe/internal/i18n"
	"github.com/ldechoux/gbe/internal/ui/scaler"
)

// Config holds the user preferences persisted between runs.
type Config struct {
	Palette string `json:"palette"`
	// ColorCorrection makes Game Boy Color games look like on the real
	// screen instead of showing their raw, oversaturated colors.
	ColorCorrection bool `json:"color_correction"`
	// Language is the code of the user interface language (see i18n).
	Language string `json:"language"`
	Scale    int    `json:"scale"`
	// Filter draws the picture on the screen (see scaler.Filters).
	Filter string `json:"filter"`
	// Ghosting blends each frame with the previous one, like the LCD (see
	// ghostingModes).
	Ghosting   string `json:"ghosting"`
	Fullscreen bool   `json:"fullscreen"`
	// Monitor is the name of the monitor the window opens on, e.g. a TV
	// (empty: the primary one), and MonitorIndex its position among them,
	// which tells apart monitors with the same name.
	Monitor      string  `json:"monitor"`
	MonitorIndex int     `json:"monitor_index"`
	Volume       float64 `json:"volume"`
	// Stereo and AudioFilter shape the sound for the listener (see
	// audiofx.StereoModes and audiofx.Filters).
	Stereo      string `json:"stereo"`
	AudioFilter string `json:"audio_filter"`
	// MenuSounds plays a sound as the menus are used (see menusound).
	MenuSounds bool                  `json:"menu_sounds"`
	Keys       map[string]ebiten.Key `json:"keys"` // button or action name -> key
	// Gamepad maps button and action names to standard layout gamepad buttons.
	Gamepad map[string]padButton `json:"gamepad"`
	// Vibration is when the gamepads shake (see vibrationModes): with the
	// motor of rumble cartridges (Pokemon Pinball...), and in all games
	// from the sounds of shocks.
	Vibration string `json:"vibration"`
	// VibrationStrength is how hard they shake, in percent of the full
	// strength of the gamepad motors: minStrength to maxStrength, in steps
	// of strengthStep.
	VibrationStrength int `json:"vibration_strength"`
	// Screenshot is the key combination that saves a PNG of the screen.
	Screenshot Hotkey `json:"screenshot"`
	// Record is the one that starts and ends the recording of a video, as
	// the gamepad button of actionRecord.
	Record Hotkey `json:"record"`
	// ScreenshotDir and VideoDir are the folders of the screenshots and of
	// the videos chosen in the menu; "" for the default ones.
	ScreenshotDir string `json:"screenshot_dir"`
	VideoDir      string `json:"video_dir"`
	// FastForwardSpeed is how many frames run per frame while fast forwarding.
	FastForwardSpeed int `json:"fast_forward_speed"`
	// ColorizeDMG runs the DMG games on a Game Boy Color, which colorizes
	// them, instead of their original hardware (when the model is left to
	// auto). Off by default.
	ColorizeDMG bool `json:"colorize_dmg"`
	// CompatPalettes is the palette chosen for a colorized DMG game, by
	// title (see compatPaletteID). Absent: the one the boot ROM picks.
	CompatPalettes map[string]string `json:"compat_palettes"`
	// Recent are the last games played, the latest first, which the drop
	// screen offers to launch again (see maxRecent).
	Recent []RecentGame `json:"recent"`
	// BootROMDir is the folder of the boot ROMs chosen in the menu, searched
	// before the default ones (see rom.BootROMSearch); "" for none.
	BootROMDir string `json:"boot_rom_dir"`
	// GamesDir is the folder of the games chosen in the menu, listed on its
	// Games page (see library); "" for none.
	GamesDir string `json:"games_dir"`
	// CameraImage is the picture the sensor of the Game Boy Camera sees,
	// chosen on its page of the menu or dropped on the window; "" for none:
	// the sensor sees noise.
	CameraImage string `json:"camera_image"`
	// CameraMirror flips that picture left to right, as in a mirror.
	CameraMirror bool `json:"camera_mirror"`
	// CameraSource is what the camera sees: the picture (cameraImage, the
	// default) or a webcam (cameraWebcam).
	CameraSource string `json:"camera_source"`
	// CameraDevice is the webcam (webcam.Device.ID); "" for the default
	// one of the system.
	CameraDevice string `json:"camera_device"`
	// LinkAddress is the IPv4 address last typed on the Address page of
	// the link cable, to join a gbe the local network search does not
	// find; "" for none.
	LinkAddress string `json:"link_address"`
}

// RecentGame is a game of Config.Recent.
type RecentGame struct {
	Path  string `json:"path"`  // absolute
	Title string `json:"title"` // from the cartridge header
}

// Ghosting modes (Config.Ghosting), in the order of the menu.
const (
	ghostingOff      = "off"
	ghostingSimple   = "simple"
	ghostingAccurate = "accurate"
)

var ghostingModes = []string{ghostingOff, ghostingSimple, ghostingAccurate}

// Vibration modes (Config.Vibration), in the order of the menu.
const (
	vibrationOff       = "off"
	vibrationCartridge = "cartridge" // rumble cartridges only
	vibrationAll       = "all"       // also the other games, from their sounds
)

var vibrationModes = []string{vibrationOff, vibrationCartridge, vibrationAll}

// Bounds, step and default of Config.VibrationStrength: the default is in
// the middle. Under minStrength, small motors barely move.
const (
	minStrength     = 40
	maxStrength     = 80
	strengthStep    = 5
	defaultStrength = (minStrength + maxStrength) / 2
)

// loadVibration reads the vibration setting of a config file: one of
// vibrationModes, or a boolean before the modes, on being the cartridges
// only. Otherwise it is the default, off.
func loadVibration(raw json.RawMessage) string {
	var on bool
	if json.Unmarshal(raw, &on) == nil {
		if on {
			return vibrationCartridge
		}
		return vibrationOff
	}
	var mode string
	if json.Unmarshal(raw, &mode) == nil && slices.Contains(vibrationModes, mode) {
		return mode
	}
	return vibrationOff
}

// ghostMode is the scaler mode of a Config.Ghosting value.
func ghostMode(mode string) scaler.GhostMode {
	switch mode {
	case ghostingSimple:
		return scaler.GhostSimple
	case ghostingAccurate:
		return scaler.GhostAccurate
	}
	return scaler.GhostOff
}

// loadGhosting reads the ghosting setting of a config file: one of
// ghostingModes, or true (simple) and false (off) from the versions with an
// on/off setting. Anything else is off.
func loadGhosting(raw json.RawMessage) string {
	var on bool
	if json.Unmarshal(raw, &on) == nil && on {
		return ghostingSimple
	}
	var mode string
	if json.Unmarshal(raw, &mode) == nil && slices.Contains(ghostingModes, mode) {
		return mode
	}
	return ghostingOff
}

// Emulator actions held like the Game Boy buttons, bound in Keys and
// Gamepad next to them.
const (
	actionFastForward = "FastForward"
	actionRewind      = "Rewind"
	// actionRecord is a press, on the gamepad only: the keyboard has a
	// combination of keys (Config.Record).
	actionRecord = "Record"
)

const (
	minFastForward = 2
	maxFastForward = 8
)

// bindingNames lists the Game Boy buttons, then the actions, in the order of
// the controls page.
func bindingNames() []string {
	names := make([]string, 0, len(gb.Buttons)+2)
	for _, b := range gb.Buttons {
		names = append(names, b.String())
	}
	return append(names, actionFastForward, actionRewind)
}

// padBindingNames does the same for the gamepad.
func padBindingNames() []string { return append(bindingNames(), actionRecord) }

func defaultKeys() map[string]ebiten.Key {
	return map[string]ebiten.Key{
		gb.ButtonUp.String():     ebiten.KeyArrowUp,
		gb.ButtonDown.String():   ebiten.KeyArrowDown,
		gb.ButtonLeft.String():   ebiten.KeyArrowLeft,
		gb.ButtonRight.String():  ebiten.KeyArrowRight,
		gb.ButtonA.String():      ebiten.KeyX,
		gb.ButtonB.String():      ebiten.KeyZ,
		gb.ButtonStart.String():  ebiten.KeyEnter,
		gb.ButtonSelect.String(): ebiten.KeyShiftRight,
		actionFastForward:        ebiten.KeyTab,
		actionRewind:             ebiten.KeyBackspace,
	}
}

// DefaultConfig returns the out-of-the-box settings.
func DefaultConfig() *Config {
	return &Config{
		Palette:           Palettes[0].ID,
		ColorCorrection:   true,
		Vibration:         vibrationOff,
		VibrationStrength: defaultStrength,
		Language:          i18n.Default,
		Scale:             4,
		Filter:            scaler.Filters[0].ID,
		Ghosting:          ghostingOff,
		Volume:            0.5,
		Stereo:            audiofx.Stereo,
		AudioFilter:       audiofx.Off,
		MenuSounds:        true,
		Keys:              defaultKeys(),
		Gamepad:           defaultPad(),
		Screenshot:        defaultScreenshotHotkey(),
		Record:            defaultRecordHotkey(),
		FastForwardSpeed:  4,
		CompatPalettes:    map[string]string{},
	}
}

// DefaultConfigPath is <user config dir>/gbe/config.json.
func DefaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "gbe-config.json"
	}
	return filepath.Join(dir, "gbe", "config.json")
}

// LoadConfig reads the config at path. A missing file yields the defaults;
// missing or invalid entries are replaced by their default value.
func LoadConfig(path string) (*Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	var loaded struct {
		Config
		Screenshot      *Hotkey `json:"screenshot"`       // nil when absent
		Record          *Hotkey `json:"record"`           // same
		ColorCorrection *bool   `json:"color_correction"` // same
		ColorizeDMG     *bool   `json:"colorize_dmg"`     // same
		MenuSounds      *bool   `json:"menu_sounds"`      // same
		// Absent, it would read as 0: muted.
		Volume *float64 `json:"volume"`
		// A string, or a boolean before the ghosting modes: on was simple.
		Ghosting json.RawMessage `json:"ghosting"`
		// A string, or a boolean before the vibration modes.
		Vibration json.RawMessage `json:"vibration"`
	}
	if err := json.Unmarshal(data, &loaded); err != nil {
		return cfg, err
	}
	if loaded.Screenshot != nil && loaded.Screenshot.valid() {
		cfg.Screenshot = *loaded.Screenshot
	}
	switch {
	case loaded.Record != nil && loaded.Record.valid():
		cfg.Record = *loaded.Record
	case cfg.Record == cfg.Screenshot: // chosen before there were videos
		cfg.Record.Key = ebiten.KeyF4
	}
	if loaded.ColorCorrection != nil {
		cfg.ColorCorrection = *loaded.ColorCorrection
	}
	if loaded.ColorizeDMG != nil {
		cfg.ColorizeDMG = *loaded.ColorizeDMG
	}
	if loaded.Vibration != nil {
		cfg.Vibration = loadVibration(loaded.Vibration)
	}
	if s := loaded.VibrationStrength; s >= minStrength && s <= maxStrength && s%strengthStep == 0 {
		cfg.VibrationStrength = s
	}
	if loaded.MenuSounds != nil {
		cfg.MenuSounds = *loaded.MenuSounds
	}
	cfg.Ghosting, cfg.Fullscreen = loadGhosting(loaded.Ghosting), loaded.Fullscreen
	cfg.Monitor, cfg.MonitorIndex = loaded.Monitor, loaded.MonitorIndex
	if filepath.IsAbs(loaded.BootROMDir) {
		cfg.BootROMDir = loaded.BootROMDir
	}
	if filepath.IsAbs(loaded.GamesDir) {
		cfg.GamesDir = loaded.GamesDir
	}
	if filepath.IsAbs(loaded.ScreenshotDir) {
		cfg.ScreenshotDir = loaded.ScreenshotDir
	}
	if filepath.IsAbs(loaded.VideoDir) {
		cfg.VideoDir = loaded.VideoDir
	}
	if filepath.IsAbs(loaded.CameraImage) {
		cfg.CameraImage = loaded.CameraImage
	}
	cfg.CameraMirror = loaded.CameraMirror
	if loaded.CameraSource == cameraWebcam {
		cfg.CameraSource, cfg.CameraDevice = cameraWebcam, loaded.CameraDevice
	}
	if ip := net.ParseIP(loaded.LinkAddress); ip != nil && ip.To4() != nil {
		cfg.LinkAddress = ip.String()
	}
	for _, r := range loaded.Recent {
		if r.Path != "" && len(cfg.Recent) < maxRecent {
			cfg.Recent = append(cfg.Recent, r)
		}
	}
	for title, id := range loaded.CompatPalettes {
		if compatPaletteIndex(id) != gb.CompatAuto {
			cfg.CompatPalettes[title] = id
		}
	}
	if loaded.Palette != "" {
		cfg.Palette = Palettes[paletteIndex(loaded.Palette)].ID
	}
	if i18n.Has(loaded.Language) {
		cfg.Language = loaded.Language
	}
	if id, ok := scaler.ID(loaded.Filter); ok {
		cfg.Filter = id
	}
	if id, ok := audiofx.ID(audiofx.StereoModes, loaded.Stereo); ok {
		cfg.Stereo = id
	}
	if id, ok := audiofx.ID(audiofx.Filters, loaded.AudioFilter); ok {
		cfg.AudioFilter = id
	}
	if loaded.Scale >= 1 && loaded.Scale <= maxScale {
		cfg.Scale = loaded.Scale
	}
	if v := loaded.Volume; v != nil && *v >= 0 && *v <= 1 {
		cfg.Volume = *v
	}
	if loaded.FastForwardSpeed >= minFastForward && loaded.FastForwardSpeed <= maxFastForward {
		cfg.FastForwardSpeed = loaded.FastForwardSpeed
	}
	for name, btn := range loaded.Gamepad {
		if _, ok := cfg.Gamepad[name]; ok && btn != padNone {
			cfg.Gamepad[name] = btn
		}
	}
	if btn, ok := loaded.Gamepad[actionRecord]; !ok || btn == padNone {
		cfg.Gamepad[actionRecord] = freePadButton(cfg.Gamepad)
	}
	for name, key := range loaded.Keys {
		if _, ok := cfg.Keys[name]; ok {
			cfg.Keys[name] = key
		}
	}
	return cfg, nil
}

// Save writes the config to path, creating the directory if needed.
func (c *Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Key returns the key bound to a Game Boy button.
func (c *Config) Key(b gb.Button) ebiten.Key { return c.Keys[b.String()] }

// Bind assigns key to a button or action (see bindingNames). If another one
// used that key, it gets the previous key, so no two ever share a key.
func (c *Config) Bind(name string, key ebiten.Key) {
	old := c.Keys[name]
	for n, k := range c.Keys {
		if k == key {
			c.Keys[n] = old
		}
	}
	c.Keys[name] = key
}

// BindPad assigns a gamepad button to a button or action, swapping with the
// one that used it, like Bind.
func (c *Config) BindPad(name string, btn padButton) {
	old := c.Gamepad[name]
	for n, pb := range c.Gamepad {
		if pb == btn {
			c.Gamepad[n] = old
		}
	}
	c.Gamepad[name] = btn
}

// PadButton returns the gamepad button bound to a Game Boy button.
func (c *Config) PadButton(b gb.Button) padButton { return c.Gamepad[b.String()] }

// conflicts reports whether a button or action bound to key would also fire
// hotkey h (only possible when the hotkey has no modifier).
func (h Hotkey) conflicts(key ebiten.Key) bool { return !h.hasModifiers() && h.Key == key }

// bound reports whether key is assigned to a button or an action.
func (c *Config) bound(key ebiten.Key) bool {
	for _, k := range c.Keys {
		if k == key {
			return true
		}
	}
	return false
}
