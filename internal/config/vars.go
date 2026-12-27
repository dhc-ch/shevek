package config

// Var is an environment variable Shevek reads, for the configuration
// reference (docs/configuration.md, from cmd/gendocs). A test checks that
// every SHEVEK_ variable the code reads is here.
type Var struct {
	Name, Default, Help, Group string
}

// Vars are the environment variables, by group.
var Vars = []Var{
	{"SHEVEK_DATABASE_URL", "postgres://postgres@localhost:5432/shevek?sslmode=disable", "PostgreSQL connection URL.", "Server"},
	{"SHEVEK_LISTEN", ":8052", "Address the API and UI listen on.", "Server"},
	{"SHEVEK_BASE_URL", "http://localhost:8052", "External URL: OIDC and SAML redirects, links in notifications.", "Server"},
	{"SHEVEK_NODE_NAME", "the host name", "This node's instance name; unique per node.", "Server"},
	{"SHEVEK_INTERNAL_URL", "", "How the other control nodes reach this one, to forward a container group pod's or an agent's connection to the node running its job.", "Server"},
	{"SHEVEK_AUTO_DEPROVISION_INSTANCES", "false", "true deletes control and hybrid nodes silent for 2 minutes, instead of marking them unavailable, once the reaper has failed their jobs; a node deleted that way registers again if it comes back. The Helm chart turns it on: each rollout's pods have new names.", "Server"},
	{"SHEVEK_SERVICE_URL", "SHEVEK_BASE_URL", "How container group job pods reach the control plane.", "Server"},
	{"SHEVEK_UI_DIR", "", "Serve the web UI from this directory instead of the embedded build.", "Server"},
	{"SHEVEK_METRICS_TOKEN", "", "Bearer token `/metrics` requires; when empty, `/metrics` answers 403.", "Server"},
	{"SHEVEK_LOG_FORMAT", "text", "text or json.", "Server"},
	{"SHEVEK_LOG_LEVEL", "info", "debug, info, warn or error.", "Server"},
	{"SHEVEK_DEV", "", "Development mode: an insecure default secret key, the database created when missing, websockets from UI dev servers on localhost.", "Server"},

	{"SHEVEK_JOB_PODS", "", "On Kubernetes, true runs every playbook in a pod of its own, as AWX does: this node is a control node, which runs project updates and system jobs only, and the default instance group is a container group. false: this node also runs playbooks, and default holds the nodes. Empty: both stay as they are. The Helm chart sets it from containerGroups.rbac.", "Jobs"},
	{"SHEVEK_PROJECTS_ROOT", "/var/lib/shevek/projects", "Project checkouts.", "Jobs"},
	{"SHEVEK_JOBS_ROOT", "/var/lib/shevek/jobs", "Job working directories.", "Jobs"},
	{"SHEVEK_CONTAINER_RUNTIME", "podman", "How jobs run on control nodes: podman or docker (in the execution environment's image), or none (ansible-runner on the PATH).", "Jobs"},
	{"SHEVEK_RUNNER_CMD", "ansible-runner", "ansible-runner for runtime none.", "Jobs"},
	{"SHEVEK_JOB_ISOLATION", "auto", "Runtime none: auto (each job as a job user of its own when shevek-jobexec works, else as the server's user), users (required: the server does not start without) or off.", "Jobs"},
	{"SHEVEK_JOB_EXEC", "/usr/local/libexec/shevek-jobexec", "The helper that runs a job as a job user (shevekjob0, shevekjob1, ...).", "Jobs"},
	{"SHEVEK_DEFAULT_EE_IMAGE", "quay.io/ansible/awx-ee:latest", "Image of the default execution environment created at the first start.", "Jobs"},
	{"SHEVEK_CAPACITY", "", "Fixed forks capacity of this node, instead of the one its CPU and memory allow.", "Jobs"},
	{"SHEVEK_SHIM_IMAGE", "ghcr.io/dhc-ch/shevek:latest", "Image whose Shevek binary is copied into container group job pods.", "Jobs"},
	{"SHEVEK_KEEP_JOB_PODS", "", "Keep container group job pods after their job (debugging).", "Jobs"},
	{"SYSTEM_TASK_FORKS_CPU", "4", "Forks per CPU, as in AWX.", "Jobs"},
	{"SYSTEM_TASK_FORKS_MEM", "100", "MB of memory per fork, as in AWX.", "Jobs"},
	{"SYSTEM_TASK_ABS_CPU", "", "Replaces a control node's measured CPUs (2, 1500m), as in AWX.", "Jobs"},
	{"SYSTEM_TASK_ABS_MEM", "", "Replaces a control node's measured memory (8Gi), as in AWX.", "Jobs"},

	{"SHEVEK_KMS", "local", "Master key provider: local (derived from SHEVEK_SECRET_KEY), vault-transit or azure-keyvault.", "Master key"},
	{"SHEVEK_SECRET_KEY", "", "Local provider: the secret the master key is derived from. Required unless SHEVEK_DEV is set.", "Master key"},
	{"SHEVEK_KMS_VAULT_ADDR", "", "Vault Transit: the server's address.", "Master key"},
	{"SHEVEK_KMS_VAULT_KEY", "", "Vault Transit: the key's name (required).", "Master key"},
	{"SHEVEK_KMS_VAULT_MOUNT", "transit", "Vault Transit: the secrets engine's mount.", "Master key"},
	{"SHEVEK_KMS_VAULT_NAMESPACE", "", "Vault Transit: the namespace (Vault Enterprise).", "Master key"},
	{"SHEVEK_KMS_VAULT_TOKEN", "", "Vault Transit: a token, or AppRole or Kubernetes authentication below.", "Master key"},
	{"SHEVEK_KMS_VAULT_ROLE_ID", "", "Vault Transit: AppRole role ID, with SHEVEK_KMS_VAULT_SECRET_ID.", "Master key"},
	{"SHEVEK_KMS_VAULT_SECRET_ID", "", "Vault Transit: AppRole secret ID.", "Master key"},
	{"SHEVEK_KMS_VAULT_K8S_ROLE", "", "Vault Transit: Kubernetes authentication role (the pod's service account token).", "Master key"},
	{"SHEVEK_KMS_VAULT_CACERT", "", "Vault Transit: CA certificate file of the server.", "Master key"},
	{"SHEVEK_KMS_AZURE_VAULT_URL", "", "Azure Key Vault: the vault's URL (required).", "Master key"},
	{"SHEVEK_KMS_AZURE_KEY", "", "Azure Key Vault: the key's name (required).", "Master key"},
	{"SHEVEK_KMS_AZURE_TENANT_ID", "", "Azure Key Vault: service principal tenant.", "Master key"},
	{"SHEVEK_KMS_AZURE_CLIENT_ID", "", "Azure Key Vault: service principal client (or workload identity).", "Master key"},
	{"SHEVEK_KMS_AZURE_CLIENT_SECRET", "", "Azure Key Vault: service principal secret.", "Master key"},
	{"SHEVEK_KMS_AZURE_MANAGED_IDENTITY", "", "Azure Key Vault: set to use the managed identity.", "Master key"},
	{"SHEVEK_OLD_", "", "Prefix of the previous master key's variables (SHEVEK_OLD_KMS, SHEVEK_OLD_SECRET_KEY, ...) for `shevek keys rewrap`.", "Master key"},

	{"SHEVEK_ADMIN_PASSWORD", "", "Images and `shevek standalone`: the superuser is created before the server starts, its password reset to this on every start.", "Images and commands"},
	{"SHEVEK_ADMIN_USER", "admin", "Images and `shevek standalone`: that superuser's name.", "Images and commands"},
	{"SHEVEK_IMAGE_TAG", "latest", "Compose: the tag of the all-in-one image.", "Images and commands"},
	{"SHEVEK_PUBLISH_ADDRESS", "127.0.0.1", "Compose: the address of the machine that port 8052 is published on; `0.0.0.0` for all.", "Images and commands"},
	{"SHEVEK_DB_PASSWORD", "", "Compose: the bundled PostgreSQL's password.", "Images and commands"},
	{"SHEVEK_DEMO_REPO", "", "Images: where seed-demo creates its playbook repository.", "Images and commands"},
	{"SHEVEK_DEMO_REPO_URL", "", "`seed-demo`: a git URL to clone the playbooks from, instead of the repository it creates.", "Images and commands"},
	{"SHEVEK_DEMO_REPO_BRANCH", "", "`seed-demo`: the branch of `SHEVEK_DEMO_REPO_URL` (default: the repository's).", "Images and commands"},
	{"SHEVEK_BACKUP_PASSPHRASE", "", "`shevek backup` and `restore`: the key escrow's passphrase (or --passphrase-file).", "Images and commands"},
	{"SHEVEK_PG_DUMP", "pg_dump on the PATH; with standalone, its own", "`shevek backup`: pg_dump, of the server's major version: an older one refuses the server, and a newer one's backup can be unreadable to the server's pg_restore.", "Images and commands"},
	{"SHEVEK_PG_RESTORE", "pg_restore on the PATH; with standalone, its own", "`shevek restore`: pg_restore, of the server's major version: a newer one can fail on an older server, as 17's `SET transaction_timeout` does on 16.", "Images and commands"},
	{"AWX_DATABASE_URL", "", "`shevek import-awx`: the AWX database (or --source).", "Images and commands"},
	{"AWX_SECRET_KEY", "", "`shevek import-awx`: AWX's SECRET_KEY, to decrypt its credentials (or --secret-key).", "Images and commands"},

	{"SHEVEK_AGENT_URL", "", "Agent: the control plane's URL (or --url).", "Agent"},
	{"SHEVEK_AGENT_TOKEN", "", "Agent: its instance's token (or --token).", "Agent"},
	{"SHEVEK_AGENT_RUNTIME", "podman", "Agent: podman, docker or none (or --runtime).", "Agent"},
	{"SHEVEK_AGENT_WORK_DIR", "/var/lib/shevek-agent", "Agent: job files (or --work-dir).", "Agent"},
	{"SHEVEK_AGENT_CA_CERT", "", "Agent: the CA of the control plane's certificate (or --ca-cert).", "Agent"},
	{"SHEVEK_SHIM_TOKEN", "", "Set by the control plane in container group job pods.", "Agent"},
	{"SHEVEK_SHIM_INSECURE", "", "Container group job pods: skip TLS verification of the control plane (testing).", "Agent"},

	{"AZURE_STORAGE_CONNECTION_STRING", "", "Job event archives in Azure Blob Storage without a credential: the account's connection string (else Azure's default chain). For S3 without a credential, AWS's own variables (AWS_ACCESS_KEY_ID, AWS_REGION, ...).", "Job event archives"},

	{"OTEL_EXPORTER_OTLP_ENDPOINT", "", "OpenTelemetry exporter endpoint; no tracing when neither this nor the next is set.", "Observability"},
	{"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "", "OpenTelemetry traces endpoint.", "Observability"},
	{"OTEL_SERVICE_NAME", "shevek", "OpenTelemetry service name.", "Observability"},
}
