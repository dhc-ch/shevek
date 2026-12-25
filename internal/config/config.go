// Package config loads runtime configuration from the environment.
package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL string
	Listen      string
	SecretKey   string
	// BaseURL is the externally reachable URL (used for OIDC redirects, callbacks, notifications).
	BaseURL string
	// NodeName identifies this control node (instance hostname).
	NodeName string
	// ProjectsRoot is where project checkouts live.
	ProjectsRoot string
	// JobsRoot is where per-job private data dirs are created.
	JobsRoot string
	// ContainerRuntime: "podman", "docker", "kubernetes" or "none" (run ansible-runner directly).
	ContainerRuntime string
	// DefaultEEImage is used when no execution environment is selected.
	DefaultEEImage string
	// RunnerCommand is the ansible-runner binary used when ContainerRuntime is "none".
	RunnerCommand string
	// JobIsolation is how jobs on runtime "none" are kept apart: "auto"
	// (as job users when the helper works), "users" (required) or "off".
	JobIsolation string
	// JobExec is the helper that runs a worker as a job user.
	JobExec string
	// UIDir serves a built UI from disk when set; otherwise the embedded UI is used.
	UIDir string
	// Capacity, when positive, replaces the forks this node's CPU and
	// memory allow (AWX's formula, tuned by SYSTEM_TASK_FORKS_CPU,
	// SYSTEM_TASK_FORKS_MEM, SYSTEM_TASK_ABS_CPU and SYSTEM_TASK_ABS_MEM).
	Capacity int
	DevMode  bool
	// InternalURL is how other control nodes, agents and job pods reach this node.
	InternalURL string
	// MetricsToken is the bearer token of /metrics, which is closed without one.
	MetricsToken string
	// LogFormat is "text" or "json"; LogLevel is debug, info, warn or error.
	LogFormat, LogLevel string
	// ShimImage is the image whose /shevek binary is copied into job pods (container groups).
	ShimImage string
	// ServiceURL is how job pods reach the control plane (defaults to BaseURL).
	ServiceURL string
	// AutoDeprovisionInstances deletes control and hybrid nodes found lost,
	// and lets a node deleted that way register again (AWX's
	// AWX_AUTO_DEPROVISION_INSTANCES): on Kubernetes, pod names never come back.
	AutoDeprovisionInstances bool
	// JobPods, as AWX does on Kubernetes, keeps playbooks off the control
	// nodes: "true" registers this node as a control node and makes default a
	// container group, "false" undoes both, empty leaves them as they are.
	JobPods string
}

func Load() *Config {
	host, _ := os.Hostname()
	c := &Config{
		DatabaseURL:      env("SHEVEK_DATABASE_URL", "postgres://postgres@localhost:5432/shevek?sslmode=disable"),
		Listen:           env("SHEVEK_LISTEN", ":8052"),
		SecretKey:        env("SHEVEK_SECRET_KEY", ""),
		BaseURL:          strings.TrimRight(env("SHEVEK_BASE_URL", "http://localhost:8052"), "/"),
		NodeName:         env("SHEVEK_NODE_NAME", host),
		ProjectsRoot:     env("SHEVEK_PROJECTS_ROOT", "/var/lib/shevek/projects"),
		JobsRoot:         env("SHEVEK_JOBS_ROOT", "/var/lib/shevek/jobs"),
		ContainerRuntime: env("SHEVEK_CONTAINER_RUNTIME", "podman"),
		DefaultEEImage:   env("SHEVEK_DEFAULT_EE_IMAGE", "quay.io/ansible/awx-ee:latest"),
		RunnerCommand:    env("SHEVEK_RUNNER_CMD", "ansible-runner"),
		JobIsolation:     env("SHEVEK_JOB_ISOLATION", "auto"),
		JobExec:          env("SHEVEK_JOB_EXEC", "/usr/local/libexec/shevek-jobexec"),
		UIDir:            env("SHEVEK_UI_DIR", ""),
		Capacity:         envInt("SHEVEK_CAPACITY", 0),
		DevMode:          env("SHEVEK_DEV", "") != "",
		InternalURL:      strings.TrimRight(env("SHEVEK_INTERNAL_URL", ""), "/"),
		MetricsToken:     env("SHEVEK_METRICS_TOKEN", ""),
		LogFormat:        env("SHEVEK_LOG_FORMAT", "text"),
		LogLevel:         env("SHEVEK_LOG_LEVEL", "info"),
		JobPods:          env("SHEVEK_JOB_PODS", ""),
		ShimImage:        env("SHEVEK_SHIM_IMAGE", "ghcr.io/dhc-ch/shevek:latest"),
	}
	c.AutoDeprovisionInstances, _ = strconv.ParseBool(os.Getenv("SHEVEK_AUTO_DEPROVISION_INSTANCES"))
	c.ServiceURL = strings.TrimRight(env("SHEVEK_SERVICE_URL", c.BaseURL), "/")
	return c
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
