// Package all is the provider manifest: one blank import per provider.
package all

import (
	_ "skinapi/internal/provider/blessingskin"
	_ "skinapi/internal/provider/drasl"
	_ "skinapi/internal/provider/elyby"
	_ "skinapi/internal/provider/extrasites"
	_ "skinapi/internal/provider/littleskin"
	_ "skinapi/internal/provider/mojang"
	_ "skinapi/internal/provider/skmedix"
	_ "skinapi/internal/provider/tlauncher"
)
