package manager

import (
	"github.com/Harry2687/bitmagnet-ng/internal/database/dao"
	"gorm.io/gorm"
)

type manager struct {
	dao *dao.Query
	db  *gorm.DB
}
