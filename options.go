package iuv

import (
	"errors"
	"time"
)

// RunOption configures one validation call, never the reusable client.
type RunOption func(*runOptions) error

type runOptions struct {
	concurrency    int
	observe        func(Event)
	depth          Depth
	readbackDelays [3]time.Duration
}

// Depth selects inexpensive built-in checks or additional behavioral experiments.
type Depth string

const (
	Basic Depth = "basic"
	Deep  Depth = "deep"
)

// WithDepth enables repeated sampling, parallel tool-call controls and Responses persistence checks in Deep mode.
// Other checks retain their normal behavior. The default is Basic.
func WithDepth(depth Depth) RunOption {
	return func(o *runOptions) error {
		if depth != Basic && depth != Deep {
			return errors.New("depth must be basic or deep")
		}
		o.depth = depth
		return nil
	}
}

// WithConcurrency bounds active checks, including baselines, within this call.
// The default is 2. Independent validation calls have independent limits.
func WithConcurrency(n int) RunOption {
	return func(o *runOptions) error {
		if n < 1 || n > 128 {
			return errors.New("concurrency must be between 1 and 128")
		}
		o.concurrency = n
		return nil
	}
}

// WithObserver observes execution events serially within this call. The observer
// must return promptly. A nil observer disables delivery. An observer panic
// propagates after the executor cancels and joins its workers.
func WithObserver(observe func(Event)) RunOption {
	return func(o *runOptions) error {
		o.observe = observe
		return nil
	}
}

func resolveOptions(opts []RunOption) (runOptions, error) {
	o := runOptions{concurrency: 2, depth: Basic, readbackDelays: [3]time.Duration{0, time.Second, 3 * time.Second}}
	for _, option := range opts {
		if option == nil {
			return o, errors.New("run option must not be nil")
		}
		if err := option(&o); err != nil {
			return o, err
		}
	}
	return o, nil
}
