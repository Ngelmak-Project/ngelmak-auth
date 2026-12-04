package security

import (
	"github.com/google/wire"
)

var JwtProviderSet = wire.NewSet(
	New,
)
