package app

import "time"

type Box[T any] struct{ V T }

type Base struct{ BaseName string }

type Extra struct{ Note string }

type App struct {
	Base
	*Extra
	Name     string
	Level    int
	secret   string
	When     time.Time
	Wait     time.Duration
	Limit    *int
	Owner    *Base
	Tags     []string
	Owners   []Base
	Attrs    map[string]int
	ByID     map[string]Base
	Meta     interface{}
	Shared   []int             `doppel:"shallow"`
	Config   map[string]string `doppel:"shallow"`
	Password string            `doppel:"-"`
	Boxed    Box[int]          `doppel:"shallow"`
	Dropped  Box[string]       `doppel:"-"`
	Cache    []int             `doppel:"empty"`
}

func CloneAppMeta(v interface{}) (interface{}, error) { return v, nil }
