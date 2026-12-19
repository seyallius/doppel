package misc

import (
	"time"
)

type Item struct{ N int }

type Alias = Item

type Level int

type Misc struct {
	A      Alias
	AP     *Alias
	Items  []Item
	PItems []*Item
	Nested [][]int
	MS     map[string][]string
	MP     map[string]*Item
	MI     map[string]Item
	Arr    [3]int
	AnyMap map[string]any
	Lvl    Level
	LvlP   *Level
	Lvls   []Level
	When   *time.Time
	Dur    time.Duration
	Fn     func() `doppel:"-"`
	Ch     chan int `doppel:"-"`
	Anon   struct{ A int } `doppel:"shallow"`
	Meta   any `doppel:"cloneany"`
	Raw    []byte
	Err    error `doppel:"shallow"`
	Pad    string `doppel:"deep"`
	Cl     Item `doppel:"clone"`
	Em     map[string]int `doppel:"empty"`
	EmP    *Item `doppel:"empty"`
}

func CloneMiscCl(v Item) (Item, error) { return v, nil }
