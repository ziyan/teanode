package finance

import "github.com/ziyan/teanode/internal/util/errorprefix"

var withoutPrefix = errorprefix.New("missing prefix")
var withoutFormatPrefix = errorprefix.Errorf("missing prefix: %s", "value")
