package obj

import (
	"example.com/ext"
	"example.com/lim/pt"
)

type Wrapped ext.Status
type WrappedConn ext.Conn

type Base struct{ N int }

// Wrapper is never generated; it only has the Clone() it gets from Base, which returns a *Base.
// doppel:skip-gen
type Wrapper struct {
	Base
	Extra int
}

type Holder struct {
	P   Wrapper
	W   Wrapped
	WC  WrappedConn
	Its pt.Items
	By  pt.ByName
}

func CloneHolderWC(v WrappedConn) (WrappedConn, error) { return v, nil }

func CloneHolderP(v Wrapper) (Wrapper, error) { return v, nil }
