package area

import "context"

type Resolver struct{}

func (self *Resolver) ReadInventedRecord(ctx context.Context) (string, error) {
	return "invented", nil
}
