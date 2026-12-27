package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/dhc-ch/shevek/internal/auth"
	"github.com/dhc-ch/shevek/internal/config"
	"github.com/dhc-ch/shevek/internal/server"
	"github.com/dhc-ch/shevek/internal/standalone"
)

// runStandalone runs Shevek on this machine alone: its PostgreSQL, its secret
// key and Ansible are in one data folder, made on the first start.
func runStandalone(ctx context.Context, cfg *config.Config, args []string) error {
	fs := flag.NewFlagSet("standalone", flag.ExitOnError)
	dir := fs.String("data", standalone.DefaultDir(), "folder of the database, the secret key, the projects and Ansible")
	listen := fs.String("listen", "", "address the UI and the API listen on (default 127.0.0.1:8052, or SHEVEK_LISTEN)")
	_ = fs.Parse(args) // ExitOnError
	command := fs.Args()
	if len(command) == 0 {
		command = []string{"serve"}
	}
	switch command[0] {
	case "standalone", "agent", "shim", "install-shim", "rules", "version":
		return fmt.Errorf("`shevek %s` uses no database: run it without `standalone`", command[0])
	}
	if os.Getenv("SHEVEK_DATABASE_URL") != "" {
		return errors.New("SHEVEK_DATABASE_URL is set, and standalone has a database of its own: unset it, or use `shevek serve`")
	}
	serving := command[0] == "serve"
	if serving {
		if err := standaloneAddress(cfg, *listen); err != nil {
			return err
		}
	}
	if *dir != "" {
		abs, err := filepath.Abs(*dir)
		if err != nil {
			return err
		}
		*dir = abs
	}
	in, err := standalone.Open(ctx, *dir, serving, say)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := standaloneConfig(cfg, in); err != nil {
		return err
	}
	if !serving {
		return databaseCommand(ctx, cfg, command)
	}
	return serveStandalone(ctx, cfg, in)
}

func say(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }

// standaloneAddress sets where the server listens: this machine only, unless
// told otherwise, as there is no TLS.
func standaloneAddress(cfg *config.Config, listen string) error {
	switch {
	case listen != "":
		cfg.Listen = listen
	case os.Getenv("SHEVEK_LISTEN") == "":
		cfg.Listen = "127.0.0.1:8052"
	}
	host, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return fmt.Errorf("the address to listen on, %q, is not HOST:PORT: %w", cfg.Listen, err)
	}
	probe, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("%w: choose another address with --listen", err)
	}
	probe.Close()
	if os.Getenv("SHEVEK_BASE_URL") == "" {
		if ip := net.ParseIP(host); host == "" || ip != nil && (ip.IsUnspecified() || ip.IsLoopback()) {
			host = "localhost"
		}
		cfg.BaseURL = "http://" + net.JoinHostPort(host, port)
		if os.Getenv("SHEVEK_SERVICE_URL") == "" {
			cfg.ServiceURL = cfg.BaseURL
		}
	}
	return nil
}

// standaloneConfig points the configuration to the data folder, where the
// environment does not say otherwise.
func standaloneConfig(cfg *config.Config, in *standalone.Install) error {
	cfg.DatabaseURL = in.URL()
	cfg.SecretKey = in.SecretKey
	for name, set := range map[string]func(){
		"SHEVEK_PROJECTS_ROOT":     func() { cfg.ProjectsRoot = filepath.Join(in.Dir, "projects") },
		"SHEVEK_JOBS_ROOT":         func() { cfg.JobsRoot = filepath.Join(in.Dir, "jobs") },
		"SHEVEK_CONTAINER_RUNTIME": func() { cfg.ContainerRuntime = "none" },
		// The host name of a laptop changes, and each name would be a new node.
		"SHEVEK_NODE_NAME": func() { cfg.NodeName = "shevek" },
	} {
		if os.Getenv(name) == "" {
			set()
		}
	}
	for name, tool := range map[string]string{"SHEVEK_PG_DUMP": "pg_dump", "SHEVEK_PG_RESTORE": "pg_restore"} {
		if os.Getenv(name) == "" {
			if err := os.Setenv(name, in.Postgres.Tool(tool)); err != nil {
				return err
			}
		}
	}
	return nil
}

func serveStandalone(ctx context.Context, cfg *config.Config, in *standalone.Install) error {
	if cfg.ContainerRuntime == "none" && os.Getenv("SHEVEK_RUNNER_CMD") == "" {
		bin, err := standalone.EnsureAnsible(ctx, in.Dir, say)
		if err != nil {
			return err
		}
		if bin != "" {
			if err := os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
				return err
			}
		}
	}
	for program, use := range map[string]string{"git": "projects can't be updated from Git", "ssh": "playbooks can't reach other machines over SSH"} {
		if _, err := exec.LookPath(program); err != nil {
			slog.Warn(program + " is not installed: " + use)
		}
	}
	username, password, err := standaloneAdmin(ctx, cfg)
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	stopped := fmt.Errorf("PostgreSQL stopped: its log is in %s", in.Postgres.Logs())
	go func() {
		select {
		case <-in.Postgres.Exited():
			stop(stopped)
		case <-ctx.Done():
		}
	}()
	err = serve(ctx, cfg, func() { welcome(cfg, in.Dir, username, password) })
	if errors.Is(context.Cause(ctx), stopped) {
		return stopped
	}
	return err
}

func welcome(cfg *config.Config, dir, username, password string) {
	fmt.Printf("\nShevek runs at %s\n", cfg.BaseURL)
	if password != "" {
		fmt.Printf("Sign in as %s, password %s (shown only this once)\n", username, password)
	}
	fmt.Printf("Its data is in %s. Press Ctrl+C to stop it.\n\n", dir)
}

// standaloneAdmin creates the first superuser, and returns its password when
// it made one. SHEVEK_ADMIN_PASSWORD is applied on each start, as the images do.
func standaloneAdmin(ctx context.Context, cfg *config.Config) (username, password string, err error) {
	app, err := server.Setup(ctx, cfg)
	if err != nil {
		return "", "", err
	}
	defer app.DB.Close()
	username = envOr("SHEVEK_ADMIN_USER", "admin")
	if given := os.Getenv("SHEVEK_ADMIN_PASSWORD"); given != "" {
		if err := auth.EnsureSuperuser(ctx, app, username, "", given); err != nil {
			slog.Error("the superuser was not created or updated; starting anyway", "err", err)
		}
		return username, "", nil
	}
	var exists bool
	if err := app.DB.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM users WHERE is_superuser)").Scan(&exists); err != nil || exists {
		return username, "", err
	}
	password = rand.Text()
	return username, password, auth.EnsureSuperuser(ctx, app, username, "", password)
}
