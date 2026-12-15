package banning

import (
	"errors"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/protocol/metainfo"
)

type sizeChecker struct {
	min int64
}

func (c sizeChecker) Check(info metainfo.Info) error {
	if info.Length < 0 {
		return errors.New("negative file length")
	}

	for _, f := range info.Files {
		if f.Length < 0 {
			return errors.New("negative file length")
		}
	}

	if info.TotalLength() < c.min {
		return errors.New("size too small")
	}

	return nil
}
