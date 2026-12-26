package plugin

// Run calls a plugin. A panic inside it comes back as an error.
func Run(p func() error) (err error) {
	// TODO: defer a function that recovers and sets err.
	return p()
}
