package dispatch

type stageError struct {
	reason string
	err    error
}

func (e *stageError) Error() string  { return e.reason + ": " + e.err.Error() }
func (e *stageError) Reason() string { return e.reason }
func (e *stageError) Unwrap() error  { return e.err }
