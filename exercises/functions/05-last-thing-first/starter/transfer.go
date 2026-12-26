package transfer

// Vault can lock and unlock accounts, and move money between them.
type Vault interface {
	Lock(account string) error
	Unlock(account string)
	Move(from, to string) error
}

// Transfer moves money while holding both locks.
func Transfer(v Vault, from, to string) error {
	// TODO: release the locks on every path, in the opposite order.
	if err := v.Lock(from); err != nil {
		return err
	}
	if err := v.Lock(to); err != nil {
		return err
	}
	if err := v.Move(from, to); err != nil {
		return err
	}
	v.Unlock(from)
	v.Unlock(to)
	return nil
}
