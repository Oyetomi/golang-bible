package plugin

import "fmt"

// Run calls a plugin. A panic inside it comes back as an error.
func Run(p func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("plugin panicked: %v", r)
		}
	}()
	return p()
}
