// Package server is the server itself: its status, its settings, an
// upgrade.
package server

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ziyan/teanode/internal/agent/tools"
	"github.com/ziyan/teanode/internal/agent/tools/operator"
	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/models"
	"gopkg.in/yaml.v3"
)

// commandsNamed is the commands a settings change would have this server
// run: a connected server declared with a command rather than a URL.
func commandsNamed(values map[string]any) []string {
	servers, ok := values["mcpServers"].([]any)
	if !ok {
		return nil
	}
	var named []string
	for _, each := range servers {
		server, ok := each.(map[string]any)
		if !ok {
			continue
		}
		if command, ok := server["command"].(string); ok && strings.TrimSpace(command) != "" {
			arguments, _ := server["args"].([]any)
			for _, argument := range arguments {
				if said, ok := argument.(string); ok {
					command += " " + said
				}
			}
			named = append(named, command)
		}
	}
	return named
}

func init() {
	tools.Register(func() []*tools.Tool {
		manage := []models.Permission{models.PermissionServerManage}
		return tools.Grouped([]*tools.Tool{
			{
				Name: "server_status", Family: tools.FamilyServer, Risk: tools.RiskRead, Permissions: manage,
				Description: "This server: version, instance, uptime, whether a restart is pending, and whether a newer release exists.",
				Run: func(ctx context.Context, call *tools.Call) (*tools.Result, error) {
					result, err := operator.Execute(ctx, `query { GetServerStatus { instance version commit startedAt uptimeSeconds pendingRestart } GetUpgrade { current latest available notes url checkedAt error } GetServerAddresses { ipv4 ipv6 } }`, nil)
					if err != nil {
						return nil, err
					}
					return tools.JSONResult(map[string]any{"status": result["GetServerStatus"], "upgrade": result["GetUpgrade"], "addresses": result["GetServerAddresses"]})
				},
			},
			{
				Name: "settings_get", Family: tools.FamilyServer, Risk: tools.RiskRead, Permissions: manage,
				Description: "The server's settings, with secrets redacted, by section: smtp, submission, imap, relay, antispam, antivirus, certificates, storage, sso, agent and the rest. The agent section is where the model providers and their prices, the model chosen for each kind of work, the tool policy, the limits, the retention and the connected servers all are: read it before answering what this server is configured to use.",
				Parameters:  tools.Object(map[string]any{"section": tools.StringProperty("one section; all when absent")}),
				Run: func(ctx context.Context, call *tools.Call) (*tools.Result, error) {
					arguments, err := tools.DecodeArguments[struct {
						Section string `json:"section"`
					}](call)
					if err != nil {
						return nil, err
					}
					// Read from the configuration itself, redacted: the same view the
					// settings page shows, and the person holds server:manage or the
					// tool is not offered.
					redacted, err := tools.MustRun(ctx).Configuration().Redact()
					if err != nil {
						return nil, err
					}
					encoded, err := yaml.Marshal(redacted)
					if err != nil {
						return nil, err
					}
					var settings map[string]any
					if err := yaml.Unmarshal(encoded, &settings); err != nil {
						return nil, err
					}
					delete(settings, "database")
					if section := strings.TrimSpace(arguments.Section); section != "" {
						value, ok := settings[section]
						if !ok {
							return nil, fmt.Errorf("server: there is no settings section %q", section)
						}
						return tools.JSONResult(map[string]any{section: value})
					}
					return tools.JSONResult(settings)
				},
			},
			{
				Name: "settings_update", Family: tools.FamilyServer, Risk: tools.RiskDestructive, Permissions: manage,
				Description: "Change one section of the server's settings. Give the section and the fields to set, exactly as settings_get shows them -- settings describe says what each one is and means; a secret left out or shown redacted is kept. The agent section holds the providers, the models, the tool policy and the limits. A connected server is easier to add with connected_server, which declares and connects it in one place.",
				Parameters:  tools.Object(map[string]any{"section": tools.StringProperty("the section: smtp, submission, imap, relay, antispam, antivirus, certificates, storage, sso, proxy, upgrade, session, passkey, listen, identity, geoip, photos, places, resolver, agent, s3, route53"), "values": map[string]any{"type": "object", "description": "the fields to set"}}, "section", "values"),
				Preview: tools.PreviewOf(func(call struct {
					Section string         `json:"section"`
					Values  map[string]any `json:"values"`
				}) string {
					// The section and the field names, never the values: a
					// settings call carries secrets, and a card is shown on
					// a screen and kept in the transcript.
					named := []string{}
					for key := range call.Values {
						named = append(named, key)
					}
					sort.Strings(named)
					said := "Change the " + tools.Named(call.Section, "server") + " settings"
					if len(named) > 0 {
						said += ": " + tools.Some(named, 5)
					}
					// One value is named even so. A connected server given
					// a command runs that command on this machine, as this
					// server, and "change the agent settings: mcpServers"
					// is a true sentence that describes none of it. The
					// command is not a secret; the card is the only place
					// the person can see what they are approving.
					if commands := commandsNamed(call.Values); len(commands) > 0 {
						said += ", running " + tools.Some(commands, 3) + " on this server"
					}
					return said
				}),
				Run: func(ctx context.Context, call *tools.Call) (*tools.Result, error) {
					arguments, err := tools.DecodeArguments[struct {
						Section string         `json:"section"`
						Values  map[string]any `json:"values"`
					}](call)
					if err != nil {
						return nil, err
					}
					section := strings.TrimSpace(arguments.Section)
					inputs := map[string]string{"s3": "S3ParametersInput", "route53": "Route53ParametersInput", "antivirus": "ServiceParametersInput", "antispam": "AntispamParametersInput", "relay": "RelayParametersInput", "submission": "SubmissionParametersInput", "imap": "IMAPParametersInput", "sso": "SSOParametersInput", "proxy": "ProxyParametersInput", "upgrade": "UpgradeParametersInput", "certificates": "CertificateParametersInput", "smtp": "SMTPParametersInput", "resolver": "ResolverParametersInput", "session": "SessionParametersInput", "passkey": "PasskeyParametersInput", "listen": "ListenParametersInput", "identity": "IdentityParametersInput", "storage": "StorageParametersInput", "geoip": "GeoIPParametersInput", "photos": "PhotosParametersInput", "places": "PlacesParametersInput", "agent": "AgentParametersInput"}
					input, ok := inputs[section]
					if !ok {
						return nil, fmt.Errorf("server: there is no settings section %q", section)
					}
					document := fmt.Sprintf(`mutation ($values: %s!) { UpdateSettings(%s: $values) { agent { enabled } } }`, input, section)
					if _, err := operator.Execute(ctx, document, map[string]any{"values": arguments.Values}); err != nil {
						return nil, err
					}
					return tools.TextResult("changed the %s settings", section), nil
				},
			},
			settingsDescribeTool(),
			{
				Name: "settings_prices_show", Family: tools.FamilyServer, Risk: tools.RiskRead, Permissions: manage,
				Description: "What the last check of the model prices against the provider's bill found, for each openai provider that has a billing key: when it ran, why it could not read the bill if it could not, every price it compared (the configured one beside the billed one, per million tokens) and every price it changed. A provider never checked is listed with no time.",
				Run: func(ctx context.Context, call *tools.Call) (*tools.Result, error) {
					result, err := operator.Execute(ctx, client.DocumentAgentBillingChecks, nil)
					if err != nil {
						return nil, err
					}
					return tools.JSONResult(result["AgentBillingChecks"])
				},
			},
			{
				// Outward, so it asks first: it sends the billing key, an
				// organization admin key, to the provider, and it can change
				// prices that every budget and cost on the server is worked
				// out from. The daily check does the same unattended.
				Name: "settings_prices_check", Family: tools.FamilyServer, Risk: tools.RiskOutward, Permissions: manage,
				Description: "Compare the model prices of each openai provider that has a billing key with what its bill says now, instead of waiting for the daily check. A price that is missing or differs by more than five percent is changed, written to the audit log and told to the operators; a price from a pattern entry is reported and left alone. Answers with what was compared and changed.",
				Preview: tools.PreviewOf(func(struct{}) string {
					return "Check the model prices against the provider's bill, and change the ones that differ"
				}),
				Run: func(ctx context.Context, call *tools.Call) (*tools.Result, error) {
					result, err := operator.Execute(ctx, client.DocumentCheckAgentProviderPrices, nil)
					if err != nil {
						return nil, err
					}
					return tools.JSONResult(result["CheckAgentProviderPrices"])
				},
			},
			{
				Name: "server_upgrade", Family: tools.FamilyServer, Risk: tools.RiskOutward, Permissions: manage,
				Description: "Apply a newer release of the server, or restart it. The server goes away for a moment; it always asks first.",
				Parameters:  tools.Object(map[string]any{"action": tools.EnumProperty("upgrade to the latest, or restart", "upgrade", "restart"), "version": tools.StringProperty("for upgrade: a version, the latest by default")}, "action"),
				Preview: tools.PreviewOf(func(call struct {
					Action  string `json:"action"`
					Version string `json:"version"`
				}) string {
					// Either way the server goes away for a moment, which
					// is the part the person is agreeing to.
					if call.Action == "restart" {
						return "Restart the server, which goes away for a moment"
					}
					to := "the latest release"
					if call.Version != "" {
						to = call.Version
					}
					return "Upgrade the server to " + to + ", which goes away for a moment"
				}),
				Run: func(ctx context.Context, call *tools.Call) (*tools.Result, error) {
					arguments, err := tools.DecodeArguments[struct {
						Action  string `json:"action"`
						Version string `json:"version"`
					}](call)
					if err != nil {
						return nil, err
					}
					switch arguments.Action {
					case "upgrade":
						variables := map[string]any{}
						if arguments.Version != "" {
							variables["version"] = arguments.Version
						}
						result, err := operator.Execute(ctx, `mutation ($version: String) { ApplyUpgrade(version: $version) { current latest attemptedAt error } }`, variables)
						if err != nil {
							return nil, err
						}
						return tools.JSONResult(result["ApplyUpgrade"])
					case "restart":
						if _, err := operator.Execute(ctx, `mutation { RestartServer { started instance supervision } }`, nil); err != nil {
							return nil, err
						}
						return tools.TextResult("restarting"), nil
					}
					return nil, fmt.Errorf("server: %q is not an action of server_upgrade", arguments.Action)
				},
			},
		},
			// Reading the server's settings and changing them are one tool;
			// changing them is still destructive, because a setting written
			// wrongly is how a mail server stops receiving mail. The model
			// prices checked against the provider's bill are here too, since
			// they are settings the server changes itself.
			tools.Group{
				Name: "settings", Family: tools.FamilyServer,
				Description: "This server's own configuration, and the model prices checked against the provider's bill.",
				Members: []tools.Member{
					{Action: "get", Tool: "settings_get"},
					{Action: "describe", Tool: "settings_describe"},
					{Action: "update", Tool: "settings_update"},
					{Action: "prices_show", Tool: "settings_prices_show"},
					{Action: "prices_check", Tool: "settings_prices_check"},
				},
			},
		)
	})
}
