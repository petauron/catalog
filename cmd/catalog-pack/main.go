// catalog-pack builds a Vastora package from a verified native release archive.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/petauron/catalog/catalog"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) (resultErr error) {
	f := flag.NewFlagSet("catalog-pack", flag.ContinueOnError)
	input := f.String("input", "", "source native archive")
	hash := f.String("sha256", "", "source archive SHA-256 from the verified release")
	output := f.String("output", "", "new .vast package path")
	component := f.String("component", "", "distribution component ID")
	version := f.String("version", "", "release version, including leading v")
	revision := f.Uint64("revision", 0, "package revision")
	arch := f.String("arch", "", "linux package architecture")
	verifyOnly := f.Bool("verify-only", false, "validate the native archive without repackaging")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *input == "" || *hash == "" || *arch == "" ||
		(!*verifyOnly && (*output == "" || *component == "" || *version == "" || *revision == 0 || *revision > (1<<32)-1)) ||
		(*verifyOnly && (*output != "" || *component != "" || *version != "" || *revision != 0)) {
		return errors.New("catalog-pack: input, approved hash, new output, component, version, revision and architecture are required")
	}
	source, err := os.Open(*input)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > catalog.MaxArtifactBytes {
		return errors.New("catalog-pack: source must be a bounded regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(source, catalog.MaxArtifactBytes+1))
	if err != nil {
		return err
	}
	if *verifyOnly {
		return catalog.VerifyNativePackageSource(*arch, *hash, raw)
	}
	destination, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		resultErr = errors.Join(resultErr, destination.Close())
		if resultErr != nil {
			resultErr = errors.Join(resultErr, os.Remove(*output))
		}
	}()
	id := catalog.DistributionReleaseID{Component: *component, Version: *version, Revision: uint32(*revision)}
	return catalog.PackageVast(destination, id, *arch, *hash, raw)
}
