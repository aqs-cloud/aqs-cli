package cli

import (
	"fmt"
)

// `aqs db` (aliases `database`, `databases`): Managed Databases —
// PostgreSQL, MySQL and SQLite (libSQL) instances that AQS Cloud operates.
// Lifecycle commands shared with `aqs realtime` live in
// managed_lifecycle.go, logs/metrics/operations in managed_observe.go.

const dbUsageText = `Managed Databases (PostgreSQL, MySQL and SQLite/libSQL operated by AQS Cloud):
  aqs db list [--project <id|name>] [--json]
  aqs db engines [--json]
  aqs db info <db> [--json]
  aqs db create [<name>] [--engine postgresql|mysql|libsql] [--version <v>]
                   [--size <preset>|--cpu <n> --memory <mib>] [--storage <gib>]
                   [--project <id|name|new>] [--project-name <name>]
                   [--database <name>]
                   [--private] [--allow <cidr>]... [--allow-my-ip]
                   [--yes] [--no-wait] [--timeout <duration>] [--json]
                   (a new project is a global project; --project gpj_… adds the database to one)
  aqs db delete <db> [--yes] [--wait]
  aqs db start|stop|restart <db> [--no-wait] [--json]
  aqs db resize <db> [--size <preset>|--cpu <n> --memory <mib>] [--storage <gib>] [--restart] [--yes] [--no-wait] [--json]
  aqs db upgrade <db> [--yes] [--no-wait]
  aqs db rename <db> <new-name>
  aqs db protect <db> on|off

Connect:
  aqs db url <db> [--database <name>] [--reveal] [--json]
  aqs db env <db> [--database <name>] [--reveal] [--format dotenv|json]
  aqs db credentials <db> [--reveal] [--json]
  aqs db credentials rotate <db> [--yes] [--json]
  aqs db connect <db> [--database <name>] [-- <client args>...]
  aqs db shell <db>
  aqs db cert <db> [--output <file>]

Data:
  aqs db query <db> [<sql>|--file <path|->] [--database <name>] [--write] [--max-rows <n>]
                  [--timeout <duration>] [--format table|json|csv]
  aqs db databases [list] <db> [--json]
  aqs db databases create <db> <name> [--owner <user>] [--json]
  aqs db databases delete <db> <name> [--force] [--yes]
  aqs db users [list] <db> [--json]
  aqs db users create <db> <name> [--preset read_only|read_write|admin] [--databases <a,b>|--all-databases] [--json]
  aqs db users update <db> <name> [--preset <preset>] [--databases <a,b>|--all-databases] [--json]
  aqs db users delete <db> <name> [--reassign-to <user>] [--yes]
  aqs db users rotate <db> <name> [--yes] [--json]
  aqs db tokens [list] <db> [--json]                                  (SQLite/libSQL)
  aqs db tokens create <db> <name> [--access read_only|full_access] [--expires <days>] [--json]
  aqs db tokens revoke <db> <tokenId> [--yes]
  aqs db extensions [list] <db> [--database <name>] [--json]          (PostgreSQL)
  aqs db extensions install <db> <name> [--database <name>]
  aqs db extensions remove <db> <name> [--database <name>] [--cascade] [--yes]
  aqs db export <db> [--database <name>] [--format native|sql] [--output <file>] [--no-wait]
  aqs db exports [list] <db> [--json]
  aqs db exports download <db> <exportId> [--output <file>]
  aqs db import <db> <file> [--database <name>] [--format native|sql] [--yes] [--no-wait]

Network and apps:
  aqs db network <db> [--json]
  aqs db network public <db> on|off [--yes]
  aqs db network allow <db> (<cidr>|--my-ip) [--label <text>]
  aqs db network remove <db> <cidr>
  aqs db bind <db> --to <project> [--env <NAME>] [--database <name>] [--new-user [--access read_only|read_write]] [--json]
  aqs db bind list <db> [--json]
  aqs db bind remove <db> <bindingId> [--keep-variable] [--yes]

Operate:
  aqs db logs <db> [--tail <bytes>] [--follow]
  aqs db metrics <db> [--window <duration>] [--json]
  aqs db operations <db> [--limit <n>] [--json]
  aqs db sessions [list] <db> [--json]
  aqs db sessions cancel|terminate <db> <sessionId> [--yes]
  aqs db insights <db> [--order-by total_time|mean_time|calls] [--limit <n>] [--json]
  aqs db insights reset <db> [--yes]
  aqs db config <db> [--all] [--json]
  aqs db config set <db> <key>=<value>... [--restart now|later] [--note <text>] [--yes]
  aqs db config history <db> [--limit <n>] [--json]
  aqs db config revert <db> <revisionId> [--restart now|later] [--yes]

<db> is a database instance id or name (narrow with --project). Sizes: nano, small, medium,
large, xlarge (see: aqs db engines). AQS Cloud chooses the region. Secrets are printed only
with --reveal or once when they are created. "database" and "databases" are aliases of "db".`

func printDBUsage() {
	_, _ = fmt.Fprintln(rtOut, dbUsageText)
}

func runDBGroup(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printDBUsage()
		return nil
	}
	command, rest := args[0], args[1:]
	switch command {
	// Core: db_core.go
	case "list", "ls":
		return dbListFlow(rest)
	case "engines", "catalog":
		return dbEnginesFlow(rest)
	case "info", "show", "inspect":
		return dbInfoFlow(rest)
	case "create", "new":
		return dbCreateFlow(rest)
	case "delete", "rm", "destroy":
		return dbDeleteFlow(rest)
	case "url":
		return dbURLFlow(rest)
	case "env":
		return dbEnvFlow(rest)
	case "credentials", "creds", "password":
		return runDBCredentialsGroup(rest)
	case "connect":
		return dbConnectFlow(rest)
	case "shell":
		return dbShellFlow(rest)
	case "bind", "bindings":
		return runDBBindGroup(rest)
	// Shared with `aqs realtime`: managed_lifecycle.go / managed_observe.go
	case "start", "stop", "restart", "resize", "upgrade", "rename", "protect", "network":
		return runManagedLifecycleCommand(managedServiceDatabase, command, rest)
	case "logs", "metrics", "operations", "ops":
		return runManagedObserveCommand(managedServiceDatabase, command, rest)
	// Data: db_data.go
	case "query", "sql":
		return dbQueryFlow(rest)
	case "databases", "dbs":
		return runDBDatabasesGroup(rest)
	case "users", "user":
		return runDBUsersGroup(rest)
	case "tokens", "token":
		return runDBTokensGroup(rest)
	case "extensions", "extension", "ext":
		return runDBExtensionsGroup(rest)
	case "export":
		return dbExportFlow(rest)
	case "exports":
		return runDBExportsGroup(rest)
	case "import":
		return dbImportFlow(rest)
	case "cert", "certificate", "ca":
		return dbCertFlow(rest)
	case "sessions", "session":
		return runDBSessionsGroup(rest)
	case "insights":
		return runDBInsightsGroup(rest)
	case "config":
		return runDBConfigGroup(rest)
	default:
		return fmt.Errorf("unknown db command %q (run: aqs db help)", command)
	}
}
