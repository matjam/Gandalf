package embed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/options"
)

// TestFindORTLibraryDirPrefersAnExplicitSetting keeps a machine with the
// library somewhere unusual from being stuck on the slow path.
func TestFindORTLibraryDirPrefersAnExplicitSetting(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(LibraryPathEnv, dir)

	if got := FindORTLibraryDir(); got != dir {
		t.Errorf("FindORTLibraryDir() = %q, want the configured %q", got, dir)
	}
}

// TestFindORTLibraryDirFindsAnInstalledLibrary covers the discovery path
// without depending on what this machine happens to have installed.
func TestFindORTLibraryDirFindsAnInstalledLibrary(t *testing.T) {
	dir := t.TempDir()

	names := ortLibraryNames()
	if len(names) == 0 {
		t.Skip("no library names known for this platform")
	}

	// Nothing there yet: an empty directory must not be mistaken for a hit.
	t.Setenv(LibraryPathEnv, "")
	if got := findInDirs([]string{dir}); got != "" {
		t.Errorf("found %q in an empty directory", got)
	}

	if err := os.WriteFile(filepath.Join(dir, names[0]), []byte("not really a library"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := findInDirs([]string{dir}); got != dir {
		t.Errorf("findInDirs = %q, want %q", got, dir)
	}
}

// TestSearchDirsAreAbsolute guards against a relative entry, which would make
// discovery depend on the working directory the server happened to start in.
func TestSearchDirsAreAbsolute(t *testing.T) {
	for _, dir := range ortSearchDirs() {
		if !filepath.IsAbs(dir) {
			t.Errorf("search dir %q is relative", dir)
		}
	}
}

func TestHasCUDAProvider(t *testing.T) {
	if hasCUDAProvider("") {
		t.Fatal("hasCUDAProvider(\"\") = true, want false")
	}

	dir := t.TempDir()
	if hasCUDAProvider(dir) {
		t.Fatal("hasCUDAProvider on empty dir = true, want false")
	}

	names := cudaProviderLibraryNames()
	if len(names) == 0 {
		t.Skip("no CUDA provider library names for this platform")
	}
	if err := os.WriteFile(filepath.Join(dir, names[0]), []byte("stub"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if !hasCUDAProvider(dir) {
		t.Fatalf("hasCUDAProvider(%q) = false, want true", dir)
	}
}

func TestNewORTSession(t *testing.T) {
	cudaNames := cudaProviderLibraryNames()

	cases := []struct {
		name        string
		withCUDA    bool
		cudaFails   bool
		cpuFails    bool
		wantBackend Backend
		wantCalls   int
		wantErr     bool
	}{
		{
			name:        "cpu only when cuda provider absent",
			wantBackend: BackendORT,
			wantCalls:   1,
		},
		{
			name:        "cuda provider present and opens",
			withCUDA:    true,
			wantBackend: BackendORTCUDA,
			wantCalls:   1,
		},
		{
			name:        "cuda failure falls back to cpu ort",
			withCUDA:    true,
			cudaFails:   true,
			wantBackend: BackendORT,
			wantCalls:   2,
		},
		{
			name:      "cpu ort failure reports native runtime requirement",
			cpuFails:  true,
			wantCalls: 1,
			wantErr:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.withCUDA && len(cudaNames) == 0 {
				t.Skip("no CUDA provider library names for this platform")
			}

			dir := t.TempDir()
			if tc.withCUDA {
				if err := os.WriteFile(filepath.Join(dir, cudaNames[0]), []byte("stub"), 0o644); err != nil {
					t.Fatalf("write: %v", err)
				}
			}

			calls := 0
			open := func(_ context.Context, opts ...options.WithOption) (*hugot.Session, error) {
				calls++
				cfg := options.Defaults()
				cfg.Backend = "ORT"
				for _, opt := range opts {
					if err := opt(cfg); err != nil {
						return nil, err
					}
				}
				if cfg.ORTOptions.LibraryDir == nil || *cfg.ORTOptions.LibraryDir != dir {
					t.Errorf("library dir = %v, want %q", cfg.ORTOptions.LibraryDir, dir)
				}
				if cfg.ORTOptions.CudaOptions != nil {
					if tc.cudaFails {
						return nil, errors.New("cuda unavailable")
					}
					return &hugot.Session{}, nil
				}
				if tc.cpuFails {
					return nil, errors.New("ort unavailable")
				}
				return &hugot.Session{}, nil
			}

			session, backend, err := newORTSession(context.Background(), dir, open)
			if calls != tc.wantCalls {
				t.Errorf("open calls = %d, want %d", calls, tc.wantCalls)
			}
			if tc.wantErr {
				if err == nil || session != nil || backend != "" {
					t.Fatalf("got session=%v backend=%q err=%v, want error", session, backend, err)
				}
				for _, want := range []string{"ONNX Runtime", "-tags ORT", "-embed http", "-embed none"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q lacks %q", err, want)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("newORTSession error: %v", err)
			}
			if session == nil {
				t.Fatal("session is nil")
			}
			if backend != tc.wantBackend {
				t.Errorf("backend = %q, want %q", backend, tc.wantBackend)
			}
		})
	}
}
