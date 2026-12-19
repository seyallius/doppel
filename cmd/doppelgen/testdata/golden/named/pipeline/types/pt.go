package pt

type Str string
type Int int
type Bool bool
type Names []string
type Attrs map[string]int
type Shape interface{ Area() float64 }
type IntPtr *int
type Handler func()
type Events chan int
