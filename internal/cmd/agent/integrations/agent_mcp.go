// Package integrations connects the agent to tools, providers and devices.
package integrations

import (
	"context"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
)

// The connected servers, from a terminal: which there are, and connecting
// one with your own credential. Authorizing one is done in the browser —
// the address is printed and the dashboard finishes it.
//
// And `serve`, which goes the other way: this command line answering the
// protocol so that a harness here can use the agent's own tools.

func NewMCPCommand() *cli.Command {
	return &cli.Command{
		Name:  "mcp",
		Usage: "the connected servers your agent reaches out to, and serving your agent's own tools to a program here",
		Commands: []*cli.Command{
			{
				Name:   "list",
				Usage:  "the servers, and where you stand with each",
				Flags:  []cli.Flag{cmd.JSONFlag()},
				Action: runAgentMcpList,
			},
			{
				Name:      "connect",
				Usage:     "connect a server: --credential for one that takes yours (- reads it from stdin); an authorizing server prints the address to open",
				ArgsUsage: "<server>",
				Flags: []cli.Flag{
					cmd.JSONFlag(),
					&cli.StringFlag{Name: "credential", Usage: "your credential for the server; - reads it from stdin"},
					&cli.BoolFlag{Name: "loopback", Usage: "bring the authorization back to this terminal, for a service that answers only to a loopback address"},
				},
				Action: runAgentMcpConnect,
			},
			{
				Name:      "disconnect",
				Usage:     "forget your credential or authorization for a server",
				ArgsUsage: "<server>",
				Flags:     []cli.Flag{cmd.JSONFlag()},
				Action:    runAgentMcpDisconnect,
			},
			// And the other direction: this server answering the protocol
			// for a program on this machine.
			newAgentMcpServeCommand(),
		},
	}
}

func runAgentMcpList(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	servers, err := client.ListAgentServers(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(servers)
	}
	rows := make([][]string, 0, len(servers))
	for _, server := range servers {
		state := server.Status
		if state == "" {
			state = "no connection needed"
		}
		if !server.Enabled {
			state = "off"
		}
		where := server.Transport
		if server.Location == "computer" {
			where += " on their computer"
		}
		rows = append(rows, []string{server.Name, where, server.Auth, state, server.LastError})
	}
	return cmd.PrintTable([]string{"server", "transport", "auth", "status", "error"}, rows)
}

func runAgentMcpConnect(ctx context.Context, command *cli.Command) error {
	name := command.Args().First()
	if name == "" {
		return fmt.Errorf("which server? teanode agent mcp list shows them")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	servers, err := client.ListAgentServers(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	var server *client.AgentServer
	for _, candidate := range servers {
		if candidate.Name == name {
			server = candidate
		}
	}
	if server == nil {
		return fmt.Errorf("there is no server %q", name)
	}
	if server.Auth == "oauth" {
		if command.Bool("loopback") {
			return connectThroughLoopback(ctx, command, connection, name)
		}
		address, err := client.BeginAgentServerOAuth(ctx, connection, name, strings.TrimSuffix(connection.URL(), "/")+"/settings/agent?connect="+name)
		if err != nil {
			return cmd.Describe(command, err)
		}
		_, _ = fmt.Fprintf(command.Writer, "Open this address in your browser to authorize %s; the dashboard finishes the connection:\n\n%s\n\n", name, address)
		_, _ = fmt.Fprintf(command.Writer, "If the service will not send the authorization to this server, try --loopback,\nwhich brings it back to this terminal instead.\n")
		return nil
	}
	credential, err := cmd.ReadAgentValue(command, command.String("credential"))
	if err != nil {
		return err
	}
	view, err := client.ConnectAgentServer(ctx, connection, name, credential)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(view)
	}
	if view.Status == "error" {
		return fmt.Errorf("%s did not answer: %s", name, view.LastError)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s: %s, %d tool(s)\n", name, view.Status, view.Tools)
	return nil
}

func runAgentMcpDisconnect(ctx context.Context, command *cli.Command) error {
	name := command.Args().First()
	if name == "" {
		return fmt.Errorf("which server? teanode agent mcp list shows them")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	view, err := client.DisconnectAgentServer(ctx, connection, name)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(view)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s: %s\n", name, view.Status)
	return nil
}

// connectThroughLoopback authorizes with the code coming back to this
// terminal rather than to the dashboard. Some services send an
// authorization only to a loopback address, which is the flow meant for a
// program on somebody's own machine; the code never leaves this computer
// except to the server that asked for it.
func connectThroughLoopback(ctx context.Context, command *cli.Command, connection *client.Client, name string) error {
	listener, err := newOAuthLoopback(ctx)
	if err != nil {
		return err
	}
	defer listener.Close()

	address, err := client.BeginAgentServerOAuth(ctx, connection, name, listener.Redirect())
	if err != nil {
		return cmd.Describe(command, err)
	}
	_, _ = fmt.Fprintf(command.Writer, "Open this address in your browser to authorize %s:\n\n%s\n\nWaiting for it to come back to %s …\n", name, address, listener.Redirect())
	_ = cmd.OpenBrowser(address)

	result, err := listener.Wait(ctx, cmd.LoginTimeout)
	if err != nil {
		return err
	}
	view, err := client.FinishAgentServerOAuth(ctx, connection, name, result.Code, result.State)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(view)
	}
	if view.Status == "error" {
		return fmt.Errorf("%s did not answer: %s", name, view.LastError)
	}
	_, _ = fmt.Fprintf(command.Writer, "%s: %s, %d tool(s)\n", name, view.Status, view.Tools)
	return nil
}
