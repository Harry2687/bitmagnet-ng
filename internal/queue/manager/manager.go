package manager

import (
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/database/dao"
	"gorm.io/gorm"
)

type manager struct {
	dao *dao.Query
	db  *gorm.DB
}
