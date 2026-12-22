// Package repo is a fixture for goapi's tests.
package repo

import "errors"

// ErrDone says a Runner finished.
var ErrDone = errors.New("done")

// Runner takes steps.
type Runner struct {
	// Steps caps the run.
	Steps  int
	hidden int
}

// NewRunner returns a Runner with Steps set.
func NewRunner(steps int) *Runner { return &Runner{Steps: steps} }

// Run takes Runner.Steps steps and returns ErrDone. Stepper does the same one step at a time.
func (r *Runner) Run() error { return ErrDone }

// Stepper takes one step.
type Stepper interface {
	// Step takes one step.
	Step() error
}

// Config configures a Runner.
type Config struct{}
