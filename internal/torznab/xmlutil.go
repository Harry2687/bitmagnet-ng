package torznab

import (
	"bytes"
	"encoding/xml"
)

type XMLer interface {
	XML() ([]byte, error)
}

func objToXML(obj any) ([]byte, error) {
	var buf bytes.Buffer

	_, _ = buf.WriteString(xml.Header)

	enc := xml.NewEncoder(&buf)
	enc.Indent("", "  ")

	if err := enc.Encode(obj); err != nil {
		return nil, err
	}

	if err := enc.Flush(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
