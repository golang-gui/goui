package android

const (
	LooperPollCallback          int32 = -2
	LooperEventInput            int32 = 1
	WindowFormatRGBX8888        int32 = 2
	ConfigurationDensityDefault int32 = 160
	ConfigurationDensityAny     int32 = 0xfffe
	ConfigurationDensityNone    int32 = 0xffff
)

const (
	InputEventTypeMotion          int32 = 2
	InputSourceTouchscreen        int32 = 0x1002
	MotionActionMask              int32 = 0xff
	MotionActionPointerIndexMask  int32 = 0xff00
	MotionActionPointerIndexShift       = 8
	MotionActionDown              int32 = 0
	MotionActionUp                int32 = 1
	MotionActionMove              int32 = 2
	MotionActionCancel            int32 = 3
	MotionActionPointerDown       int32 = 5
	MotionActionPointerUp         int32 = 6
	MotionFlagCanceled            int32 = 0x20 // API 33+: canceled individual contact.
	MotionToolFinger              int32 = 1
	MetaShiftOn                   int32 = 1
	MetaAltOn                     int32 = 2
	MetaCtrlOn                    int32 = 0x1000
	MetaMetaOn                    int32 = 0x10000
)
