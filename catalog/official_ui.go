package catalog

import (
	"errors"
	"strings"

	"golang.org/x/mod/semver"
)

// Official UI assets are signed TUF targets owned by an application version.
// This is an application UI integration, not an installation allowlist.
const MaxOfficialUIBytes = 4 << 20

const officialGlivelaUIIdentityMinVersion = "v0.1.1"

func isOfficialUIAppID(appID string) bool {
	return appID == "meridian" || appID == "glivela"
}

func OfficialUITargetName(appID, version string) (string, error) {
	if !semverPattern.MatchString(version) {
		return "", errors.New("catalog: unsupported official UI identity")
	}
	switch appID {
	case "meridian":
		// Released targets through alpha.21 are immutable. This is a versioned
		// signing contract, not a fallback lookup under a second asset name.
		brand := "glivela"
		if semver.Compare("v"+version, "v0.1.0-alpha.21") <= 0 {
			brand = "meridian"
		}
		return "ui-" + brand + "-" + version + ".js", nil
	case "glivela":
		// The new official controller identity only owns post-cutover versions
		// and never shadows pre-cutover meridian target history.
		if semver.Compare("v"+version, officialGlivelaUIIdentityMinVersion) < 0 {
			return "", errors.New("catalog: unsupported official UI identity")
		}
		return "ui-glivela-" + version + ".js", nil
	default:
		return "", errors.New("catalog: unsupported official UI identity")
	}
}

func OfficialUIStylesheetTargetName(appID, version string) (string, error) {
	name, err := OfficialUITargetName(appID, version)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(name, ".js") + ".css", nil
}
