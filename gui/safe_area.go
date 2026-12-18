package gui

import (
	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/platform"
)

// Sample each source once per layout. A missing observation imposes no
// constraint and must not suppress the other one. Never borrow an owner's
// coordinates for a Popup with its own Root.
func (b *rootBase) refreshSafeArea() {
	b.safeAreaValid = false
	b.panelVisible, b.panelOcclusion = false, nil
	native, width, height := b.surface, b.width, b.height
	current := func() bool {
		return !b.frameDestroyed && b.surface == native && b.width == width && b.height == height
	}
	if b.frameDestroyed {
		return
	}
	area := geometry.Rect(0, 0, width, height)
	valid := false
	if provider, ok := native.(platform.WindowSafeArea); ok {
		safe, err := provider.SafeArea()
		if !current() {
			return
		}
		if err == nil && safe.X >= 0 && safe.Y >= 0 && safe.Width >= 0 && safe.Height >= 0 &&
			safe.Width <= width-safe.X && safe.Height <= height-safe.Y {
			area, valid = safe, true
		}
	}
	if provider, ok := native.(platform.WindowInputPanel); ok {
		state, err := provider.InputPanelState()
		if !current() {
			return
		}
		if err == nil && state.Visibility != InputPanelHidden {
			b.panelVisible = state.Visibility == InputPanelVisible
			i := state.Insets
			if i != (geometry.Insets{}) && i.Left >= 0 && i.Top >= 0 && i.Right >= 0 && i.Bottom >= 0 &&
				i.Left+i.Right <= width && i.Top+i.Bottom <= height {
				// Both observations refer to the same client edges. Intersect
				// the available areas, retaining the origin even at zero size.
				x, y := max(area.X, i.Left), max(area.Y, i.Top)
				right := min(area.X+area.Width, width-i.Right)
				bottom := min(area.Y+area.Height, height-i.Bottom)
				area = geometry.Rect(x, y, max(0, right-x), max(0, bottom-y))
				valid = true
			}
			// ContentBox already accounts for edge bands. Treating them as
			// floating obstacles would scroll nested documents unnecessarily.
			for _, r := range state.OccludedRects {
				if clipped := area.Intersect(r); clipped.Width > 0 && clipped.Height > 0 {
					b.panelOcclusion = append(b.panelOcclusion, clipped)
				}
			}
		}
	}
	b.safeArea, b.safeAreaValid = area, valid
}
