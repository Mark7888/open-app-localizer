package update

import (
	"fmt"
	"runtime"
	"strings"
)

// assetPrefix starts every published file name (SPEC §20.2).
const assetPrefix = "OpenAppLocalizer-"

// AssetName is the file this machine installs: the names the desktop
// workflow gives its outputs (OpenAppLocalizer-<platform>.zip / .exe /
// .tar.gz).
//
// An Intel build running under Rosetta on Apple Silicon asks for the arm64
// build, so its next update moves it onto the native one.
func AssetName() (string, error) {
	return assetName(runtime.GOOS, runtime.GOARCH, translated())
}

func assetName(goos, goarch string, rosetta bool) (string, error) {
	switch {
	case goos == "darwin" && (goarch == "arm64" || rosetta):
		return assetPrefix + "macOS-arm64.zip", nil
	case goos == "darwin" && goarch == "amd64":
		return assetPrefix + "macOS-x64.zip", nil
	case goos == "windows" && goarch == "amd64":
		return assetPrefix + "Windows-x64.exe", nil
	case goos == "linux" && goarch == "amd64":
		return assetPrefix + "Linux-amd64.tar.gz", nil
	case goos == "linux" && goarch == "arm64":
		return assetPrefix + "Linux-arm64.tar.gz", nil
	}
	return "", fmt.Errorf("update: no builds are published for %s/%s", goos, goarch)
}

// platformOf is the platform part of an asset name ("macOS-arm64"), which is
// also how the desktop workflow names a platform's artifact.
func platformOf(asset string) string {
	p := strings.TrimPrefix(asset, assetPrefix)
	for _, ext := range []string{".tar.gz", ".zip", ".exe"} {
		p = strings.TrimSuffix(p, ext)
	}
	return p
}
