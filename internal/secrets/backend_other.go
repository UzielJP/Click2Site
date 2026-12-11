//go:build !windows && !darwin && !linux

package secrets

type unavailableBackend struct{}

func newOSBackend() Backend                           { return unavailableBackend{} }
func (unavailableBackend) Name() string               { return "unavailable" }
func (unavailableBackend) Available() bool            { return false }
func (unavailableBackend) Set(string, string) error   { return ErrUnavailable }
func (unavailableBackend) Get(string) (string, error) { return "", ErrUnavailable }
func (unavailableBackend) Delete(string) error        { return ErrUnavailable }
func (unavailableBackend) List() ([]string, error)    { return nil, ErrUnavailable }
