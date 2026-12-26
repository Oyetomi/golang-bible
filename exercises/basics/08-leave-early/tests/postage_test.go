package postage

import "testing"

func TestPostage(t *testing.T) {
	cases := []struct {
		name  string
		grams int
		want  int
		ok    bool
	}{
		{"a parcel needs some weight", 0, 0, false},
		{"a negative weight is refused", -5, 0, false},
		{"up to a kilogram costs 400", 1000, 400, true},
		{"one gram more starts another kilogram", 1001, 550, true},
		{"started kilograms are counted, not whole ones", 2500, 700, true},
		{"a full extra kilogram is not counted twice", 2000, 550, true},
		{"the heaviest parcel is still sent", 20000, 3250, true},
		{"anything heavier is refused", 20001, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := Postage(c.grams)
			if got != c.want || ok != c.ok {
				t.Errorf("Postage(%d) = %d, %v; want %d, %v", c.grams, got, ok, c.want, c.ok)
			}
		})
	}
}
