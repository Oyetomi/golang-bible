package disputes

// ErrNotAllowed means that we know who is asking, and that they may not do this.
var ErrNotAllowed = &Error{Kind: KindForbidden, Code: "not_allowed", Text: "only Meridian's staff can do this"}

// A Caller is who is asking. The empty Caller finds nothing.
type Caller struct {
	MerchantID MerchantID // a merchant sees its own disputes
	Staff      bool       // Meridian's own people see all of them
}

// MaySee reports whether the caller may know that d exists.
func (c Caller) MaySee(d Dispute) bool {
	return c.Staff || c.MerchantID != "" && c.MerchantID == d.merchantID
}
