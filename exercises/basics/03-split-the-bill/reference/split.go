package split

// Split divides a bill in cents. each is what everyone pays, and left is what
// can't be divided equally.
func Split(totalCents, people int) (each, left int) {
	return totalCents / people, totalCents % people
}
