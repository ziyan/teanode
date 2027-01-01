package cmd

import (
	"fmt"

	"github.com/ziyan/teanode/internal/client"
)

// PrintDeliveries prints the delivery table for mail and queue listings.
func PrintDeliveries(deliveries []*client.Delivery) error {
	rows := make([][]string, 0, len(deliveries))
	for _, delivery := range deliveries {
		rows = append(rows, []string{
			delivery.ID, delivery.MailID, delivery.Kind, delivery.Recipient, delivery.Status,
			fmt.Sprint(delivery.Attempts), FormatTime(delivery.RetryAt), Truncate(delivery.Error, 50),
		})
	}
	return PrintTable([]string{"ID", "MAIL", "KIND", "RECIPIENT", "STATUS", "ATTEMPTS", "NEXT TRY", "ERROR"}, rows)
}
