package deck

import (
	"bytes"
	"embed"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"onyxide/store"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	iconSize     = 32
	iconMaxInput = 4096
	iconBytes    = iconSize * iconSize / 4
)

//go:embed icons/*.png
var builtinIcons embed.FS

// appStyle is how projects opened with a known app look on the deck.
type appStyle struct {
	name  string
	icon  string
	color string
}

// appStyles uses the deck's palette, so every app sits well on the black background.
// It is keyed by the command Onyxide runs. Add an app here, or drop
// <command>.png in the icons folder to give any app an icon.
var appStyles = map[string]appStyle{
	"rider":         {"Rider", "rider", "#96407e"},
	"code":          {"VS Code", "vscode", "#2f6fa8"},
	"code-insiders": {"VS Code Insiders", "vscode", "#2a7f86"},
	"devenv":        {"Visual Studio", "visualstudio", "#6c4fa3"},
	"idea":          {"IntelliJ", "intellij", "#a83e4a"},
	"webstorm":      {"WebStorm", "webstorm", "#2a7f86"},
	"pycharm":       {"PyCharm", "pycharm", "#3b7d4f"},
	"goland":        {"GoLand", "goland", "#2f6fa8"},
	"clion":         {"CLion", "clion", "#2a7f86"},
	"rustrover":     {"RustRover", "rustrover", "#b5562f"},
	"phpstorm":      {"PhpStorm", "phpstorm", "#6c4fa3"},
	"rubymine":      {"RubyMine", "rubymine", "#a83e4a"},
	"datagrip":      {"DataGrip", "datagrip", "#3b7d4f"},
	"studio":        {"Android Studio", "androidstudio", "#3b7d4f"},
	"nvim":          {"Neovim", "neovim", "#3b7d4f"},
	"vim":           {"Vim", "vim", "#3b7d4f"},
	"subl":          {"Sublime Text", "sublime", "#a8722a"},
	"zed":           {"Zed", "zed", "#2f6fa8"},
	"cursor":        {"Cursor", "cursor", "#46505e"},
	"notepad++":     {"Notepad++", "notepadpp", "#3b7d4f"},
}

const defaultProjectColor = "#46505e"

func iconsDir() string {
	return filepath.Join(store.DataDir(), "icons")
}

