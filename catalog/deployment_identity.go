package catalog

import "strconv"

// PackageHistoryKey binds the upstream version to an immutable recipe revision.
func PackageHistoryKey(version string, revision int) string {
	return version + "#" + strconv.Itoa(revision)
}
