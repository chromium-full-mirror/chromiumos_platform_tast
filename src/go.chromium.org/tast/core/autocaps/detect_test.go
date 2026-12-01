// Copyright 2026 The ChromiumOS Authors
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package autocaps

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"go.chromium.org/tast/core/testutil"
)

func TestLoadSysInfoFrom(t *testing.T) {
	for _, tc := range []struct {
		name           string
		cpuInfo        string
		missingCPUInfo bool
		pciFiles       map[string]string // relPath under pciDir -> contents
		pciEmptyDirs   []string          // subdirs under pciDir with no vendor/device files
		cameras        map[string]string // relPath under crosConfigDir -> contents
		want           *SysInfo
		wantErr        bool
	}{
		{
			name: "intel_kepler_and_cameras",
			cpuInfo: "processor\t: 0\n" +
				"vendor_id\t: GenuineIntel\n" +
				"model name\t: Intel(R) Celeron(R) 2955U @ 1.40GHz\n",
			pciFiles: map[string]string{
				"0000:00:00.0/vendor": "0x8086\n",
				"0000:00:00.0/device": "0x1234\n",
				"0000:01:00.0/vendor": "0x1ae0\n",
				"0000:01:00.0/device": "0x001a\n",
			},
			cameras: map[string]string{
				"camera/devices/0/interface":  "usb",
				"camera/devices/1/detachable": "true",
				"camera/devices/1/interface":  "mipi",
				"camera/devices/2/interface":  "mipi",
			},
			want: &SysInfo{
				CPUModel:      "Intel(R) Celeron(R) 2955U @ 1.40GHz",
				HasKepler:     true,
				HasUsbCamera:  true,
				HasMipiCamera: true,
			},
		},
		{
			name:    "pci_uppercase_kepler_match",
			cpuInfo: "processor\t: 0\n",
			pciFiles: map[string]string{
				"0000:01:00.0/vendor": "0x1AE0\n",
				"0000:01:00.0/device": "0x001A\n",
			},
			want: &SysInfo{HasKepler: true},
		},
		{
			name:    "pci_no_kepler_match",
			cpuInfo: "processor\t: 0\n",
			pciFiles: map[string]string{
				"0000:00:00.0/vendor": "0x8086\n",
				"0000:00:00.0/device": "0x1234\n",
				"0000:01:00.0/vendor": "0x1ae0\n",
				"0000:01:00.0/device": "0x9999\n",
				"0000:02:00.0/vendor": "0x1ae0\n", // missing device file
			},
			pciEmptyDirs: []string{"0000:03:00.0"}, // missing both vendor and device
			want:         &SysInfo{HasKepler: false},
		},
		{
			name: "arm_no_pci_detachable_ignored",
			cpuInfo: "processor\t: 0\n" +
				"BogoMIPS\t: 26.00\n" +
				"CPU architecture: 8\n",
			cameras: map[string]string{
				"camera/devices/0/detachable": "true",
				"camera/devices/0/interface":  "usb",
			},
			want: &SysInfo{},
		},
		{
			name:    "unknown_camera_interface",
			cpuInfo: "processor\t: 0\n",
			cameras: map[string]string{
				"camera/devices/0/interface": "firewire",
			},
			wantErr: true,
		},
		{
			name:           "missing_cpuinfo",
			missingCPUInfo: true,
			wantErr:        true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			td := t.TempDir()
			cpuInfoPath := filepath.Join(td, "cpuinfo")
			if !tc.missingCPUInfo {
				if err := os.WriteFile(cpuInfoPath, []byte(tc.cpuInfo), 0644); err != nil {
					t.Fatal(err)
				}
			}

			pciDir := filepath.Join(td, "pci")
			if len(tc.pciFiles) > 0 {
				if err := testutil.WriteFiles(pciDir, tc.pciFiles); err != nil {
					t.Fatal(err)
				}
			}
			for _, sub := range tc.pciEmptyDirs {
				if err := os.MkdirAll(filepath.Join(pciDir, sub), 0755); err != nil {
					t.Fatal(err)
				}
			}

			crosConfigDir := filepath.Join(td, "cros_config")
			if len(tc.cameras) > 0 {
				if err := testutil.WriteFiles(crosConfigDir, tc.cameras); err != nil {
					t.Fatal(err)
				}
			}

			got, err := loadSysInfoFrom(cpuInfoPath, pciDir, crosConfigDir)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("loadSysInfoFrom() succeeded (%+v); want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("loadSysInfoFrom() failed: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("loadSysInfoFrom() diff (-want +got):\n%s", diff)
			}
		})
	}
}
