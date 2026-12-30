package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

func tokenProxyForTest(t *testing.T) {
	t.Helper()
	old, oldOS, oldArch, oldGUI := TokenProxy, goos, goarch, GUI
	TokenProxy = true
	t.Cleanup(func() { TokenProxy, goos, goarch, GUI = old, oldOS, oldArch, oldGUI })
}

func TestTokenProxyReleaseUsesOnlyItsOwnAssets(t *testing.T) {
	tokenProxyForTest(t)
	// An older Mac must still use the fork's release and proof. Its app's
	// minimum macOS is checked at Stage, never by asking Magpie's feed.
	oldMacOS := appMacOS
	appMacOS = func() string { return "12.7.6" }
	t.Cleanup(func() { appMacOS = oldMacOS })
	before := settings.Load()
	t.Cleanup(func() { settings.Save(before) })
	const digest = "sha256:" + attestedSums
	var requests []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		fmt.Fprintf(w, `{"tag_name":"v0.2.4","body":"new version","assets":[
			{"name":"token-proxy-darwin-arm64.zip","digest":%q,"size":42,
			 "url":"https://unrelated.test/asset","browser_download_url":"https://unrelated.test/file"},
			{"name":"magpie-darwin-arm64.zip","digest":%q}]}`, digest, digest)
	}))
	defer srv.Close()
	oldAPI, oldWeb := githubAPI, githubWeb
	githubAPI, githubWeb = srv.URL, srv.URL
	t.Cleanup(func() { githubAPI, githubWeb = oldAPI, oldWeb })
	t.Setenv("MAGPIE_UPDATE_FEED", "http://127.0.0.1:1/official-feed")
	for _, source := range []string{"", settings.UpdateSourceSite, settings.UpdateSourceGitHub} {
		s := settings.Load()
		s.UpdateSource, s.UpdateChannel = source, settings.UpdateDaily
		if err := settings.Save(s); err != nil {
			t.Fatal(err)
		}
		for _, latest := range []func(context.Context) (*Release, error){Latest, LatestStable, func(ctx context.Context) (*Release, error) { return LatestEvery(ctx, "zh") }} {
			rel, err := latest(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			a := rel.Assets["token-proxy-darwin-arm64.zip"]
			if rel.Version != "0.2.4" || len(rel.Assets) != 1 || a.SHA256 != attestedSums || !a.tokenProxy || a.API != "" ||
				a.URL != srv.URL+"/"+tokenProxyRepo+"/releases/download/v0.2.4/token-proxy-darwin-arm64.zip" {
				t.Fatalf("wrong release: %+v, asset %+v", rel, a)
			}
			if Source() != settings.UpdateSourceGitHub || Channel() != "" {
				t.Fatalf("fork followed an upstream source or channel")
			}
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, path := range requests {
		if path != "/repos/"+tokenProxyRepo+"/releases/latest" {
			t.Fatalf("requested another release source: %s", path)
		}
	}
	if ReleasePage("0.2.4") != ManualReleases+"/tag/v0.2.4" {
		t.Fatal("notes linked to upstream")
	}
}

func TestTokenProxyRefusesInvalidReleaseMetadata(t *testing.T) {
	tokenProxyForTest(t)
	for _, body := range []string{
		`{"tag_name":"v0.2.4","draft":true}`,
		`{"tag_name":"v0.2.4","prerelease":true}`,
		`{"tag_name":"v0.2.4-dev"}`,
		`{"tag_name":"v0.2.4","assets":[{"name":"token-proxy-linux-arm64.tar.gz"}]}`,
		`{"tag_name":"v0.2.4","assets":[{"name":"token-proxy-linux-arm64.tar.gz","digest":"sha256:abc"}]}`,
	} {
		t.Run(body, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
			defer srv.Close()
			old := githubAPI
			githubAPI = srv.URL
			defer func() { githubAPI = old }()
			if _, err := Latest(context.Background()); err == nil {
				t.Fatal("invalid release accepted")
			}
		})
	}
}

func TestTokenProxyProofIsRequiredBeforeDownload(t *testing.T) {
	// Even a test-feed setting, an unreachable API, or a real Magpie proof
	// must never turn a fork update into an unchecked download.
	t.Setenv("MAGPIE_UPDATE_FEED", "http://127.0.0.1:1")
	proof := attestFixture(t)
	for _, code := range []int{200, 404, 429, 500} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			var downloaded atomic.Bool
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/file" {
					downloaded.Store(true)
					return
				}
				if !strings.HasPrefix(r.URL.Path, "/repos/"+tokenProxyRepo+"/attestations/sha256:") {
					t.Errorf("proof requested from wrong repository: %s", r.URL.Path)
				}
				w.WriteHeader(code)
				w.Write(proof)
			}))
			defer srv.Close()
			old := attestAPI
			attestAPI = srv.URL
			defer func() { attestAPI = old }()
			path := filepath.Join(t.TempDir(), "download")
			err := download(context.Background(), Asset{URL: srv.URL + "/file", SHA256: attestedSums, tokenProxy: true}, path)
			if err == nil || downloaded.Load() {
				t.Fatalf("unverified fork package downloaded: %v", err)
			}
		})
	}
}

