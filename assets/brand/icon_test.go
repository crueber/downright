package brand_test

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crueber/downright/assets/brand"
)

func assertPNGSizeAndTransparency(t *testing.T, label string, data []byte, wantSize int) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("png.Decode(%s) failed: %v", label, err)
	}
	b := img.Bounds()
	if b.Dx() != wantSize || b.Dy() != wantSize {
		t.Fatalf("%s bounds = %dx%d, want %dx%d", label, b.Dx(), b.Dy(), wantSize, wantSize)
	}

	max := wantSize - 1
	corners := [][2]int{{0, 0}, {max, 0}, {0, max}, {max, max}}
	for _, pt := range corners {
		c := color.NRGBAModel.Convert(img.At(pt[0], pt[1])).(color.NRGBA)
		if c.A != 0 {
			t.Fatalf("%s expected transparent corner at (%d,%d), got alpha=%d", label, pt[0], pt[1], c.A)
		}
	}

	mid := wantSize / 2
	center := color.NRGBAModel.Convert(img.At(mid, mid)).(color.NRGBA)
	if center.A != 255 {
		t.Fatalf("%s expected opaque center at (%d,%d), got alpha=%d", label, mid, mid, center.A)
	}
}

func TestBrandPNGAndSVGAssets(t *testing.T) {
	assertPNGSizeAndTransparency(t, "brand.IconPNG", brand.IconPNG, 1024)
	assertPNGSizeAndTransparency(t, "brand.Icon256PNG", brand.Icon256PNG, 256)

	png512, err := os.ReadFile("icon-512.png")
	if err != nil {
		t.Fatalf("read icon-512.png: %v", err)
	}
	assertPNGSizeAndTransparency(t, "icon-512.png", png512, 512)

	if !strings.Contains(string(brand.IconSVG), "<svg") {
		t.Fatalf("brand.IconSVG missing <svg tag")
	}
}

func TestMacOSIconICNSAndBundleWiring(t *testing.T) {
	data, err := os.ReadFile("icon.icns")
	if err != nil {
		t.Fatalf("read icon.icns: %v", err)
	}
	if len(data) < 16 || string(data[:4]) != "icns" {
		t.Fatalf("icon.icns invalid header magic")
	}
	totalLen := binary.BigEndian.Uint32(data[4:8])
	if int(totalLen) != len(data) {
		t.Fatalf("icon.icns header length = %d, file size = %d", totalLen, len(data))
	}

	seen := map[string]bool{}
	pos := 8
	for pos+8 <= len(data) {
		ctype := string(data[pos : pos+4])
		clen := int(binary.BigEndian.Uint32(data[pos+4 : pos+8]))
		if clen < 8 || pos+clen > len(data) {
			t.Fatalf("corrupt icns chunk %q length %d at offset %d", ctype, clen, pos)
		}
		seen[ctype] = true
		pos += clen
	}
	if pos != len(data) {
		t.Fatalf("trailing bytes in icon.icns: parsed %d, total %d", pos, len(data))
	}

	for _, req := range []string{"ic07", "ic08", "ic09", "ic10"} {
		if !seen[req] {
			t.Fatalf("icon.icns missing required high-res chunk %s", req)
		}
	}

	plistBytes, err := os.ReadFile(filepath.Join("..", "..", "packaging", "macos", "Info.plist.tmpl"))
	if err != nil {
		t.Fatalf("read Info.plist.tmpl: %v", err)
	}
	plist := string(plistBytes)
	if !strings.Contains(plist, "<key>CFBundleIconFile</key>") || !strings.Contains(plist, "<string>AppIcon</string>") {
		t.Fatalf("Info.plist.tmpl must declare CFBundleIconFile AppIcon")
	}

	dmgScript, err := os.ReadFile(filepath.Join("..", "..", "packaging", "macos", "build-dmg.sh"))
	if err != nil {
		t.Fatalf("read build-dmg.sh: %v", err)
	}
	dmgStr := string(dmgScript)
	if !strings.Contains(dmgStr, "AppIcon.icns") {
		t.Fatalf("build-dmg.sh must install AppIcon.icns into Contents/Resources")
	}
	if strings.Contains(dmgStr, `mv "$RAW_ISO" "$OUT_DMG"`) {
		t.Fatalf("build-dmg.sh must not silently rename a raw ISO as .dmg")
	}
	for _, token := range []string{"dmg dmg", "koly", "tail -c 512", "head -c 4"} {
		if !strings.Contains(dmgStr, token) {
			t.Fatalf("build-dmg.sh missing real DMG production/validation token %q", token)
		}
	}
}

