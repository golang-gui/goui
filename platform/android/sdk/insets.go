package sdk

// Insets copies android.graphics.Insets or the legacy per-edge accessors.
// Values retain the native pixel units; no GUI placement policy is applied.
type Insets struct{ Left, Top, Right, Bottom int32 }

// Rect contains android.graphics.Rect edge coordinates in physical pixels.
type Rect struct{ Left, Top, Right, Bottom int32 }
