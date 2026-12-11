//go:build !windows && !darwin && !linux

package app

import "time"

func OpenDesktopWindow(opts DesktopWindowOptions) (*DesktopWindow, error) {
	if err := OpenURL(opts.URL); err != nil {
		return nil, err
	}
	return &DesktopWindow{Dedicated: false, StartedAt: time.Now()}, nil
}
