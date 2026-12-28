package config

// InvalidError says why config.json was refused. Problem is safe to print: it
// holds names from the instance's own configuration and no path or file
// content, which the cause may quote.
type InvalidError struct {
	Problem string
	cause   error
}

func (e *InvalidError) Error() string { return e.cause.Error() }

func (e *InvalidError) Unwrap() error { return e.cause }
