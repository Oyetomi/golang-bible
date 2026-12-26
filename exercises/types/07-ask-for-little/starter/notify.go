package notify

import "errors"

// EmailClient talks to a real mail server.
type EmailClient struct{ Server string }

func (c *EmailClient) Send(to, text string) error {
	return errors.New("no mail server in this exercise")
}

// TODO: declare a small interface, and use it below in place of any.
type Sender any

// SendAll sends text to every customer and returns how many were sent.
func SendAll(s Sender, customers []string, text string) int {
	sent := 0
	if client, ok := s.(*EmailClient); ok {
		for _, to := range customers {
			client.Send(to, text)
			sent++
		}
	}
	return sent
}
