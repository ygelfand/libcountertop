package apps

import "testing"

func TestTheIconsAreInTheFont(t *testing.T) {
	if got := len(iconsOffered()); got != len(offerable) {
		t.Errorf("the font draws %d of the %d offered icons", got, len(offerable))
	}
}