// appKey reduces how an app was registered to its bare command,
// e.g. C:\Tools\rider64.exe -> rider.
func appKey(app string) string {
	base := strings.ToLower(app[strings.LastIndexAny(app, `/\`)+1:])
	for _, ext := range []string{".exe", ".cmd", ".bat"} {
		base = strings.TrimSuffix(base, ext)
	}
	return strings.TrimSuffix(base, "64")
}

func styleForApp(app string) appStyle {
	key := appKey(app)
	if style, ok := appStyles[key]; ok {
		return style
	}
	return appStyle{name: app, color: defaultProjectColor}
}

// projectIcon shows which app will open the project, because that is what
// separates two projects with the same name. Unknown apps fall back to the kind
// of thing being opened.
func projectIcon(app, location string) string {
	key := appKey(app)
	if customIconExists(key) {
		return key
	}
	if icon := styleForApp(app).icon; icon != "" {
		return icon
	}
	switch strings.ToLower(filepath.Ext(strings.ReplaceAll(location, `\`, "/"))) {
	case "":
		return "folder"
	case ".sln", ".slnx", ".csproj", ".fsproj", ".vbproj":
		return "dotnet"
	}
	return "file"
}

func customIconExists(name string) bool {
	_, err := os.Stat(filepath.Join(iconsDir(), name+".png"))
	return err == nil
}

func isIconPath(icon string) bool {
	return strings.ContainsAny(icon, `/\`) || strings.EqualFold(filepath.Ext(icon), ".png")
}

// loadIcon returns an icon ready to send to the board. It takes a path to a PNG,
// or a name, which looks in the icons folder before the bundled set.
func loadIcon(icon string) (string, error) {
	data, err := readIconFile(icon)
	if err != nil {
		return "", err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("icon %q is not a valid PNG: %w", icon, err)
	}
	size := img.Bounds().Size()
	if size.X > iconMaxInput || size.Y > iconMaxInput {
		return "", fmt.Errorf("icon %q is too large: %dx%d", icon, size.X, size.Y)
	}
	return base64.StdEncoding.EncodeToString(packIcon(img)), nil
}

func readIconFile(icon string) ([]byte, error) {
	if isIconPath(icon) {
		data, err := os.ReadFile(icon)
		if err != nil {
			return nil, fmt.Errorf("icon %q: %w", icon, err)
		}
		return data, nil
	}
	if data, err := os.ReadFile(filepath.Join(iconsDir(), icon+".png")); err == nil {
		return data, nil
	}
	data, err := builtinIcons.ReadFile("icons/" + icon + ".png")
	if err != nil {
		return nil, fmt.Errorf(`unknown icon %q (see: onyxide deck icons)`, icon)
	}
	return data, nil
}

// packIcon scales an image to fit the icon square and stores it as 2 bits per
// pixel, top-left first. The board tints those four shades with the text colour,
// so every icon stays readable on any button colour.
func packIcon(img image.Image) []byte {
	coverage := coverageOf(img)
	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	out := make([]byte, iconBytes)
	if srcW == 0 || srcH == 0 {
		return out
	}

	dstW, dstH := iconSize, iconSize
	if srcW > srcH {
		dstH = max(1, iconSize*srcH/srcW)
	} else if srcH > srcW {
		dstW = max(1, iconSize*srcW/srcH)
	}
	offX, offY := (iconSize-dstW)/2, (iconSize-dstH)/2

	for y := 0; y < dstH; y++ {
		y0, y1 := scaledRange(y, dstH, srcH)
		for x := 0; x < dstW; x++ {
			x0, x1 := scaledRange(x, dstW, srcW)
			sum, count := 0, 0
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					sum += coverage(bounds.Min.X+sx, bounds.Min.Y+sy)
					count++
				}
			}
			level := (sum/count*3 + 127) / 255
			pos := (y+offY)*iconSize + x + offX
			out[pos/4] |= byte(level) << (6 - 2*(pos%4))
		}
	}
	return out
}

// scaledRange gives the source pixels behind one destination pixel, always at least one.
func scaledRange(i, dst, src int) (int, int) {
	from := i * src / dst
	to := (i + 1) * src / dst
	if to <= from {
		to = from + 1
	}
	return from, to
}

// coverageOf returns how much of each pixel (0-255) belongs to the icon. Icons
// with transparency use it directly. Opaque ones have no alpha to go on, so the
// shape is whatever differs from the top-left corner's background.
func coverageOf(img image.Image) func(x, y int) int {
	bounds := img.Bounds()
	transparent := false
	for y := bounds.Min.Y; y < bounds.Max.Y && !transparent; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a < 0xF000 {
				transparent = true
				break
			}
		}
	}
	if transparent {
		return func(x, y int) int {
			_, _, _, a := img.At(x, y).RGBA()
			return int(a >> 8)
		}
	}
	background := luminance(img, bounds.Min.X, bounds.Min.Y)
	return func(x, y int) int {
		diff := luminance(img, x, y) - background
		if diff < 0 {
			diff = -diff
		}
		return diff
	}
}

func luminance(img image.Image, x, y int) int {
	r, g, b, _ := img.At(x, y).RGBA()
	return int((299*(r>>8) + 587*(g>>8) + 114*(b>>8)) / 1000)
}

// iconNames lists every usable icon name, with those from the icons folder last
// marked as custom.
func iconNames() (builtin, custom []string, err error) {
	entries, err := fs.ReadDir(builtinIcons, "icons")
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		builtin = append(builtin, strings.TrimSuffix(e.Name(), ".png"))
	}
	userEntries, err := os.ReadDir(iconsDir())
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	for _, e := range userEntries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".png") {
			custom = append(custom, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		}
	}
	sort.Strings(builtin)
	sort.Strings(custom)
	return builtin, custom, nil
}
