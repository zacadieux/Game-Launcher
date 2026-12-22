package main

import "time"

func mustTime(s string) time.Time { t, _ := time.Parse(time.RFC3339, s); return t }