func TestWindowsIconICOAndSYSOAndNSISWiring(t *testing.T) {
	ico, err := os.ReadFile("icon.ico")
	if err != nil {
		t.Fatalf("read icon.ico: %v", err)
	}
	if len(ico) < 22 || ico[0] != 0 || ico[1] != 0 || ico[2] != 1 || ico[3] != 0 {
		t.Fatalf("icon.ico invalid ICONDIR header")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if count < 6 {
		t.Fatalf("icon.ico entry count = %d, want >= 6", count)
	}

	sizes := map[int]bool{}
	for i := 0; i < count; i++ {
		off := 6 + i*16
		if off+16 > len(ico) {
			t.Fatalf("icon.ico truncated directory entry %d", i)
		}
		w := int(ico[off])
		if w == 0 {
			w = 256
		}
		sizes[w] = true
	}
	for _, want := range []int{16, 32, 48, 64, 128, 256} {
		if !sizes[want] {
			t.Fatalf("icon.ico missing %dx%d size (have=%v)", want, want, sizes)
		}
	}

	sysoTargets := []struct {
		file    string
		machine uint16
	}{
		{"rsrc_windows_amd64.syso", pe.IMAGE_FILE_MACHINE_AMD64},
		{"rsrc_windows_arm64.syso", pe.IMAGE_FILE_MACHINE_ARM64},
	}
	for _, tc := range sysoTargets {
		p := filepath.Join("..", "..", "cmd", "downright", tc.file)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		if len(raw) < 60 {
			t.Fatalf("%s too small (%d bytes)", p, len(raw))
		}
		machine := binary.LittleEndian.Uint16(raw[0:2])
		if machine != tc.machine {
			t.Fatalf("%s COFF machine = 0x%x, want 0x%x", tc.file, machine, tc.machine)
		}
		if !bytes.Contains(raw, []byte(".rsrc")) {
			t.Fatalf("%s missing .rsrc section header", tc.file)
		}
	}

	nsi, err := os.ReadFile(filepath.Join("..", "..", "packaging", "windows", "installer.nsi"))
	if err != nil {
		t.Fatalf("read installer.nsi: %v", err)
	}
	nsiStr := string(nsi)
	for _, token := range []string{`Icon "${ICON_PATH}"`, `UninstallIcon "${ICON_PATH}"`, `"DisplayIcon"`} {
		if !strings.Contains(nsiStr, token) {
			t.Fatalf("installer.nsi missing %s", token)
		}
	}

	uninstallIdx := strings.Index(nsiStr, `Section "Uninstall"`)
	if uninstallIdx < 0 {
		t.Fatal("installer.nsi missing Uninstall section")
	}
	uninstall := nsiStr[uninstallIdx:]
	for _, ext := range []string{".md", ".markdown", ".mdown", ".mkd"} {
		if !strings.Contains(uninstall, `!insertmacro RemoveDownrightAssoc "`+ext+`"`) {
			t.Fatalf("installer.nsi Uninstall section does not clean up %s association", ext)
		}
	}
	for _, token := range []string{
		`DeleteRegKey HKCU "Software\Classes\Downright.Markdown"`,
		`DeleteRegValue HKCU "Software\RegisteredApplications" "Downright"`,
		`DeleteRegValue HKCU "Software\Classes\${EXT}\OpenWithProgids" "Downright.Markdown"`,
		`DeleteRegKey /ifempty HKCU "Software\Classes\${EXT}\OpenWithProgids"`,
		`DeleteRegKey /ifempty HKCU "Software\Classes\${EXT}"`,
		`!include "LogicLib.nsh"`,
	} {
		if !strings.Contains(nsiStr, token) {
			t.Fatalf("installer.nsi missing uninstall cleanup token %s", token)
		}
	}
}

func TestLinuxIconPackagingWiring(t *testing.T) {
	nfpmBytes, err := os.ReadFile(filepath.Join("..", "..", "packaging", "linux", "nfpm.yaml"))
	if err != nil {
		t.Fatalf("read nfpm.yaml: %v", err)
	}
	nfpm := string(nfpmBytes)
	for _, want := range []string{
		"/usr/share/icons/hicolor/scalable/apps/downright.svg",
		"/usr/share/icons/hicolor/256x256/apps/downright.png",
		"/usr/share/icons/hicolor/512x512/apps/downright.png",
		"libgtk-3-0",
		"libwebkit2gtk-4.1-0",
		"gtk3",
		"webkit2gtk4.1",
		"webkit2gtk-4.1",
		"hicolor-icon-theme",
		"archlinux:",
		"postinstall.sh",
		"postupgrade:",
		"overrides:",
	} {
		if !strings.Contains(nfpm, want) {
			t.Fatalf("nfpm.yaml missing packaging metadata %s", want)
		}
	}

	desktopBytes, err := os.ReadFile(filepath.Join("..", "..", "packaging", "linux", "downright.desktop"))
	if err != nil {
		t.Fatalf("read downright.desktop: %v", err)
	}
	desktop := string(desktopBytes)
	for _, want := range []string{
		"Keywords=",
		"Icon=downright",
		"StartupWMClass=downright",
	} {
		if !strings.Contains(desktop, want) {
			t.Fatalf("downright.desktop missing %s", want)
		}
	}

	postinstallBytes, err := os.ReadFile(filepath.Join("..", "..", "packaging", "linux", "postinstall.sh"))
	if err != nil {
		t.Fatalf("read postinstall.sh: %v", err)
	}
	postinstall := string(postinstallBytes)
	for _, want := range []string{
		"update-desktop-database",
		"gtk-update-icon-cache",
	} {
		if !strings.Contains(postinstall, want) {
			t.Fatalf("postinstall.sh missing %s", want)
		}
	}
	if strings.Contains(postinstall, "exit") {
		t.Fatalf("postinstall.sh must not call exit (pacman sources .INSTALL functions)")
	}

	appimageBytes, err := os.ReadFile(filepath.Join("..", "..", "packaging", "linux", "build-appimage.sh"))
	if err != nil {
		t.Fatalf("read build-appimage.sh: %v", err)
	}
	appimage := string(appimageBytes)
	for _, want := range []string{
		".DirIcon",
		"downright.png",
		"downright.svg",
		"hicolor/256x256/apps/downright.png",
		"hicolor/512x512/apps/downright.png",
		"hicolor/scalable/apps/downright.svg",
		"command -v appimagetool",
	} {
		if !strings.Contains(appimage, want) {
			t.Fatalf("build-appimage.sh missing %s", want)
		}
	}
	if strings.Contains(appimage, "appdir.tar.gz") {
		t.Fatalf("build-appimage.sh must not fall back to an AppDir tarball")
	}
}
