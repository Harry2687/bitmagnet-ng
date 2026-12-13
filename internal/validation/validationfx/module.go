package validationfx

import (
	"github.com/Harry2687/bitmagnet-ng/internal/validation"
	"go.uber.org/fx"
)

func New() fx.Option {
	return fx.Module(
		"validation",
		fx.Provide(validation.New),
	)
}
