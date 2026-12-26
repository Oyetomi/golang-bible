package notify

import "errors"

// EmailClient talks to a real mail server.
type EmailClient struct{ Server string }

func (c *EmailClient) Send(to, text string) error {
	return errors.New("no mail server in this exercise")
}

// Sender is all SendAll needs to know about a way of reaching customers.
type Sender interface {
	Send(to, text string) error
}

// SendAll sends text to every customer and returns how many were sent.
func SendAll(s Sender, customers []string, text string) int {
	sent := 0
	for _, to := range customers {
		if err := s.Send(to, text); err == nil {
			sent++
		}
	}
	return sent
}
