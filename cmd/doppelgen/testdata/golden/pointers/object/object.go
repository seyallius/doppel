package object

import (
	"example.com/app/other"
	"example.com/ext"
)

type Outer struct {
	P    *other.Inner
	Pool *ext.Conn
	Same *other.Inner `doppel:"shallow"`
	PP   **other.Inner
	Arr  [2]*other.Inner
}

func CloneOuterPool(c *ext.Conn) (*ext.Conn, error) { return c, nil }
