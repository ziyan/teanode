package mail

import (
	"testing"

	"github.com/ziyan/teanode/internal/client"
)

func TestDeliverySummary(t *testing.T) {
	t.Parallel()
	deliveries := []*client.Delivery{
		{Status: "delivered"}, {Status: "attempted"}, {Status: "delivered"},
	}
	if got := deliverySummary(deliveries); got != "2 delivered, 1 attempted" {
		t.Errorf("got %q", got)
	}
	if got := deliverySummary(nil); got != "" {
		t.Errorf("no deliveries should be an empty cell, got %q", got)
	}
}
