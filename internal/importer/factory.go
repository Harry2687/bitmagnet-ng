package importer

import (
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

type Params struct {
	fx.In
	Dao lazy.Lazy[*dao.Query]
	DB  lazy.Lazy[*gorm.DB]
}

type Result struct {
	fx.Out
	Importer   lazy.Lazy[Importer]
	BatchStore lazy.Lazy[BatchStore]
}

func New(p Params) Result {
	return Result{
		Importer: lazy.New(func() (Importer, error) {
			d, err := p.Dao.Get()
			if err != nil {
				return nil, err
			}

			return importer{
				dao:         d,
				bufferSize:  100,
				maxWaitTime: 500 * time.Millisecond,
			}, nil
		}),
		BatchStore: lazy.New(func() (BatchStore, error) {
			db, err := p.DB.Get()
			if err != nil {
				return nil, err
			}

			return NewBatchStore(db), nil
		}),
	}
}