func TestTokenProxyPlatformAssets(t *testing.T) {
	tokenProxyForTest(t)
	goarch = "arm64"
	for _, c := range []struct {
		os, want string
		gui      bool
	}{
		{"linux", "token-proxy-linux-arm64.tar.gz", true},
		{"windows", "token-proxy-windows-arm64.zip", true},
		{"darwin", "token-proxy-cli-darwin-arm64", false},
		{"linux", "token-proxy-cli-linux-arm64", false},
		{"windows", "token-proxy-cli-windows-arm64.exe", false},
	} {
		goos, GUI = c.os, c.gui
		if got := BinaryAsset(); got != c.want {
			t.Errorf("%s gui=%v: %s", c.os, c.gui, got)
		}
	}
	if AppAsset() != "token-proxy-darwin-arm64.zip" {
		t.Fatal(AppAsset())
	}
}

func tokenProxyArchive(t *testing.T, platform string, names []string, link bool) []byte {
	t.Helper()
	var b bytes.Buffer
	if platform == "windows" {
		z := zip.NewWriter(&b)
		for _, name := range names {
			h := &zip.FileHeader{Name: name, Method: zip.Deflate}
			h.SetMode(0o755)
			if link {
				h.SetMode(os.ModeSymlink | 0o755)
			}
			w, err := z.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprint(w, "new executable")
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
	} else {
		z := gzip.NewWriter(&b)
		tr := tar.NewWriter(z)
		for _, name := range names {
			h := &tar.Header{Name: name, Mode: 0o755, Size: int64(len("new executable")), Typeflag: tar.TypeReg}
			if link {
				h.Typeflag, h.Size, h.Linkname = tar.TypeSymlink, 0, "/etc/passwd"
			}
			if err := tr.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if !link {
				fmt.Fprint(tr, "new executable")
			}
		}
		if err := tr.Close(); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return b.Bytes()
}

func TestTokenProxyPackagesStageAndInstall(t *testing.T) {
	tokenProxyForTest(t)
	// These archives carry fixture bytes. The native Windows start/rollback
	// tests cover executable policy; here exercise its real file replacement.
	wasStart := canStart
	canStart = func(string) error { return nil }
	t.Cleanup(func() { canStart = wasStart })
	for _, platform := range []string{"linux", "windows"} {
		t.Run(platform, func(t *testing.T) {
			goos, goarch, GUI = platform, "arm64", true
			name := "token-proxy"
			if platform == "windows" {
				name = "magpie.exe"
			}
			body := tokenProxyArchive(t, platform, []string{name, "../outside"}, false)
			sum := sha256.Sum256(body)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
			defer srv.Close()
			dir := t.TempDir()
			exe := filepath.Join(dir, name)
			if err := os.WriteFile(exe, []byte("old executable"), 0o755); err != nil {
				t.Fatal(err)
			}
			// Proof rejection is tested above; exercise the existing verified
			// download/stage/install path with real release archive layouts.
			staged, err := stageBinaryFor(context.Background(), Asset{URL: srv.URL, SHA256: hex.EncodeToString(sum[:])}, exe)
			if err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(exe); string(b) != "old executable" {
				t.Fatal("staging changed the installed program")
			}
			if err := InstallBinary(staged, exe); err != nil {
				t.Fatal(err)
			}
			if b, _ := os.ReadFile(exe); string(b) != "new executable" {
				t.Fatal("archive was installed instead of its executable")
			}
			if _, err := os.Stat(filepath.Join(dir, "outside")); !os.IsNotExist(err) {
				t.Fatal("archive path escaped")
			}
		})
	}
}

func TestTokenProxyUnpackRejectsMissingDuplicateAndLinkedExecutable(t *testing.T) {
	for _, platform := range []string{"linux", "windows"} {
		name := "token-proxy"
		if platform == "windows" {
			name = "magpie.exe"
		}
		for _, c := range []struct {
			names []string
			link  bool
		}{{[]string{"../" + name}, false}, {[]string{name, name}, false}, {[]string{name}, true}} {
			path := filepath.Join(t.TempDir(), "archive")
			body := tokenProxyArchive(t, platform, c.names, c.link)
			if err := os.WriteFile(path, body, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := unpackTokenProxyBinary(path, platform); err == nil {
				t.Fatalf("%s accepted %v link=%v", platform, c.names, c.link)
			}
		}
	}
}

func TestTokenProxyNotesStayOnFork(t *testing.T) {
	tokenProxyForTest(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/"+tokenProxyRepo+"/releases" {
			t.Errorf("notes requested from %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode([]tokenProxyRelease{{Tag: "v0.2.4", Body: "fixed"}, {Tag: "v0.2.3", Body: "before"}, {Tag: "v0.2.5", Draft: true}})
	}))
	defer srv.Close()
	old := githubAPI
	githubAPI = srv.URL
	defer func() { githubAPI = old }()
	notes, err := NotesBetween(context.Background(), "0.2.3", "0.2.4", "zh")
	if err != nil || len(notes) != 1 || notes[0].Version != "0.2.4" || notes[0].URL != ManualReleases+"/tag/v0.2.4" {
		t.Fatalf("notes=%+v err=%v", notes, err)
	}
}
