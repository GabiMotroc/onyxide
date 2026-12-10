package deck

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"onyxide/features/proj"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func iconLevel(icon []byte, x, y int) int {
	pos := y*iconSize + x
	return int(icon[pos/4]>>(6-2*(pos%4))) & 3
}

func writeCustomIcon(t *testing.T, name string, img image.Image) string {
	t.Helper()
	if err := os.MkdirAll(iconsDir(), 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(iconsDir(), name+".png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEveryAppStyleHasABundledIconAndReadableColor(t *testing.T) {
	isolatedDataDir(t)
	for app, style := range appStyles {
		if _, err := loadIcon(style.icon); err != nil {
			t.Errorf("%s: %v", app, err)
		}
		if !hexColor.MatchString(style.color) {
			t.Errorf("%s: bad color %q", app, style.color)
		}
	}
}

func TestEveryBundledIconLoads(t *testing.T) {
	isolatedDataDir(t)
	builtin, _, err := iconNames()
	if err != nil {
		t.Fatal(err)
	}
	if len(builtin) < 50 {
		t.Fatalf("only %d bundled icons", len(builtin))
	}
	for _, name := range builtin {
		encoded, err := loadIcon(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(raw) != iconBytes {
			t.Errorf("%s: decoded to %d bytes, err %v", name, len(raw), err)
		}
	}
}

func TestProjectIcon(t *testing.T) {
	isolatedDataDir(t)
	cases := []struct{ app, location, want string }{
		{"rider", `C:\Work\Api\Api.sln`, "rider"},
		{"code", `H:\Projects\site`, "vscode"},
		{"Rider.cmd", `C:\a.sln`, "rider"},
		{`C:\Tools\rider64.exe`, `C:\a.sln`, "rider"},
		{"unknown", `C:\Work\Api.sln`, "dotnet"},
		{"unknown", `C:\Work\Api`, "folder"},
		{"unknown", `C:\Work\notes.txt`, "file"},
	}
	for _, c := range cases {
		if got := projectIcon(c.app, c.location); got != c.want {
			t.Errorf("projectIcon(%q, %q) = %q, want %q", c.app, c.location, got, c.want)
		}
	}
}

func TestCustomIconOverridesAppIconAndBuiltin(t *testing.T) {
	isolatedDataDir(t)
	opaque := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			opaque.Set(x, y, color.White)
		}
	}
	opaque.Set(2, 2, color.Black)
	writeCustomIcon(t, "code", opaque)
	writeCustomIcon(t, "rider", opaque)

	if got := projectIcon("code", `C:\a`); got != "code" {
		t.Errorf("projectIcon used %q, want the custom icon", got)
	}
	custom, err := loadIcon("rider")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	bundled, err := loadIcon("rider")
	if err != nil {
		t.Fatal(err)
	}
	if custom == bundled {
		t.Error("custom rider icon did not replace the bundled one")
	}
}

func TestPackIconUsesAlphaWhenTransparent(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	for y := 0; y < iconSize; y++ {
		for x := 0; x < iconSize/2; x++ {
			img.Set(x, y, color.NRGBA{A: 255})
		}
	}
	icon := packIcon(img)
	if iconLevel(icon, 0, 0) != 3 || iconLevel(icon, iconSize-1, 0) != 0 {
		t.Errorf("levels = %d and %d, want 3 and 0", iconLevel(icon, 0, 0), iconLevel(icon, iconSize-1, 0))
	}
}

func TestPackIconOpaqueUsesDifferenceFromBackground(t *testing.T) {
	for name, bg := range map[string]color.Gray{"light": {Y: 255}, "dark": {Y: 0}} {
		img := image.NewRGBA(image.Rect(0, 0, iconSize, iconSize))
		for y := 0; y < iconSize; y++ {
			for x := 0; x < iconSize; x++ {
				if x < iconSize/2 {
					img.Set(x, y, bg)
				} else {
					img.Set(x, y, color.Gray{Y: 255 - bg.Y})
				}
			}
		}
		icon := packIcon(img)
		if iconLevel(icon, 0, 0) != 0 || iconLevel(icon, iconSize-1, 0) != 3 {
			t.Errorf("%s background: levels %d and %d", name, iconLevel(icon, 0, 0), iconLevel(icon, iconSize-1, 0))
		}
	}
}

func TestPackIconKeepsAspectAndCentres(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 320, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 320; x++ {
			img.Set(x, y, color.NRGBA{A: 255})
		}
	}
	img.Set(0, 0, color.NRGBA{}) // One clear pixel makes this an image with transparency.
	icon := packIcon(img)
	if iconLevel(icon, 16, 0) != 0 || iconLevel(icon, 16, 7) != 0 {
		t.Error("wide image was not letterboxed at the top")
	}
	if iconLevel(icon, 16, 8) != 3 || iconLevel(icon, 16, 23) != 3 {
		t.Error("wide image is missing from the middle")
	}
	if iconLevel(icon, 16, 24) != 0 {
		t.Error("wide image was not letterboxed at the bottom")
	}
}

