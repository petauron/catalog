package catalog

import (
	"context"
	"errors"
	"os"
)

// VerifyOfficialRepository uses exactly the online client's verification path,
// but resolves requests from a staged directory. It never contacts a network.
// The trusted root is independently supplied, not taken from that directory.
func VerifyOfficialRepository(ctx context.Context, directory, channel string, root []byte) (OfficialFetchResult, error) {
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return OfficialFetchResult{}, errors.New("catalog: invalid staged repository")
	}
	return fetchOfficial(ctx, "https://catalog.invalid/", channel, root, OfficialFetchState{}, repositoryTransport{directory})
}
