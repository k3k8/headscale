package util

import (
	"strings"

	"tailscale.com/tailcfg"
	"tailscale.com/util/dnsname"
)

// appleModelNames maps Apple internal device model identifiers to
// DNS-safe friendly hostnames.
//
// Apple model identifiers use the format ProductFamily + generation + comma +
// variant (e.g. "iPhone16,1"). This table maps them to lowercase hyphenated
// names suitable as DNS hostnames.
//
// Sources:
//   - https://theapplewiki.com/wiki/Models
//   - https://everymac.com/systems/apple/iphone/index-iphone-specs.html
//   - https://appledb.dev
var appleModelNames = map[string]string{
	// iPhone
	"iPhone1,1":  "iphone",
	"iPhone1,2":  "iphone-3g",
	"iPhone2,1":  "iphone-3gs",
	"iPhone3,1":  "iphone-4",
	"iPhone3,2":  "iphone-4",
	"iPhone3,3":  "iphone-4",
	"iPhone4,1":  "iphone-4s",
	"iPhone4,2":  "iphone-4s",
	"iPhone4,3":  "iphone-4s",
	"iPhone5,1":  "iphone-5",
	"iPhone5,2":  "iphone-5",
	"iPhone5,3":  "iphone-5c",
	"iPhone5,4":  "iphone-5c",
	"iPhone6,1":  "iphone-5s",
	"iPhone6,2":  "iphone-5s",
	"iPhone7,2":  "iphone-6",
	"iPhone7,1":  "iphone-6-plus",
	"iPhone8,1":  "iphone-6s",
	"iPhone8,2":  "iphone-6s-plus",
	"iPhone8,4":  "iphone-se",
	"iPhone9,1":  "iphone-7",
	"iPhone9,3":  "iphone-7",
	"iPhone9,2":  "iphone-7-plus",
	"iPhone9,4":  "iphone-7-plus",
	"iPhone10,1": "iphone-8",
	"iPhone10,4": "iphone-8",
	"iPhone10,2": "iphone-8-plus",
	"iPhone10,5": "iphone-8-plus",
	"iPhone10,3": "iphone-x",
	"iPhone10,6": "iphone-x",
	"iPhone11,2": "iphone-xs",
	"iPhone11,4": "iphone-xs-max",
	"iPhone11,6": "iphone-xs-max",
	"iPhone11,8": "iphone-xr",
	"iPhone12,1": "iphone-11",
	"iPhone12,3": "iphone-11-pro",
	"iPhone12,5": "iphone-11-pro-max",
	"iPhone12,8": "iphone-se-2",
	"iPhone13,1": "iphone-12-mini",
	"iPhone13,2": "iphone-12",
	"iPhone13,3": "iphone-12-pro",
	"iPhone13,4": "iphone-12-pro-max",
	"iPhone14,4": "iphone-13-mini",
	"iPhone14,5": "iphone-13",
	"iPhone14,2": "iphone-13-pro",
	"iPhone14,3": "iphone-13-pro-max",
	"iPhone14,6": "iphone-se-3",
	"iPhone14,7": "iphone-14",
	"iPhone14,8": "iphone-14-plus",
	"iPhone15,2": "iphone-14-pro",
	"iPhone15,3": "iphone-14-pro-max",
	"iPhone15,4": "iphone-15",
	"iPhone15,5": "iphone-15-plus",
	"iPhone16,1": "iphone-15-pro",
	"iPhone16,2": "iphone-15-pro-max",
	"iPhone17,3": "iphone-16",
	"iPhone17,4": "iphone-16-plus",
	"iPhone17,1": "iphone-16-pro",
	"iPhone17,2": "iphone-16-pro-max",
	"iPhone17,5": "iphone-16e",
	"iPhone18,1": "iphone-17-pro",
	"iPhone18,2": "iphone-17-pro-max",
	"iPhone18,3": "iphone-17",
	"iPhone18,4": "iphone-air",
	"iPhone18,5": "iphone-17e",
	"iPhone19,2": "iphone-18-pro",
	"iPhone19,3": "iphone-18-pro-max",
	"iPhone19,7": "iphone-18-pro-max",
	"iPhone19,4": "iphone-duo",

	// iPad
	"iPad1,1":   "ipad",
	"iPad2,1":   "ipad-2",
	"iPad2,2":   "ipad-2",
	"iPad2,3":   "ipad-2",
	"iPad2,4":   "ipad-2",
	"iPad3,1":   "ipad-3",
	"iPad3,2":   "ipad-3",
	"iPad3,3":   "ipad-3",
	"iPad3,4":   "ipad-4",
	"iPad3,5":   "ipad-4",
	"iPad3,6":   "ipad-4",
	"iPad6,11":  "ipad-5",
	"iPad6,12":  "ipad-5",
	"iPad7,5":   "ipad-6",
	"iPad7,6":   "ipad-6",
	"iPad7,11":  "ipad-7",
	"iPad7,12":  "ipad-7",
	"iPad11,6":  "ipad-8",
	"iPad11,7":  "ipad-8",
	"iPad12,1":  "ipad-9",
	"iPad12,2":  "ipad-9",
	"iPad13,18": "ipad-10",
	"iPad13,19": "ipad-10",
	"iPad15,7":  "ipad-a16",
	"iPad15,8":  "ipad-a16",
	"iPad4,1":   "ipad-air",
	"iPad4,2":   "ipad-air",
	"iPad4,3":   "ipad-air",
	"iPad5,3":   "ipad-air-2",
	"iPad5,4":   "ipad-air-2",
	"iPad11,3":  "ipad-air-3",
	"iPad11,4":  "ipad-air-3",
	"iPad13,1":  "ipad-air-4",
	"iPad13,2":  "ipad-air-4",
	"iPad13,16": "ipad-air-5",
	"iPad13,17": "ipad-air-5",
	"iPad14,8":  "ipad-air-11-inch-m2",
	"iPad14,9":  "ipad-air-11-inch-m2",
	"iPad15,3":  "ipad-air-11-inch-m3",
	"iPad15,4":  "ipad-air-11-inch-m3",
	"iPad16,8":  "ipad-air-11-inch-m4",
	"iPad16,9":  "ipad-air-11-inch-m4",
	"iPad14,10": "ipad-air-13-inch-m2",
	"iPad14,11": "ipad-air-13-inch-m2",
	"iPad15,5":  "ipad-air-13-inch-m3",
	"iPad15,6":  "ipad-air-13-inch-m3",
	"iPad16,10": "ipad-air-13-inch-m4",
	"iPad16,11": "ipad-air-13-inch-m4",
	"iPad2,5":   "ipad-mini",
	"iPad2,6":   "ipad-mini",
	"iPad2,7":   "ipad-mini",
	"iPad4,4":   "ipad-mini-2",
	"iPad4,5":   "ipad-mini-2",
	"iPad4,6":   "ipad-mini-2",
	"iPad4,7":   "ipad-mini-3",
	"iPad4,8":   "ipad-mini-3",
	"iPad4,9":   "ipad-mini-3",
	"iPad5,1":   "ipad-mini-4",
	"iPad5,2":   "ipad-mini-4",
	"iPad11,1":  "ipad-mini-5",
	"iPad11,2":  "ipad-mini-5",
	"iPad14,1":  "ipad-mini-6",
	"iPad14,2":  "ipad-mini-6",
	"iPad16,1":  "ipad-mini-a17-pro",
	"iPad16,2":  "ipad-mini-a17-pro",
	"iPad6,3":   "ipad-pro-9-7-inch",
	"iPad6,4":   "ipad-pro-9-7-inch",
	"iPad7,3":   "ipad-pro-10-5-inch",
	"iPad7,4":   "ipad-pro-10-5-inch",
	"iPad8,1":   "ipad-pro-11-inch",
	"iPad8,2":   "ipad-pro-11-inch",
	"iPad8,3":   "ipad-pro-11-inch",
	"iPad8,4":   "ipad-pro-11-inch",
	"iPad8,9":   "ipad-pro-11-inch-2",
	"iPad8,10":  "ipad-pro-11-inch-2",
	"iPad13,4":  "ipad-pro-11-inch-3",
	"iPad13,5":  "ipad-pro-11-inch-3",
	"iPad13,6":  "ipad-pro-11-inch-3",
	"iPad13,7":  "ipad-pro-11-inch-3",
	"iPad14,3":  "ipad-pro-11-inch-m2",
	"iPad14,4":  "ipad-pro-11-inch-m2",
	"iPad16,3":  "ipad-pro-11-inch-m4",
	"iPad16,4":  "ipad-pro-11-inch-m4",
	"iPad17,1":  "ipad-pro-11-inch-m5",
	"iPad17,2":  "ipad-pro-11-inch-m5",
	"iPad6,7":   "ipad-pro-12-9-inch",
	"iPad6,8":   "ipad-pro-12-9-inch",
	"iPad7,1":   "ipad-pro-12-9-inch-2",
	"iPad7,2":   "ipad-pro-12-9-inch-2",
	"iPad8,5":   "ipad-pro-12-9-inch-3",
	"iPad8,6":   "ipad-pro-12-9-inch-3",
	"iPad8,7":   "ipad-pro-12-9-inch-3",
	"iPad8,8":   "ipad-pro-12-9-inch-3",
	"iPad8,11":  "ipad-pro-12-9-inch-4",
	"iPad8,12":  "ipad-pro-12-9-inch-4",
	"iPad13,8":  "ipad-pro-12-9-inch-5",
	"iPad13,9":  "ipad-pro-12-9-inch-5",
	"iPad13,10": "ipad-pro-12-9-inch-5",
	"iPad13,11": "ipad-pro-12-9-inch-5",
	"iPad14,5":  "ipad-pro-12-9-inch-m2",
	"iPad14,6":  "ipad-pro-12-9-inch-m2",
	"iPad16,5":  "ipad-pro-13-inch-m4",
	"iPad16,6":  "ipad-pro-13-inch-m4",
	"iPad17,3":  "ipad-pro-13-inch-m5",
	"iPad17,4":  "ipad-pro-13-inch-m5",

	// iPod
	"iPod1,1": "ipod-touch",
	"iPod2,1": "ipod-touch-2",
	"iPod3,1": "ipod-touch-3",
	"iPod4,1": "ipod-touch-4",
	"iPod5,1": "ipod-touch-5",
	"iPod7,1": "ipod-touch-6",
	"iPod9,1": "ipod-touch-7",

	// Apple TV
	"AppleTV1,1":  "apple-tv-1",
	"AppleTV2,1":  "apple-tv-2",
	"AppleTV3,1":  "apple-tv-3",
	"AppleTV3,2":  "apple-tv-3",
	"AppleTV5,3":  "apple-tv-4",
	"AppleTV6,2":  "apple-tv-4k",
	"AppleTV11,1": "apple-tv-4k-2",
	"AppleTV14,1": "apple-tv-4k-3",

	// Apple Watch
	"Watch1,1":  "apple-watch",
	"Watch1,2":  "apple-watch",
	"Watch2,6":  "apple-watch-series-1",
	"Watch2,7":  "apple-watch-series-1",
	"Watch2,3":  "apple-watch-series-2",
	"Watch2,4":  "apple-watch-series-2",
	"Watch3,1":  "apple-watch-series-3",
	"Watch3,2":  "apple-watch-series-3",
	"Watch3,3":  "apple-watch-series-3",
	"Watch3,4":  "apple-watch-series-3",
	"Watch4,1":  "apple-watch-series-4",
	"Watch4,2":  "apple-watch-series-4",
	"Watch4,3":  "apple-watch-series-4",
	"Watch4,4":  "apple-watch-series-4",
	"Watch5,1":  "apple-watch-series-5",
	"Watch5,2":  "apple-watch-series-5",
	"Watch5,3":  "apple-watch-series-5",
	"Watch5,4":  "apple-watch-series-5",
	"Watch5,9":  "apple-watch-se",
	"Watch5,10": "apple-watch-se",
	"Watch5,11": "apple-watch-se",
	"Watch5,12": "apple-watch-se",
	"Watch6,1":  "apple-watch-series-6",
	"Watch6,2":  "apple-watch-series-6",
	"Watch6,3":  "apple-watch-series-6",
	"Watch6,4":  "apple-watch-series-6",
	"Watch6,6":  "apple-watch-series-7",
	"Watch6,7":  "apple-watch-series-7",
	"Watch6,8":  "apple-watch-series-7",
	"Watch6,9":  "apple-watch-series-7",
	"Watch6,10": "apple-watch-se-2",
	"Watch6,11": "apple-watch-se-2",
	"Watch6,12": "apple-watch-se-2",
	"Watch6,13": "apple-watch-se-2",
	"Watch6,14": "apple-watch-series-8",
	"Watch6,15": "apple-watch-series-8",
	"Watch6,16": "apple-watch-series-8",
	"Watch6,17": "apple-watch-series-8",
	"Watch6,18": "apple-watch-ultra",
	"Watch7,1":  "apple-watch-series-9",
	"Watch7,2":  "apple-watch-series-9",
	"Watch7,3":  "apple-watch-series-9",
	"Watch7,4":  "apple-watch-series-9",
	"Watch7,5":  "apple-watch-ultra-2",
	"Watch7,8":  "apple-watch-series-10",
	"Watch7,9":  "apple-watch-series-10",
	"Watch7,10": "apple-watch-series-10",
	"Watch7,11": "apple-watch-series-10",
	"Watch7,12": "apple-watch-ultra-3",
	"Watch7,17": "apple-watch-series-11",
	"Watch7,18": "apple-watch-series-11",
	"Watch7,19": "apple-watch-series-11",
	"Watch7,20": "apple-watch-series-11",
	"Watch7,13": "apple-watch-se-3",
	"Watch7,14": "apple-watch-se-3",
	"Watch7,15": "apple-watch-se-3",
	"Watch7,16": "apple-watch-se-3",
	"Watch8,1":  "apple-watch-ultra-4",
	"Watch8,2":  "apple-watch-series-12",
	"Watch8,3":  "apple-watch-series-12",
	"Watch8,4":  "apple-watch-series-12",
	"Watch8,5":  "apple-watch-series-12",

	// HomePod
	"AudioAccessory1,1": "homepod",
	"AudioAccessory1,2": "homepod",
	"AudioAccessory5,1": "homepod-mini",

	// Simulator
	"i386":   "simulator",
	"x86_64": "simulator",
}