func TestPackIconHandlesTinyAndOffsetImages(t *testing.T) {
	img := image.NewNRGBA(image.Rect(5, 5, 7, 6))
	img.Set(5, 5, color.NRGBA{A: 255})
	icon := packIcon(img)
	if iconLevel(icon, 8, 16) != 3 || iconLevel(icon, 24, 16) != 0 {
		t.Errorf("levels = %d and %d, want 3 and 0", iconLevel(icon, 8, 16), iconLevel(icon, 24, 16))
	}
}

func TestSolidOpaqueImageHasNoShape(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.NRGBA{A: 255})
		}
	}
	if got := iconLevel(packIcon(img), 16, 16); got != 0 {
		t.Errorf("level = %d, want 0", got)
	}
}

func TestLoadIconErrors(t *testing.T) {
	isolatedDataDir(t)
	if _, err := loadIcon("nope"); err == nil || !strings.Contains(err.Error(), "onyxide deck icons") {
		t.Errorf("unknown name: %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.png")
	if err := os.WriteFile(bad, []byte("not a png"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadIcon(bad); err == nil {
		t.Error("loadIcon accepted a broken PNG")
	}
	if _, err := loadIcon(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Error("loadIcon accepted a missing file")
	}
}

func TestConfigRejectsUnknownIcon(t *testing.T) {
	isolatedDataDir(t)
	_, err := parseConfig([]byte(`{"pages":[{"name":"a","buttons":[{"label":"x","run":"a","icon":"nope"}]}]}`))
	if err == nil {
		t.Error("parseConfig accepted an unknown icon")
	}
	if _, err := parseConfig([]byte(`{"pages":[{"name":"a","buttons":[{"label":"x","run":"a","icon":"git"}]}]}`)); err != nil {
		t.Errorf("parseConfig rejected a bundled icon: %v", err)
	}
}

func TestProjectButtonsShowTheIDE(t *testing.T) {
	isolatedDataDir(t)
	cfg := Config{Rows: 2, Cols: 3, Pages: []Page{{Name: "P", Source: sourceOnyx}}}
	projects := []proj.Project{
		{AppType: "rider", Location: `C:\Work\Api\Api.sln`, Score: 5},
		{AppType: "code", Location: `C:\Work\Api`, Score: 2},
	}
	buttons := buildScreens(cfg, projects)[0].Buttons

	rider, code := buttons[0], buttons[1]
	if rider.Label != "Api" || rider.Sub != "Rider" || rider.Icon != "rider" || rider.Color != "#9c1c6b" {
		t.Errorf("rider button = %+v", rider)
	}
	if code.Label != "Api" || code.Sub != "VS Code" || code.Icon != "vscode" || code.Color != "#0a6ebd" {
		t.Errorf("code button = %+v", code)
	}
}

func TestPageColorOverridesAppColor(t *testing.T) {
	isolatedDataDir(t)
	cfg := Config{Rows: 2, Cols: 3, Pages: []Page{{Name: "P", Source: sourceOnyx, Color: "#111111"}}}
	buttons := buildScreens(cfg, []proj.Project{{AppType: "rider", Location: "/a"}})[0].Buttons
	if buttons[0].Color != "#111111" {
		t.Errorf("color = %q", buttons[0].Color)
	}
}
