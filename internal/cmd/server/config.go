package server

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"

	"github.com/ziyan/teanode/internal/bootstrap"
	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/config"
	"github.com/ziyan/teanode/internal/configstore"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/upgrade"
	"github.com/ziyan/teanode/internal/util/security"
	"github.com/ziyan/teanode/internal/version"
)

// NewConfigCommand builds the "teanode config" command group.
func NewConfigCommand() *cli.Command {
	return &cli.Command{
		Name:  "config",
		Usage: "inspect and check the stored configuration",
		Description: "Configuration lives in the database, so that several instances share\n" +
			"one answer and a change made in the dashboard reaches all of them. The\n" +
			"connection to that database comes from the environment; \"teanode config\n" +
			"env\" writes a starter one.",
		Commands: []*cli.Command{
			newConfigEnvCommand(),
			newConfigInitCommand(),
			newConfigValidateCommand(),
			newConfigShowCommand(),
			newConfigImportCommand(),
			newConfigExportCommand(),
			newConfigRulesCommand(),
		},
	}
}

func newConfigEnvCommand() *cli.Command {
	return &cli.Command{
		Name:  "env",
		Usage: "write a starter environment file",
		Description: "The environment describes how to reach the database, and — the first\n" +
			"time a server starts against an empty one — what kind of server to\n" +
			"create. After that the database is the answer and these variables are\n" +
			"ignored, so treat this as a starting point rather than as the place to\n" +
			"change settings later.",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "preset", Usage: "assistant, mail or legacy (mail when a domain is supplied, assistant otherwise)"},
			&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Usage:   "where to write it; \"-\" prints to stdout",
				Value:   ".env",
			},
			&cli.StringFlag{
				Name:  "hostname",
				Usage: "the host name this server announces, for example mail.example.com",
			},
			&cli.StringFlag{
				Name:  "domain",
				Usage: "the domain this server speaks as, for example example.com",
			},
			&cli.StringFlag{
				Name: "database-url",
				Usage: "how to reach PostgreSQL; the default verifies the certificate the " +
					"compose file generates",
				Value: "postgres://teanode:teanode@postgres:5432/teanode" +
					"?sslmode=verify-full&sslrootcert=/certs/server.crt",
			},
			&cli.StringFlag{
				Name: "data-directory",
				Usage: "where keys, certificates and the message spool are kept; the default is " +
					"what the compose file mounts",
				Value: "/var/lib/teanode",
			},
			&cli.BoolFlag{
				Name:  "force",
				Usage: "overwrite an existing file",
			},
		},
		Action: runConfigEnv,
	}
}

// postgresLine is what the compose file's PostgreSQL is created with, for the
// file to carry beside the connection string that uses it. Empty when the
// operator brought their own database, which has a password already.
func postgresLine(password string) string {
	if password == "" {
		return ""
	}
	return fmt.Sprintf(`
# Read by the compose file, not by the server: the password PostgreSQL is
# created with on its very first start, which is the one the URL above signs
# in with. Changing it here later does not change the database's own password
# -- see docs/reference/deployment.md for how to rotate it.
POSTGRES_PASSWORD=%s
`, password)
}

