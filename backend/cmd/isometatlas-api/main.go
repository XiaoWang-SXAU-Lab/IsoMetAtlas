package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"isometatlas/backend/internal/api"
	"isometatlas/backend/internal/jobs"
)

func main() {
	addr := flag.String("addr", envOr("ISOMETATLAS_ADDR", "127.0.0.1:8080"), "HTTP listen address")
	dataDir := flag.String("data-dir", envOr("ISOMETATLAS_DATA_DIR", "work/api"), "job metadata and log directory")
	engineName := "imat-engine"
	if runtime.GOOS == "windows" {
		engineName += ".exe"
	}
	buildRoot := platformBuildRoot()
	engineBin := flag.String("engine-bin", envOr("ISOMETATLAS_ENGINE_BIN", filepath.Join(buildRoot, "bin", engineName)), "Rust engine binary")
	dockerBin := flag.String("docker-bin", envOr("ISOMETATLAS_DOCKER_BIN", "docker"), "docker executable")
	openmsRoot := flag.String("openms-root", envOr("ISOMETATLAS_OPENMS_ROOT", ""), "native OpenMS root (bin/, lib/, share/OpenMS); empty uses Docker")
	dbURL := flag.String("db-url", envOr("ISOMETATLAS_DATABASE_URL", ""), "PostgreSQL DSN; empty uses local SQLite <data-dir>/isometatlas.db")
	apiToken := flag.String("api-token", envOr("ISOMETATLAS_API_TOKEN", ""), "optional shared API token; empty disables auth (local/trusted networks)")
	libraryDir := flag.String("library-dir", envOr("ISOMETATLAS_LIBRARY_DIR", ""), "directory containing canonical library subfolders (library-spectra.tsv/library-compounds.tsv)")
	configsDir := flag.String("configs-dir", envOr("ISOMETATLAS_CONFIGS_DIR", ""), "directory containing relations/*.csv (auto-discovered from cwd/executable when empty)")
	pathwayMap := flag.String("pathway-map", envOr("ISOMETATLAS_PATHWAY_MAP", ""), "optional pathway map TSV for post-annotation ORA (auto-discovered under --library-dir/pathways when empty)")
	webDir := flag.String("web-dir", envOr("ISOMETATLAS_WEB_DIR", filepath.Join(buildRoot, "web-dist")), "built Vue directory")
	maxJobs := flag.Int("max-jobs", 2, "maximum concurrently executing jobs")
	flag.Parse()

	manager, err := jobs.NewManager(jobs.Config{
		DataDir:           *dataDir,
		DatabaseURL:       *dbURL,
		EngineBin:         *engineBin,
		DockerBin:         *dockerBin,
		OpenMSRoot:        *openmsRoot,
		LibraryDir:        *libraryDir,
		ConfigsDir:        *configsDir,
		PathwayMapPath:    *pathwayMap,
		MaxConcurrentJobs: *maxJobs,
	})
	if err != nil {
		log.Fatalf("jobs: %v", err)
	}

	handler := api.New(manager, *webDir, api.Options{APIToken: *apiToken})
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("isometatlas-api listening on http://%s", *addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// platformBuildRoot keeps native binaries and web assets out of the synced
// source tree. The component build scripts use the same layout and honor
// ISOMETATLAS_BUILD_ROOT.
func platformBuildRoot() string {
	if root := os.Getenv("ISOMETATLAS_BUILD_ROOT"); root != "" {
		return root
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return filepath.Join("build")
	}
	platform := runtime.GOOS
	if platform == "darwin" {
		platform = "macos"
	}
	return filepath.Join(cache, "IsoMetAtlas-build", platform+"-"+runtime.GOARCH)
}
