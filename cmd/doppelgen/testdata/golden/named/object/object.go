package object

import (
	"example.com/ext"
	"example.com/named/pipeline/types"
)

type LocalStr string
type LocalInt int
type LocalBool bool
type LocalNames []string
type LocalAttrs map[string]bool
type LocalShape interface{ Area() float64 }
type LocalIntPtr *int
type LocalHandler func()
type LocalEvents chan int

type Shallow struct {
	Any any `doppel:"shallow"`
	Str pt.Str `doppel:"shallow"`
	Int pt.Int `doppel:"shallow"`
	Bool pt.Bool `doppel:"shallow"`
	Names pt.Names `doppel:"shallow"`
	Attrs pt.Attrs `doppel:"shallow"`
	LStr LocalStr `doppel:"shallow"`
	LInt LocalInt `doppel:"shallow"`
	LBool LocalBool `doppel:"shallow"`
	LNames LocalNames `doppel:"shallow"`
	LAttrs LocalAttrs `doppel:"shallow"`
	IntPtr pt.IntPtr `doppel:"shallow"`
	Handler pt.Handler `doppel:"shallow"`
	Events pt.Events `doppel:"shallow"`
	LIntPtr LocalIntPtr `doppel:"shallow"`
	LHandler LocalHandler `doppel:"shallow"`
	LEvents LocalEvents `doppel:"shallow"`
}

type Skipped struct {
	ID int
	AnyS any `doppel:"-"`
	StrS pt.Str `doppel:"-"`
	IntS pt.Int `doppel:"-"`
	BoolS pt.Bool `doppel:"-"`
	NamesS pt.Names `doppel:"-"`
	AttrsS pt.Attrs `doppel:"-"`
	LStrS LocalStr `doppel:"-"`
	LIntS LocalInt `doppel:"-"`
	LBoolS LocalBool `doppel:"-"`
	LNamesS LocalNames `doppel:"-"`
	LAttrsS LocalAttrs `doppel:"-"`
	IntPtrS pt.IntPtr `doppel:"-"`
	HandlerS pt.Handler `doppel:"-"`
	EventsS pt.Events `doppel:"-"`
	LIntPtrS LocalIntPtr `doppel:"-"`
	LHandlerS LocalHandler `doppel:"-"`
	LEventsS LocalEvents `doppel:"-"`
}

type Emptied struct {
	ID int
	AnyE any `doppel:"empty"`
	StrE pt.Str `doppel:"empty"`
	IntE pt.Int `doppel:"empty"`
	BoolE pt.Bool `doppel:"empty"`
	NamesE pt.Names `doppel:"empty"`
	AttrsE pt.Attrs `doppel:"empty"`
	LStrE LocalStr `doppel:"empty"`
	LIntE LocalInt `doppel:"empty"`
	LBoolE LocalBool `doppel:"empty"`
	LNamesE LocalNames `doppel:"empty"`
	LAttrsE LocalAttrs `doppel:"empty"`
	IntPtrE pt.IntPtr `doppel:"empty"`
	HandlerE pt.Handler `doppel:"empty"`
	EventsE pt.Events `doppel:"empty"`
	LIntPtrE LocalIntPtr `doppel:"empty"`
	LHandlerE LocalHandler `doppel:"empty"`
	LEventsE LocalEvents `doppel:"empty"`
}

type Deep struct {
	Any any
	Str pt.Str
	Int pt.Int
	Bool pt.Bool
	Names pt.Names
	Attrs pt.Attrs
	LStr LocalStr
	LInt LocalInt
	LBool LocalBool
	LNames LocalNames
	LAttrs LocalAttrs
	IntPtr pt.IntPtr
	Handler pt.Handler
	Events pt.Events
	LIntPtr LocalIntPtr
	LHandler LocalHandler
	LEvents LocalEvents
	Strs  []pt.Str
	ByKey map[pt.Str]pt.Int
	P     *pt.Int
	LP    *LocalStr
}

type Ifaces struct {
	Shape   pt.Shape                    `doppel:"shallow"`
	LShape  LocalShape                  `doppel:"shallow"`
	Literal interface{ Area() float64 } `doppel:"shallow"`
	Dropped pt.Shape                    `doppel:"-"`
}

type External struct {
	Status      ext.Status    `doppel:"shallow"`
	Labels      ext.Labels    `doppel:"shallow"`
	Shaper      ext.Shaper    `doppel:"shallow"`
	SkipStatus  ext.Status    `doppel:"-"`
	SkipLabels  ext.Labels    `doppel:"-"`
	EmptyStatus ext.Status    `doppel:"empty"`
	Wrapped     WrappedStatus `doppel:"shallow"`
	Statuses    []ext.Status  `doppel:"shallow"`
	Tags        []ext.Status
	ByName      map[string]ext.Status
}

func CloneExternalTagsElem(v ext.Status) (ext.Status, error)  { return v, nil }
func CloneExternalByNameVal(v ext.Status) (ext.Status, error) { return v, nil }

type WrappedStatus ext.Status

func CloneDeepAny(v any) (any, error) { return v, nil }
