package kube

import (
	"log"
	"runtime/debug"

	"github.com/skyline75489/kubenaut/internal/crashlog"
)

// recoverGoroutine recovers panics in kube background worker goroutines so a
// single failure is recorded in the shared crash log instead of terminating
// the whole process.
func recoverGoroutine(source string) {
	if r := recover(); r != nil {
		stack := debug.Stack()
		if path, err := crashlog.Write(source, r, stack); err != nil {
			log.Printf("kubenaut: recovered panic in %s: %v (failed to write crash log: %v)", source, r, err)
		} else {
			log.Printf("kubenaut: recovered panic in %s: %v (crash report: %s)", source, r, path)
		}
	}
}
