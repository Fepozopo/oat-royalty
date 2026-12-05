// Package update checks GitHub Releases and installs verified desktop updates.
package update

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	repository    = "Fepozopo/oat-royalty"
	latestURL     = "https://api.github.com/repos/" + repository + "/releases/latest"
	downloadURL   = "https://github.com/" + repository + "/releases/download/"
	maxMetadata   = 1 << 20
	maxAssetBytes = 128 << 20
	stagePrefix   = ".oat-royalty-update-"
	payloadName   = "payload"
	macBundleName = "oat_royalty.app"
)

// versionFile is also read by the macOS packaging target.
//
//go:embed VERSION
var versionFile string

// Version returns the installed release version embedded at build time.
func Version() string { return strings.TrimSpace(versionFile) }

// Release describes the latest stable release and, when installable, its platform asset.
type Release struct {
	url     string
	Version string
	size    int64
	digest  [sha256.Size]byte
}

// CanInstall reports whether the release is newer and has a verified source of asset metadata.
func (r Release) CanInstall() bool { return r.url != "" }

// githubRelease is the subset of the latest-release API used to select and verify an update.
type githubRelease struct {
	Tag       string `json:"tag_name"`
	Immutable bool   `json:"immutable"`
	Assets    []struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	} `json:"assets"`
}

// client bounds requests and restricts GitHub's asset redirects to HTTPS.
var client = &http.Client{
	Timeout: 2 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) >= 10 {
			return errors.New("invalid GitHub redirect")
		}
		return nil
	},
}

// Check returns the latest stable version and its matching asset if installable.
// A zero release and nil error mean that no stable release has been published.
func Check(ctx context.Context) (Release, error) {
	var asset string
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		asset = "oat_royalty-darwin-arm64.zip"
	case "windows/amd64", "windows/arm64":
		asset = "oat_royalty-" + runtime.GOARCH + ".exe"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return check(ctx, client, latestURL, Version(), asset)
}

// check fetches the latest stable release from endpoint using client and ctx.
// It retains the latest version even if the release is not newer than installed
// or assetName is not installable.
func check(ctx context.Context, client *http.Client, endpoint, installed, assetName string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNotFound:
		return Release{}, nil
	case http.StatusOK:
	default:
		return Release{}, fmt.Errorf("GitHub returned %s", res.Status)
	}
	var metadata githubRelease
	// GitHub returns one JSON object; use v2's strict defaults and bound the bytes read.
	if err := json.UnmarshalRead(io.LimitReader(res.Body, maxMetadata), &metadata); err != nil {
		return Release{}, fmt.Errorf("read GitHub release: %w", err)
	}
	version, hasPrefix := strings.CutPrefix(metadata.Tag, "v")
	latest, valid := parseVersion(version)
	if !hasPrefix || !valid {
		return Release{}, errors.New("GitHub release must have a vMAJOR.MINOR.PATCH tag")
	}
	r := Release{Version: version}
	current, valid := parseVersion(installed)
	if !valid {
		return r, errors.New("installed version is not MAJOR.MINOR.PATCH")
	}
	if !newer(latest, current) {
		return r, nil
	}
	if assetName == "" {
		return r, errors.New("automatic installation is not supported on this platform")
	}
	if !metadata.Immutable {
		return r, errors.New("automatic installation requires an immutable GitHub release")
	}
	for _, asset := range metadata.Assets {
		if asset.Name != assetName {
			continue
		}
		digest, ok := strings.CutPrefix(asset.Digest, "sha256:")
		if !ok || len(digest) != hex.EncodedLen(len(r.digest)) || asset.Size <= 0 || asset.Size > maxAssetBytes {
			return r, errors.New("GitHub asset has no usable SHA-256 digest or size")
		}
		if _, err := hex.Decode(r.digest[:], []byte(digest)); err != nil {
			return r, errors.New("GitHub asset has an invalid SHA-256 digest")
		}
		r.url, r.size = downloadURL+metadata.Tag+"/"+assetName, asset.Size
		return r, nil
	}
	return r, fmt.Errorf("GitHub release has no %s", assetName)
}

// parseVersion parses a stable SemVer core, rejecting noncanonical numeric components.
func parseVersion(version string) ([3]uint64, bool) {
	var parts [3]uint64
	components := strings.Split(version, ".")
	if len(components) != len(parts) {
		return parts, false
	}
	for i, component := range components {
		n, err := strconv.ParseUint(component, 10, 64)
		if err != nil || (len(component) > 1 && component[0] == '0') {
			return parts, false
		}
		parts[i] = n
	}
	return parts, true
}

// newer compares major, minor, and patch in that order, excluding equal versions.
func newer(latest, current [3]uint64) bool {
	for i, n := range latest {
		if n != current[i] {
			return n > current[i]
		}
	}
	return false
}

// stage downloads the asset beside the current install so its final rename stays on one volume.
// It returns the private staging directory; the caller owns its cleanup after success.
func (r Release) stage(ctx context.Context, client *http.Client, parent string) (string, error) {
	if !r.CanInstall() {
		return "", errors.New("no installable update")
	}
	dir, err := os.MkdirTemp(parent, stagePrefix)
	if err != nil {
		return "", err
	}
	if err := r.download(ctx, client, filepath.Join(dir, payloadName)); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

// download writes GitHub's asset to path and verifies its size and SHA-256 before use.
func (r Release) download(ctx context.Context, client *http.Client, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub download returned %s", res.Status)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(res.Body, r.size+1))
	if err != nil {
		return err
	}
	if n != r.size || [sha256.Size]byte(hash.Sum(nil)) != r.digest {
		return errors.New("download does not match the GitHub release asset")
	}
	return file.Sync()
}
