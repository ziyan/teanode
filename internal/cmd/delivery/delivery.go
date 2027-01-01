// Package delivery inspects mail deliveries and the delivery queue.
package delivery

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
)

// NewCommand builds "teanode delivery": what happened to each message
// on its way out, and the queue of what has not gone yet.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "delivery",
		Usage: "the deliveries made for handled mail, and the queue",
		Commands: []*cli.Command{
			{
				Name:  "list",
				Usage: "list deliveries for a domain, or for one message",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "domain", Usage: "the domain whose deliveries to list"},
					&cli.StringFlag{Name: "mail", Usage: "the message whose deliveries to list"},
					&cli.IntFlag{Name: "first", Value: 50, Usage: "how many to show; 0 for every one"},
					cmd.JSONFlag(),
				},
				Action: runDeliveryList,
			},
			{
				Name:  "pending",
				Usage: "list what has not been delivered yet: queued, being retried, or waiting after a failure",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "domain", Usage: "only this domain; every domain unless given"},
					&cli.IntFlag{Name: "first", Value: 0, Usage: "how many to show; 0 for every one"},
					cmd.JSONFlag(),
				},
				Action: runDeliveryPending,
			},
			{
				Name:      "get",
				Aliases:   []string{"show"},
				Usage:     "show a delivery, including the last error",
				ArgsUsage: "<delivery-id>",
				Flags:     []cli.Flag{cmd.JSONFlag()},
				Action:    runDeliveryGet,
			},
			{
				Name:      "retry",
				Usage:     "try a failed or delayed delivery again now",
				ArgsUsage: "<delivery-id>",
				Flags:     []cli.Flag{cmd.JSONFlag()},
				Action:    runDeliveryRetry,
			},
		},
	}
}

func runDeliveryList(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	var deliveries []*client.Delivery
	first := int(command.Int("first"))
	switch {
	case command.String("mail") != "":
		// One message's deliveries are few, and all of them are the answer.
		first = 0
		deliveries, err = client.ListDeliveriesByMail(ctx, connection, command.String("mail"))
	case command.String("domain") != "":
		domain, domainError := cmd.RequireDomain(ctx, command, connection, command.String("domain"))
		if domainError != nil {
			return domainError
		}
		deliveries, err = client.ListDeliveries(ctx, connection, domain.ID, cmd.PageSize(first))
	default:
		return cmd.Usage("whose deliveries? pass --domain <domain> or --mail <mail-id>; 'teanode delivery pending' lists the queue")
	}
	if err != nil {
		return cmd.Describe(command, err)
	}
	deliveries, more := cmd.CapPage(deliveries, first)
	defer cmd.NoteCapped(more, first)
	if command.Bool("json") {
		return cmd.PrintJSON(deliveries)
	}
	if len(deliveries) == 0 {
		fmt.Println("no deliveries")
		return nil
	}
	return cmd.PrintDeliveries(deliveries)
}

func runDeliveryPending(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	domainId := ""
	if name := command.String("domain"); name != "" {
		domain, err := cmd.RequireDomain(ctx, command, connection, name)
		if err != nil {
			return err
		}
		domainId = domain.ID
	}
	first := int(command.Int("first"))
	deliveries, err := client.ListPendingDeliveries(ctx, connection, domainId, cmd.PageSize(first))
	if err != nil {
		return cmd.Describe(command, err)
	}
	deliveries, more := cmd.CapPage(deliveries, first)
	defer cmd.NoteCapped(more, first)
	if command.Bool("json") {
		return cmd.PrintJSON(deliveries)
	}
	if len(deliveries) == 0 {
		fmt.Println("nothing is waiting; every delivery has been made or given up on")
		return nil
	}
	return cmd.PrintDeliveries(deliveries)
}

func runDeliveryGet(ctx context.Context, command *cli.Command) error {
	deliveryId := command.Args().First()
	if deliveryId == "" {
		return cmd.Usage("which delivery? usage: teanode delivery get <delivery-id>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	delivery, err := client.GetDelivery(ctx, connection, deliveryId)
	if err != nil {
		return cmd.DescribeNotFound(command, err, "delivery "+deliveryId)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(delivery)
	}
	return cmd.PrintFields([][2]string{
		{"id", delivery.ID},
		{"mail", delivery.MailID},
		{"domain", delivery.DomainID},
		{"alias", delivery.AliasID},
		{"kind", delivery.Kind},
		{"recipient", delivery.Recipient},
		{"status", delivery.Status},
		{"size", fmt.Sprintf("%d bytes", delivery.Size)},
		{"attempts", fmt.Sprint(delivery.Attempts)},
		{"created", cmd.FormatTime(&delivery.CreatedAt)},
		{"last attempt", cmd.FormatTime(delivery.AttemptedAt)},
		{"delivered", cmd.FormatTime(delivery.DeliveredAt)},
		{"dropped", cmd.FormatTime(delivery.DroppedAt)},
		{"next try", cmd.FormatTime(delivery.RetryAt)},
		{"error", delivery.Error},
	})
}

func runDeliveryRetry(ctx context.Context, command *cli.Command) error {
	deliveryId := command.Args().First()
	if deliveryId == "" {
		return cmd.Usage("which delivery? usage: teanode delivery retry <delivery-id>")
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	delivery, err := client.RetryDelivery(ctx, connection, deliveryId)
	if err != nil {
		return cmd.DescribeNotFound(command, err, "delivery "+deliveryId)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(delivery)
	}
	fmt.Printf("delivery %s to %s will be tried again shortly\n", delivery.ID, delivery.Recipient)
	return nil
}