// lookupAppleDeviceModel returns the DNS-safe hostname for a known Apple
// model identifier, or empty string if the identifier is not in the table.
func lookupAppleDeviceModel(model string) string {
	if name, ok := appleModelNames[model]; ok {
		return name
	}

	// Tailscale sometimes sends model names with a space, like "iPhone16,1 "
	// or other slight variations.
	model = strings.TrimSpace(model)

	return appleModelNames[model]
}

// genericHostnames are hostnames that carry no information about the
// device. iOS reports "localhost" for every device, so a tailnet with
// several iPhones ends up as localhost, localhost-1, localhost-2.
var genericHostnames = map[string]bool{
	"localhost": true,
}

// GivenNameFromHostinfo derives the auto-assigned GivenName for a node.
//
// It is [dnsname.SanitizeHostname] of hostname, except that a generic
// hostname carrying no device information is replaced by the device
// model when the client sent one: iOS reports "localhost" for every
// device but does populate Hostinfo.DeviceModel, so "localhost" plus
// "iPhone16,1" becomes "iphone-15-pro". Without this a tailnet with
// several iPhones is localhost, localhost-1, localhost-2.
//
// Unknown model identifiers fall back to sanitising the identifier
// itself ("iPhone99,9" becomes "iphone999"), which is still more useful
// than a numbered "localhost". hi may be nil, in which case this is
// exactly [dnsname.SanitizeHostname].
func GivenNameFromHostinfo(hostname string, hi *tailcfg.Hostinfo) string {
	if hi == nil || hi.DeviceModel == "" {
		return dnsname.SanitizeHostname(hostname)
	}

	if !genericHostnames[strings.ToLower(strings.TrimSpace(hostname))] {
		return dnsname.SanitizeHostname(hostname)
	}

	if name := lookupAppleDeviceModel(hi.DeviceModel); name != "" {
		return name
	}

	if name := dnsname.SanitizeHostname(hi.DeviceModel); name != "" {
		return name
	}

	return dnsname.SanitizeHostname(hostname)
}
