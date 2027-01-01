package contracts

// The commands in this file belong to the part that writes to people.

// RemindMerchant asks for a second letter to a merchant who hasn't answered yet.
type RemindMerchant struct {
	DisputeID string `json:"dispute_id"`
	Round     int    `json:"round"`
}

// CommandName implements messaging.Command.
func (RemindMerchant) CommandName() string { return "notify.remind_merchant" }

// About names the dispute this command is for.
func (c RemindMerchant) About() string { return c.DisputeID }

// TellStaff asks for a person, because a round is stuck and no program can help it.
type TellStaff struct {
	DisputeID string `json:"dispute_id"`
	Round     int    `json:"round"`
}

// CommandName implements messaging.Command.
func (TellStaff) CommandName() string { return "notify.tell_staff" }

// About names the dispute this command is for.
func (c TellStaff) About() string { return c.DisputeID }
