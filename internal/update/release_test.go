package update

import (
	"crypto/sha256"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheck exposes the latest version while offering only newer immutable releases with a matching asset.
func TestCheck(t *testing.T) {
	const (
		asset  = "oat_royalty-amd64.exe"
		digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	)
	for _, tc := range []struct {
		name, tag, asset, digest string
		immutable                bool
		status                   int
		wantVersion, wantError   string
		wantInstall              bool
	}{
		{name: "not published", status: http.StatusNotFound},
		{name: "API failure", status: http.StatusForbidden, wantError: "403"},
		{name: "newer minor", tag: "v0.10.0", asset: asset, digest: digest, immutable: true, wantVersion: "0.10.0", wantInstall: true},
		{name: "equal", tag: "v0.9.1", wantVersion: "0.9.1"},
		{name: "older", tag: "v0.9.0", wantVersion: "0.9.0"},
		{name: "prerelease tag", tag: "v0.10.0-rc.1", wantError: "tag"},
		{name: "mutable", tag: "v0.10.0", asset: asset, digest: digest, wantVersion: "0.10.0", wantError: "immutable"},
		{name: "wrong architecture", tag: "v0.10.0", asset: "oat_royalty-arm64.exe", digest: digest, immutable: true, wantVersion: "0.10.0", wantError: asset},
		{name: "missing digest", tag: "v0.10.0", asset: asset, immutable: true, wantVersion: "0.10.0", wantError: "SHA-256"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Serve just the GitHub fields consumed by the release check, without contacting GitHub.
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.status != 0 {
					w.WriteHeader(tc.status)
					return
				}
				fmt.Fprintf(w, `{"tag_name":%q,"immutable":%t,"assets":[{"name":%q,"digest":%q,"size":123}]}`, tc.tag, tc.immutable, tc.asset, tc.digest)
			}))
			t.Cleanup(server.Close)
			r, err := check(t.Context(), server.Client(), server.URL, "0.9.1", asset)
			if r.Version != tc.wantVersion || r.CanInstall() != tc.wantInstall {
				t.Errorf("tag %q, asset %q: got version %q, installable %t; want version %q, installable %t (error: %v)", tc.tag, tc.asset, r.Version, r.CanInstall(), tc.wantVersion, tc.wantInstall, err)
			}
			if tc.wantError == "" && err != nil || tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Errorf("tag %q, HTTP status %d: got error %v, want error containing %q (empty means no error)", tc.tag, tc.status, err, tc.wantError)
			}
			if tc.wantInstall {
				const want = "https://github.com/Fepozopo/oat-royalty/releases/download/v0.10.0/oat_royalty-amd64.exe"
				if r.url != want {
					t.Errorf("tag %q, asset %q: got URL %q, want %q", tc.tag, tc.asset, r.url, want)
				}
			}
		})
	}
}

// TestCheckRejectsDuplicateMetadataFields verifies that ambiguous release metadata is not accepted.
func TestCheckRejectsDuplicateMetadataFields(t *testing.T) {
	const body = `{"tag_name":"v0.9.0","tag_name":"v0.10.0"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)

	r, err := check(t.Context(), server.Client(), server.URL, "0.9.1", "oat_royalty-amd64.exe")
	if r != (Release{}) || !errors.Is(err, jsontext.ErrDuplicateName) {
		t.Fatalf("metadata %s: got release %+v and error %v; want an empty release and a duplicate name error", body, r, err)
	}
}

// TestStageVerifiesAsset checks that only an exact match leaves a staged file on disk.
func TestStageVerifiesAsset(t *testing.T) {
	const payload = "release bytes"
	for _, tc := range []struct {
		name, body string
		wantStage  bool
	}{
		{name: "matches", body: payload, wantStage: true},
		{name: "same size, different bytes", body: "corrupt bytes"},
		{name: "truncated", body: payload[:len(payload)-1]},
		{name: "extra bytes", body: payload + "!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, tc.body)
			}))
			t.Cleanup(server.Close)
			parent := t.TempDir()
			r := Release{url: server.URL, size: int64(len(payload)), digest: sha256.Sum256([]byte(payload))}
			staged, err := r.stage(t.Context(), server.Client(), parent)
			if !tc.wantStage {
				entries, readErr := os.ReadDir(parent)
				if staged != "" || len(entries) != 0 || readErr != nil || err == nil || !strings.Contains(err.Error(), "does not match") {
					t.Fatalf("download %q: got stage %q, entries %v, download error %v, read error %v; want a verification failure and no stage", tc.body, staged, entries, err, readErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("download %q: got error %v, want a verified stage", tc.body, err)
			}
			got, err := os.ReadFile(filepath.Join(staged, payloadName))
			if err != nil || string(got) != payload {
				t.Fatalf("download %q: got staged contents %q (%v), want %q", tc.body, got, err, payload)
			}
		})
	}
}
