// Package directmanipulation binds the Windows Direct Manipulation COM API.
package directmanipulation

import "github.com/golang-gui/goui/platform/windows/sdk/com"

var (
	CLSID_DirectManipulationManager                = com.DefineGuid(0x54e211b6, 0x3650, 0x4f75, 0x83, 0x34, 0xfa, 0x35, 0x95, 0x98, 0xe1, 0xc5)
	IID_IDirectManipulationManager                 = com.DefineGuid(0xfbf5d3b4, 0x70c7, 0x4163, 0x93, 0x22, 0x5a, 0x6f, 0x66, 0x0d, 0x6f, 0xbc)
	IID_IDirectManipulationViewport                = com.DefineGuid(0x28b85a3d, 0x60a0, 0x48bd, 0x9b, 0xa1, 0x5c, 0xe8, 0xd9, 0xea, 0x3a, 0x6d)
	IID_IDirectManipulationContent                 = com.DefineGuid(0xb89962cb, 0x3d89, 0x442b, 0xbb, 0x58, 0x50, 0x98, 0xfa, 0x0f, 0x9f, 0x16)
	IID_IDirectManipulationUpdateManager           = com.DefineGuid(0xb0ae62fd, 0xbe34, 0x46e7, 0x9c, 0xaa, 0xd3, 0x61, 0xfa, 0xcb, 0xb9, 0xcc)
	IID_IDirectManipulationViewportEventHandler    = com.DefineGuid(0x952121da, 0xd69f, 0x45f9, 0xb0, 0xf9, 0xf2, 0x39, 0x44, 0x32, 0x1a, 0x6d)
	IID_IDirectManipulationInteractionEventHandler = com.DefineGuid(0xe43f45b8, 0x42b4, 0x403e, 0xb1, 0xf2, 0x27, 0x3b, 0x8f, 0x51, 0x08, 0x30)
)

type Status uint32

const (
	DIRECTMANIPULATION_BUILDING Status = iota
	DIRECTMANIPULATION_ENABLED
	DIRECTMANIPULATION_DISABLED
	DIRECTMANIPULATION_RUNNING
	DIRECTMANIPULATION_INERTIA
	DIRECTMANIPULATION_READY
	DIRECTMANIPULATION_SUSPENDED
)

type Configuration uint32

const (
	DIRECTMANIPULATION_CONFIGURATION_INTERACTION         Configuration = 0x1
	DIRECTMANIPULATION_CONFIGURATION_TRANSLATION_X       Configuration = 0x2
	DIRECTMANIPULATION_CONFIGURATION_TRANSLATION_Y       Configuration = 0x4
	DIRECTMANIPULATION_CONFIGURATION_SCALING             Configuration = 0x10
	DIRECTMANIPULATION_CONFIGURATION_TRANSLATION_INERTIA Configuration = 0x20
	DIRECTMANIPULATION_CONFIGURATION_RAILS_X             Configuration = 0x100
	DIRECTMANIPULATION_CONFIGURATION_RAILS_Y             Configuration = 0x200
)

type ViewportOptions uint32

const DIRECTMANIPULATION_VIEWPORT_OPTIONS_MANUALUPDATE ViewportOptions = 0x2

type InteractionType uint32

const (
	DIRECTMANIPULATION_INTERACTION_BEGIN InteractionType = 0
	DIRECTMANIPULATION_INTERACTION_END   InteractionType = 100
)
