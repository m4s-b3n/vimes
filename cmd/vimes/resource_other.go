//go:build !unix

package main

func resourceUsage() (int64, float64) { return 0, 0 }
