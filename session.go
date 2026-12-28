package main

type Stats struct {
	Requests, Input, Output int
	Seconds                 float64
}
type Session struct {
	ID, Revision int64  `json:"-"`
	Title        string `json:"-"`
	History      []Message
	Thinking     bool
	Stats        Stats
}
