package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const appName = "The Go Bible"

// installApp puts a small app into ~/Applications. Opening it starts the book
// in a terminal window, or shows the book when it is running already.
func (a *App) installApp() error {
	if runtime.GOOS != "darwin" {
		return errors.New("this works on macOS only; run `pnpm start` in the golang-bible folder to start the book")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	app, err := writeApp(filepath.Join(home, "Applications"), a.catalog.BibleRoot)
	if err != nil {
		return err
	}
	a.printf("%s is in your Applications: %s\n", a.p.bold(appName), shortHome(app))
	a.printf("Press Cmd+Space, type %q and press Enter. You can also drag it to the Dock.\n", "Go Bible")
	return nil
}

// writeApp creates the app, or brings it up to date.
func writeApp(dir, root string) (string, error) {
	app := filepath.Join(dir, appName+".app")
	mark := filepath.Join(app, "Contents", "Resources", "Start.command")
	if exists(app) && !exists(mark) {
		return "", fmt.Errorf("%s exists already and isn't from dojo", app)
	}
	for name, file := range map[string]struct {
		text string
		mode os.FileMode
	}{
		"Contents/Info.plist":              {appInfo, 0o644},
		"Contents/MacOS/launch":            {appLaunch, 0o755},
		"Contents/Resources/book.txt":      {root, 0o644},
		"Contents/Resources/Start.command": {strings.ReplaceAll(appStart, "ROOT", shellQuote(root)), 0o755},
	} {
		path := filepath.Join(app, filepath.FromSlash(name))
		if err := writeFile(path, []byte(file.text)); err != nil {
			return "", err
		}
		if err := os.Chmod(path, file.mode); err != nil {
			return "", err
		}
	}
	return app, makeIcon(filepath.Join(root, "public", "icon-512.png"), filepath.Join(app, "Contents", "Resources", "icon.icns"))
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// makeIcon turns the picture into the format that the Dock uses.
func makeIcon(png, icns string) error {
	tmp, err := os.MkdirTemp("", "dojo-icon")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	set := filepath.Join(tmp, "icon.iconset")
	if err := os.Mkdir(set, 0o755); err != nil {
		return err
	}
	for name, size := range map[string]string{
		"icon_16x16.png": "16", "icon_16x16@2x.png": "32", "icon_32x32.png": "32", "icon_32x32@2x.png": "64",
		"icon_128x128.png": "128", "icon_128x128@2x.png": "256", "icon_256x256.png": "256", "icon_256x256@2x.png": "512", "icon_512x512.png": "512",
	} {
		if out, err := exec.Command("sips", "-z", size, size, png, "--out", filepath.Join(set, name)).CombinedOutput(); err != nil {
			return fmt.Errorf("could not make the icon: %w\n%s", err, out)
		}
	}
	if out, err := exec.Command("iconutil", "-c", "icns", set, "-o", icns).CombinedOutput(); err != nil {
		return fmt.Errorf("could not make the icon: %w\n%s", err, out)
	}
	return nil
}

const appInfo = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>` + appName + `</string>
	<key>CFBundleIdentifier</key><string>local.golang-bible.book</string>
	<key>CFBundleExecutable</key><string>launch</string>
	<key>CFBundleIconFile</key><string>icon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>1.0</string>
	<key>LSUIElement</key><true/>
</dict>
</plist>
`

// The book may be running. Then there is nothing to start.
const appLaunch = `#!/bin/sh
for port in ` + "3000 3001 3002 3003 3004 3005" + `; do
	if curl -s --max-time 1 "http://localhost:$port/dojo/api/list" | grep -qF "\"book\":\"$(cat "$(dirname "$0")/../Resources/book.txt")\""; then
		exec open "http://localhost:$port/"
	fi
done
exec open "$(dirname "$0")/../Resources/Start.command"
`

const appStart = `#!/bin/zsh -li
clear
echo "Starting The Go Bible. Leave this window open while you read."
echo
cd ROOT && go run -C tools/dojo . book
`
