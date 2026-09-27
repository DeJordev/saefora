package readiness

// failure exposes a safe category while retaining its cause for trusted callers.
type failure struct {
	category error
	cause    error
}

func (err failure) Error() string { return err.category.Error() }

func (err failure) Unwrap() error { return err.cause }

func (err failure) Is(target error) bool { return target == err.category }
