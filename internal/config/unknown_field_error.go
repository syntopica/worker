package config

// UnknownFieldError is a key config.json holds that the engine does not know.
// Its value is the quoted name, which is safe to print: it comes from the
// instance's own configuration, never from a job.
type UnknownFieldError string

func (e UnknownFieldError) Error() string { return "config.json has an unknown field " + string(e) }
