// Package all is the skin type manifest: one blank import per skin type package.
package all

import (
	_ "skinapi/internal/skintype/flat"
	_ "skinapi/internal/skintype/iso"
	_ "skinapi/internal/skintype/raw"
	_ "skinapi/internal/skintype/styled"
	_ "skinapi/internal/skintype/viewer"
)
