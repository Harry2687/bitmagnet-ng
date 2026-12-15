package banning

import (
	"errors"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
)

const maxIndexedStringBytes = 2048

type nameLengthChecker struct {
	min int
	max int
}

func (c nameLengthChecker) Check(info metainfo.Info) error {
	nameLen := len(info.BestName())
	if nameLen < c.min {
		return errors.New("name too short")
	}

	if c.max > 0 && nameLen > c.max {
		return errors.New("name too long")
	}

	if c.max > 0 {
		for _, file := range info.Files {
			if len(file.DisplayPath(&info)) > c.max {
				return errors.New("file path too long")
			}
		}
	}

	return nil
}
