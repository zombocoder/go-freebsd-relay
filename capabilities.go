package relay

// DefaultABIProfile identifies the relayd release and architecture whose
// control-socket structures this build of the library decodes.
const DefaultABIProfile = "freebsd-relayd-7.4.2024.01.15-p3/amd64"

// Capabilities lists the operations implemented for the selected ABI
// profile. They describe this library, not a verified property of the
// connected daemon: relayd has no protocol version negotiation.
type Capabilities struct {
	// ABIProfile is the compiled-in profile, DefaultABIProfile.
	ABIProfile string
	// Summary reports whether Summary and the derived listings work.
	Summary bool
	// HostManagement reports whether EnableHost/DisableHost work.
	HostManagement bool
	// TableManagement reports whether EnableTable/DisableTable work.
	TableManagement bool
	// RedirectControl reports whether EnableRedirect/DisableRedirect work.
	RedirectControl bool
	// Sessions reports whether Sessions/WalkSessions work.
	Sessions bool
	// Statistics reports whether Statistics works.
	Statistics bool
	// Monitoring reports whether event monitoring is implemented.
	Monitoring bool
	// Reload reports whether Reload and Load work.
	Reload bool
	// LoggingControl reports whether SetLogVerbose works.
	LoggingControl bool
	// Polling reports whether Poll works.
	Polling bool
}

func supportedCapabilities() Capabilities {
	return Capabilities{
		ABIProfile:      DefaultABIProfile,
		Summary:         true,
		HostManagement:  true,
		TableManagement: true,
		RedirectControl: true,
		Sessions:        true,
		Statistics:      true,
		Monitoring:      false,
		Reload:          true,
		LoggingControl:  true,
		Polling:         true,
	}
}
