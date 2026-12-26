package transfer

// Vault can lock and unlock accounts, and move money between them.
type Vault interface {
	Lock(account string) error
	Unlock(account string)
	Move(from, to string) error
}

// Transfer moves money while holding both locks.
func Transfer(v Vault, from, to string) error {
	if err := v.Lock(from); err != nil {
		return err
	}
	defer v.Unlock(from)
	if err := v.Lock(to); err != nil {
		return err
	}
	defer v.Unlock(to)
	return v.Move(from, to)
}
