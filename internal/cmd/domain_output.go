package cmd

import (
	"fmt"

	"github.com/ziyan/teanode/internal/client"
)

// PrintDomainKey shows the signing record to publish and its verification result.
func PrintDomainKey(domain *client.Domain) error {
	if !domain.HasDKIMKey {
		return fmt.Errorf("%q has no signing key; run 'teanode dkim generate %s'", domain.Domain, domain.Domain)
	}
	record := DKIMRecord(domain)
	if record == nil {
		return fmt.Errorf("%q has a signing key, but the server did not report a record for it", domain.Domain)
	}

	if record.Verified {
		fmt.Printf("This record is already published and correct:\n\n")
	} else {
		fmt.Printf("Publish this DNS record, then wait for it to propagate:\n\n")
	}
	fmt.Printf("  type:  TXT\n")
	fmt.Printf("  name:  %s\n", record.Name)
	fmt.Printf("  value: %s\n", record.Expected)
	if !record.Verified && len(record.Found) > 0 {
		fmt.Printf("\nWhat is published now, which does not match:\n")
		for _, found := range record.Found {
			fmt.Printf("  %s\n", found)
		}
	}
	fmt.Printf("\nSome providers require the value to be split into 255 character chunks;\n")
	fmt.Printf("most do that for you. Check it with:\n\n")
	fmt.Printf("  dig +short TXT %s\n", record.Name)
	return nil
}

// DKIMRecord picks the signing key's record out of the domain's record set.
// It is the only TXT record whose name carries the selector.
func DKIMRecord(domain *client.Domain) *client.Record {
	if domain.Records == nil {
		return nil
	}
	name := domain.DKIMSelector + "._domainkey." + domain.Domain
	return domain.Records.FindRecord("TXT", name)
}