func runConfigEnv(ctx context.Context, command *cli.Command) error {
	preset := command.String("preset")
	if preset == "" {
		preset = "assistant"
		if command.String("domain") != "" {
			preset = "mail"
		}
	}
	if preset != "assistant" && preset != "mail" && preset != "legacy" {
		return fmt.Errorf("preset must be assistant, mail or legacy")
	}
	hostname := command.String("hostname")
	domain := command.String("domain")

	// Guessed rather than demanded, because the pair is almost always the
	// obvious one and an operator who has neither typed yet still gets a file
	// that shows the shape.
	if domain == "" && hostname != "" {
		if _, rest, found := strings.Cut(hostname, "."); found {
			domain = rest
		}
	}
	if hostname == "" {
		hostname = "mail.example.com"
	}
	if domain == "" {
		domain = "example.com"
	}

	// The password PostgreSQL is created with, and the one the server signs
	// in with: the same string in two places, written once here so that they
	// cannot disagree.
	//
	// Generated rather than fixed. What stood in the compose file was the
	// word "teanode", which is a password every reader of this repository
	// knows -- and the database listens on the loopback address of a machine
	// that may have other things on it.
	//
	// Only when the operator did not bring their own connection string: if
	// they did, they said what the password is, and a second one here would
	// be a line in the file that means nothing.
	databaseUrl := command.String("database-url")
	postgresPassword := ""
	if !command.IsSet("database-url") {
		postgresPassword = security.GenerateRandomString(32, security.AlphaNumeric)
		databaseUrl = strings.Replace(databaseUrl, "postgres://teanode:teanode@", "postgres://teanode:"+postgresPassword+"@", 1)
	}

	content := fmt.Sprintf(`# TeaNode.
#
# Everything a server can be told before it can read its own settings. Once it
# has run against this database, the settings below marked "first run only"
# are ignored, and the dashboard is where they change.
#
# Documentation: https://github.com/ziyan/teanode/blob/main/docs/configuration.md

# Required. Where the configuration, the mail and the counters are kept.
#
# Quoted because the URL contains an "&", which the shell would otherwise read
# as "run the rest in the background" if you source this file. Docker compose
# strips the quotes when it reads it.
#
# sslmode=verify-full encrypts the connection and checks that the server really
# is the one the certificate names. Pointing somewhere other than the compose
# file's PostgreSQL means pointing sslrootcert at that server's authority, or
# dropping to sslmode=require to encrypt without checking who answered.
%sDATABASE_URL="%s"
%s
# Optional. Distinguishes this process from others sharing that database, and
# has to differ between them. Defaults to the host name, which is what a
# container is already given.
# %sINSTANCE_ID=teanode-1

# First run only: the name announced over SMTP, and the domain this server
# speaks as when it sends its own mail.
%sSERVER_NAME=%s
%sSERVER_DOMAIN=%s
%sSERVER_DATA_DIRECTORY=%s

# First run only: the addresses to bind. Port 25 receives mail from the
# internet, 587 accepts your own devices' mail for relaying, 993 and 143
# serve mailboxes to mail programs.
%sLISTEN_SMTP_INCOMING=:25
%sLISTEN_SMTP_OUTGOING=:587
%sLISTEN_IMAPS=:993
%sLISTEN_IMAP=:143
%sLISTEN_HTTP=:80
%sLISTEN_HTTPS=:443

# First run only: certificates. ACME needs port 80 reachable from the
# internet for the default http-01 challenge.
%sTLS_HOSTS=%s
%sTLS_ACME_ENABLED=true
# %sTLS_ACME_EMAIL=you@example.com

# First run only: where raw messages are kept. An S3-compatible store is what
# lets several instances share a spool without sharing a filesystem; leave it
# off to keep them on local disk. The compose file has a MinIO behind a
# profile, started with:
#
#     docker compose --profile cluster up -d
# %sS3_ENABLED=true
# %sS3_ENDPOINT=http://minio:9000
# %sS3_BUCKET=teanode
# %sS3_REGION=us-east-1
# %sS3_PATH_STYLE=true
# %sS3_ACCESS_KEY_ID=
# %sS3_SECRET_ACCESS_KEY=

# A variable that is set but empty means empty. Leave a key commented out
# rather than blank unless you mean to clear the setting — TEANODE_LISTEN_HTTPS
# with no value turns the HTTPS listener off, which is a real thing to want.
#
# Once the server has started once, every "first run only" line above can be
# deleted: it is ignored from then on, and leaving it invites the confusion of
# a file that says one thing while the server does another. What has to stay
# is TEANODE_DATABASE_URL, TEANODE_INSTANCE_ID if you set one, and anything
# the compose file reads for a service other than the server.
`,
		bootstrap.Prefix, databaseUrl, postgresLine(postgresPassword),
		bootstrap.Prefix,
		bootstrap.Prefix, hostname,
		bootstrap.Prefix, domain,
		bootstrap.Prefix, command.String("data-directory"),
		bootstrap.Prefix, bootstrap.Prefix, bootstrap.Prefix, bootstrap.Prefix, bootstrap.Prefix, bootstrap.Prefix,
		bootstrap.Prefix, hostname,
		bootstrap.Prefix, bootstrap.Prefix,
		bootstrap.Prefix, bootstrap.Prefix, bootstrap.Prefix, bootstrap.Prefix,
		bootstrap.Prefix, bootstrap.Prefix, bootstrap.Prefix,
	)

	if preset == "assistant" {
		if command.String("domain") != "" {
			return fmt.Errorf("the assistant preset does not host a domain; choose the mail preset")
		}
		lines := strings.Split(content, "\n")
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.HasPrefix(line, "TEANODE_SERVER_DOMAIN=") || strings.HasPrefix(line, "TEANODE_SERVER_NAME=") || strings.HasPrefix(line, "TEANODE_TLS_HOSTS=") || strings.HasPrefix(line, "TEANODE_LISTEN_SMTP_") || strings.HasPrefix(line, "TEANODE_LISTEN_IMAP") {
				continue
			}
			if line == "TEANODE_LISTEN_HTTP=:80" {
				line = "TEANODE_LISTEN_HTTP=127.0.0.1:8080"
			}
			if line == "TEANODE_LISTEN_HTTPS=:443" {
				line = "TEANODE_LISTEN_HTTPS="
			}
			if line == "TEANODE_TLS_ACME_ENABLED=true" {
				line = "TEANODE_TLS_ACME_ENABLED=false"
			}
			kept = append(kept, line)
		}
		content = strings.Join(kept, "\n")
	}
	content += "\nTEANODE_SERVICE_PRESET=" + preset + "\n"
	filename := command.String("output")
	if filename == "-" {
		fmt.Print(content)
		return nil
	}
	if _, err := os.Stat(filename); err == nil && !command.Bool("force") {
		return fmt.Errorf("%s already exists; pass --force to overwrite it", filename)
	}
	// It carries a database password, so it is readable only by the user that
	// wrote it.
	if err := os.WriteFile(filename, []byte(content), 0o600); err != nil {
		return err
	}

	fmt.Printf("wrote %s\n\n", filename)
	if preset == "assistant" {
		fmt.Printf("Next steps: configure secure web access, start the server, claim your account, and choose services in Server > Setup. Hosted mail is off.\n")
		return nil
	}
	fmt.Printf("Next steps:\n")
	fmt.Printf("  1. edit %s: set the host name, the domain, and an ACME contact address\n", filename)
	fmt.Printf("  2. docker compose up -d\n")
	fmt.Printf("  3. open the dashboard, create your account, and add your domain\n")
	fmt.Printf("  4. publish the DNS records it lists\n")
	fmt.Printf("  5. once it is up, delete the \"first run only\" lines from %s\n\n", filename)
	fmt.Printf("Each domain is given a signing key when it is added, so DKIM is set up\n")
	fmt.Printf("for you; the dashboard shows the record to publish.\n")
	return nil
}

