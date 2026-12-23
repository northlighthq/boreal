package backdrop

import "errors"

const (
	None    = "none"
	Mica    = "mica"
	Acrylic = "acrylic"
)

var ErrUnsupported = errors.New("backdrop: this system can't blur behind the window")

var Kinds = []string{None, Mica, Acrylic}
