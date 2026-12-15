package icons

const (
	Apple              = ""
	Clock              = ""
	Calendar           = ""
	Chat               = "󱅱"
	Terminal           = ""
	Code               = ""
	Chrome             = ""
	Finder             = ""
	Email              = "󰇰"
	Tools              = ""
	Help               = ""
	CPU                = "􀫥"
	ThermoMedium       = "􀇬"
	Documents          = "󰧮"
	Trash              = ""
	Battery100         = "􀛨"
	Battery75          = "􀺸"
	Battery50          = "􀺶"
	Battery25          = "􀛩"
	Battery0           = "􀛪"
	BatteryCharging    = "􀢋"
	WiFi               = "􀙇"
	WiFiDisconnected   = "􀙈"
	Bluetooth          = "󰂯"
	BluetoothConnected = "󰂱"
	BluetoothOff       = "󰂲"
	Headphones         = "󰋋"
	VolumeHigh         = "󰕾"
	VolumeMedium       = "󰖀"
	VolumeLow          = "󰕿"
	VolumeMuted        = "󰝟"
	VolumeOff          = "󰖁"
	Previous           = ""
	Next               = ""
	Refresh            = ""
	Close              = ""
	Back               = ""
)

//nolint:gochecknoglobals // ok
var Workspace = map[string]string{
	"1": Chat,
	"2": Code,
	"3": Terminal,
	"4": Chrome,
	"5": Finder,
	"6": Email,
	"7": Tools,
	"8": Documents,
	"9": Trash,
}