func newConfigInitCommand() *cli.Command {
	return &cli.Command{
		Name:  "init",
		Usage: "migrate the database and store the configuration the environment describes",
		Description: "\"teanode run\" does this by itself on a first start. It is a command of\n" +
			"its own so that a deployment can do the schema change and the first\n" +
			"configuration as a deliberate step, and so that the other commands have\n" +
			"something to read before the server has ever run.\n\n" +
			"Does nothing to a database that already holds a configuration.",
		Action: runConfigInit,
	}
}

func runConfigInit(ctx context.Context, command *cli.Command) error {
	bootstrapped, err := bootstrap.Load()
	if err != nil {
		return err
	}

	// This command migrates, so it is one of the three that must not reach the
	// database ahead of a staged upgrade. It is run with "docker compose exec"
	// against a running container as often as anything here.
	upgrade.ExecStagedBeforeMigrating(bootstrapped.UpgradeDirectory, version.Version())

	database, closeDatabase, err := cmd.OpenBootstrapDatabase(bootstrapped)
	if err != nil {
		return err
	}
	defer closeDatabase()

	if err := migrate(database, bootstrapped.UpgradeDirectory); err != nil {
		return err
	}

	secretFile, err := bootstrapped.ReadSecretFile()
	if err != nil {
		return err
	}
	seeded, err := configstore.Initialize(database, bootstrapped.SeedConfiguration, secretFile)
	if err != nil {
		return err
	}
	if !seeded {
		fmt.Printf("this database is already configured; nothing was changed\n")

		store, err := configstore.OpenStore(database, bootstrapped.Database, secretFile)
		if err != nil {
			return err
		}
		defer func() {
			_ = store.Close()
		}()
		bootstrapped.ReportIgnoredSeed(store.Current())
		return nil
	}
	if err := seedDomain(database, bootstrapped); err != nil {
		return err
	}

	fmt.Printf("the database is ready\n\n")
	fmt.Printf("Start the server, open the dashboard, and create your account. The\n")
	fmt.Printf("environment is not read again: change settings there from now on.\n")
	return nil
}

