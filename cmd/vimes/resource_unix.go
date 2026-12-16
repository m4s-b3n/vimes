//go:build unix

package main

import (
	"runtime"
	"syscall"
)

// resourceUsage returns peak resident memory and consumed CPU time.
func resourceUsage() (int64, float64) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, 0
	}
	maxRSS := int64(usage.Maxrss) //nolint:unconvert // Rusage field width varies by architecture.
	if runtime.GOOS != "darwin" {
		maxRSS *= 1024
	}
	cpu := float64(usage.Utime.Sec+usage.Stime.Sec) + float64(usage.Utime.Usec+usage.Stime.Usec)/1e6
	return maxRSS, cpu
}
