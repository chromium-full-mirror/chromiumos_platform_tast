// Copyright 2018 The ChromiumOS Authors
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package autocaps

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var cpuModelRegexp = regexp.MustCompile(`^model name\s*:\s*(.+)`)

const (
	// PCI vendor and device IDs for Kepler.
	keplerVendorID = "0x1ae0"
	keplerDeviceID = "0x001a"

	procCPUInfoPath  = "/proc/cpuinfo"
	pciDevicesDir    = "/sys/bus/pci/devices"
	crosConfigFSRoot = "/run/chromeos-config/v1"
)

// SysInfo contains information about the system.
type SysInfo struct {
	// CPUModel contains the value from the "model name" line in /proc/cpuinfo (empty on architectures that omit it).
	CPUModel string
	// HasKepler is true if a Kepler PCI device (keplerVendorID:keplerDeviceID) is present under /sys/bus/pci/devices.
	HasKepler bool
	// HasUsbCamera is true iff there's built-in USB camera.
	HasUsbCamera bool
	// HasMipiCamera is true iff there's built-in MIPI camera.
	HasMipiCamera bool
}

// loadSysInfo returns a SysInfo struct describing the system where this code is running.
func loadSysInfo() (*SysInfo, error) {
	return loadSysInfoFrom(procCPUInfoPath, pciDevicesDir, crosConfigFSRoot)
}

func loadSysInfoFrom(cpuInfoPath, pciDir, crosConfigDir string) (*SysInfo, error) {
	info := SysInfo{}

	// Read /proc/cpuinfo instead of spawning lscpu; cpuModelMap only matches
	// Intel x86 models, which expose "model name" directly in /proc/cpuinfo.
	out, err := os.ReadFile(cpuInfoPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s failed: %v", cpuInfoPath, err)
	}
	for _, ln := range strings.Split(string(out), "\n") {
		if ms := cpuModelRegexp.FindStringSubmatch(ln); ms != nil {
			info.CPUModel = strings.TrimSpace(ms[1])
			break
		}
	}

	info.HasKepler = hasPCIDevice(pciDir, keplerVendorID, keplerDeviceID)

	// Query camera configuration directly from cros_configfs (/run/chromeos-config/v1).
	// For each built-in camera, /camera/devices/*/interface is either "usb" or "mipi".
	for i := 0; ; i++ {
		devDir := filepath.Join(crosConfigDir, "camera", "devices", strconv.Itoa(i))
		// Detachable camera is treated as external, so ignore it in testing.
		// If missing, either there is no camera or the camera is built-in.
		if isDetachable, err := os.ReadFile(filepath.Join(devDir, "detachable")); err == nil && string(isDetachable) == "true" {
			continue
		}
		ifaceBytes, err := os.ReadFile(filepath.Join(devDir, "interface"))
		if err != nil {
			break
		}
		switch iface := string(ifaceBytes); iface {
		case "usb":
			info.HasUsbCamera = true
		case "mipi":
			info.HasMipiCamera = true
		default:
			return nil, fmt.Errorf("unknown camera interface %v", iface)
		}
	}

	return &info, nil
}

// hasPCIDevice reports whether any PCI device under pciDir matches vendorID and deviceID.
func hasPCIDevice(pciDir, vendorID, deviceID string) bool {
	entries, err := os.ReadDir(pciDir)
	if err != nil {
		// Devices without a PCI bus do not have /sys/bus/pci/devices: https://crbug.com/888883
		return false
	}
	for _, e := range entries {
		devDir := filepath.Join(pciDir, e.Name())
		v, err := os.ReadFile(filepath.Join(devDir, "vendor"))
		if err != nil || !strings.EqualFold(strings.TrimSpace(string(v)), vendorID) {
			continue
		}
		d, err := os.ReadFile(filepath.Join(devDir, "device"))
		if err != nil || !strings.EqualFold(strings.TrimSpace(string(d)), deviceID) {
			continue
		}
		return true
	}
	return false
}

// cpuModelMap maps from SysInfo.CPUModel values to the corresponding detector match values.
// This comes from client/cros/video/detectors/intel_cpu.py in the Autotest repo.
var cpuModelMap = map[string]string{
	"Intel(R) Celeron(R) 2955U @ 1.40GHz":      "intel_celeron_2955U",
	"Intel(R) Celeron(R) 2957U @ 1.40GHz":      "intel_celeron_2957U",
	"Intel(R) Celeron(R) CPU 1007U @ 1.50GHz":  "intel_celeron_1007U",
	"Intel(R) Celeron(R) CPU 847 @ 1.10GHz":    "intel_celeron_847",
	"Intel(R) Celeron(R) CPU 867 @ 1.30GHz":    "intel_celeron_867",
	"Intel(R) Celeron(R) CPU 877 @ 1.40GHz":    "intel_celeron_877",
	"Intel(R) Celeron(R) CPU B840 @ 1.90GHz":   "intel_celeron_B840",
	"Intel(R) Core(TM) i3-4005U CPU @ 1.70GHz": "intel_i3_4005U",
	"Intel(R) Core(TM) i3-4010U CPU @ 1.70GHz": "intel_i3_4010U",
	"Intel(R) Core(TM) i3-4030U CPU @ 1.90GHz": "intel_i3_4030U",
	"Intel(R) Core(TM) i5-2450M CPU @ 2.50GHz": "intel_i5_2450M",
	"Intel(R) Core(TM) i5-2467M CPU @ 1.60GHz": "intel_i5_2467M",
	"Intel(R) Core(TM) i5-2520M CPU @ 2.50GHz": "intel_i5_2520M",
	"Intel(R) Core(TM) i5-3427U CPU @ 1.80GHz": "intel_i7_3427U",
	"Intel(R) Core(TM) i7-4600U CPU @ 2.10GHz": "intel_i7_4600U",
}

// runDetector returns the directives contained in rule.Capabilities if rule matches info.
func runDetector(rule *detectRule, info *SysInfo) (directives []string, err error) {
	var val string
	switch rule.Detector {
	case "intel_cpu":
		val = cpuModelMap[info.CPUModel]
	case "kepler":
		if info.HasKepler {
			val = "kepler"
		}
	case "mipi_camera":
		if info.HasMipiCamera {
			val = "mipi_camera"
		}
	case "usb_camera":
		if info.HasUsbCamera {
			val = "usb_camera"
		}
	default:
		return nil, fmt.Errorf("unknown detector %q", rule.Detector)
	}

	for _, m := range rule.Match {
		if m == val {
			return rule.Capabilities, nil
		}
	}
	return nil, nil
}
