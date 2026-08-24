package main

import (
	"flag"
	"time"
)

type Config struct {
	Addr     string
	DataDir  string
	Interval time.Duration
	MaxOpen  int
}

func ParseConfig() Config {
	addr := flag.String("addr", "127.0.0.1:8090", "")
	dir := flag.String("dir", "./data", "")
	interval := flag.Duration("interval", 30*time.Second, "")
	maxOpen := flag.Int("max-open", 8, "")
	flag.Parse()
	return Config{
		Addr:     *addr,
		DataDir:  *dir,
		Interval: *interval,
		MaxOpen:  *maxOpen,
	}
}
