//go:build !linux

package desktop

import "github.com/egoist/mygo"

// SetupRendering keeps MyGo's renderer choice; other systems ignore it.
func SetupRendering() { mygo.App.SetDMABUFRenderer(mygo.DMABUFRendererAuto) }