func newConfigValidateCommand() *cli.Command {
	return &cli.Command{
		Name:  "validate",
		Usage: "check the configuration and report every problem found",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "file",
				Usage: "check a teanode.yaml instead of the stored configuration, before importing it",
			},
		},
		Action: func(ctx context.Context, command *cli.Command) error {
			if filename := command.String("file"); filename != "" {
				configuration, err := config.Load(filename)
				if err != nil {
					return err
				}
				if err := configuration.ValidateFiles(); err != nil {
					return err
				}
				fmt.Printf("%s is valid\n", filename)
				return nil
			}

			configuration, err := cmd.LoadLocalConfiguration()
			if err != nil {
				return err
			}
			if err := configuration.ValidateFiles(); err != nil {
				return err
			}
			fmt.Printf("the stored configuration is valid\n")
			return nil
		},
	}
}

func newConfigShowCommand() *cli.Command {
	return &cli.Command{
		Name:  "show",
		Usage: "print the configuration with defaults applied and secrets hidden",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "show-secrets",
				Usage: "print keys, passwords and the server secret in the clear",
			},
		},
		Action: func(ctx context.Context, command *cli.Command) error {
			configuration, err := cmd.LoadLocalConfiguration()
			if err != nil {
				return err
			}
			if !command.Bool("show-secrets") {
				redacted, err := configuration.Redact()
				if err != nil {
					return err
				}
				configuration = redacted
			}
			encoder := yaml.NewEncoder(os.Stdout)
			encoder.SetIndent(2)
			if err := encoder.Encode(configuration); err != nil {
				return err
			}
			return encoder.Close()
		},
	}
}

func newConfigExportCommand() *cli.Command {
	return &cli.Command{
		Name:  "export",
		Usage: "write the stored settings to a file",
		Description: "The counterpart to \"config import\": the server's settings, in a form\n" +
			"that can be loaded into another one. Domains, aliases, credentials and\n" +
			"users are rows in the database, not settings, and travel with a database\n" +
			"backup instead.\n\n" +
			"The file carries the server secret and the session key in the clear — it\n" +
			"has to, or restoring it would invalidate every SMTP password. It is\n" +
			"written readable only by you. Treat it as a private key.",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:     "file",
				Aliases:  []string{"f"},
				Usage:    "where to write it",
				Required: true,
			},
			&cli.BoolFlag{
				Name:  "force",
				Usage: "overwrite an existing file",
			},
		},
		Action: func(ctx context.Context, command *cli.Command) error {
			filename := command.String("file")
			if _, err := os.Stat(filename); err == nil && !command.Bool("force") {
				return fmt.Errorf("%s already exists; pass --force to overwrite it", filename)
			}

			configuration, err := cmd.LoadLocalConfiguration()
			if err != nil {
				return err
			}
			if err := config.Save(filename, configuration); err != nil {
				return err
			}

			fmt.Printf("wrote %s\n", filename)
			fmt.Printf("  the settings; domains, aliases, credentials and users are rows, and a\n")
			fmt.Printf("  database backup is what carries those\n\n")
			fmt.Printf("It contains secrets in the clear. Load it back with:\n")
			fmt.Printf("  teanode config import --file %s\n", filename)
			return nil
		},
	}
}

// seedDomain creates the domain a first run names, once the settings that
// decide its subdomain and selector are stored.
func seedDomain(database db.Database, bootstrapped *bootstrap.Bootstrap) error {
	seed, err := bootstrapped.SeedConfiguration()
	if err != nil {
		return err
	}
	domain, err := bootstrapped.SeedDomainRow(seed)
	if err != nil {
		return err
	}
	if domain == nil {
		return nil
	}
	if err := database.SetSecret(seed.Secret()); err != nil {
		return err
	}
	return database.Transaction(func(tx db.Transaction) error {
		if existing, err := tx.GetDomainByName(domain.Domain); err != nil {
			return err
		} else if existing != nil {
			return nil
		}
		// Named for itself, like a domain created in the web UI: the name is
		// unique already and reads well wherever the identifier appears.
		domain.ID = domain.Domain
		if _, err := tx.CreateDomain(domain); err != nil {
			return err
		}
		log.Noticef("created the domain %q named by the environment; publish %s before its mail can be verified",
			domain.Domain, models.DomainKeyName(domain.DKIM.Selector, domain.Domain))
		return nil
	})
}
