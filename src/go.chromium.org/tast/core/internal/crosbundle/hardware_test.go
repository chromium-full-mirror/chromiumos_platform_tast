// Copyright 2021 The ChromiumOS Authors
// Use of this source code is governed by a BSD-style license that can be
// found in the LICENSE file.

package crosbundle

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	//lint:ignore ST1019 importing this package with a different name helps readability
	"go.chromium.org/chromiumos/config/go/api"
	configpb "go.chromium.org/chromiumos/config/go/api"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/testing/protocmp"

	"go.chromium.org/tast/core/errors"
	"go.chromium.org/tast/core/framework/protocol"
	"go.chromium.org/tast/core/testutil"
)

func TestGetDiskSize(t *testing.T) {
	testCases := []struct {
		input         []byte
		expectSuccess bool
		expectedSize  int64
	}{
		{
			// a real data from Caroline, with some partitions removed
			// lsblk from util-linux 2.32
			[]byte(`{
			"blockdevices": [
				{"name": "loop0", "maj:min": "7:0", "rm": "0", "size": "7876964352", "ro": "0", "type": "loop", "mountpoint": null,
					"children": [
						{"name": "encstateful", "maj:min": "253:1", "rm": "0", "size": "7876964352", "ro": "0", "type": "dm", "mountpoint": "/mnt/stateful_partition/encrypted"}
					]
				},
				{"name": "loop1", "maj:min": "7:1", "rm": "0", "size": "420405248", "ro": "1", "type": "loop", "mountpoint": "/opt/google/containers/android/rootfs/root"},
				{"name": "loop2", "maj:min": "7:2", "rm": "0", "size": "4096", "ro": "1", "type": "loop", "mountpoint": "/opt/google/containers/arc-sdcard/mountpoints/container-root"},
				{"name": "loop3", "maj:min": "7:3", "rm": "0", "size": "4096", "ro": "1", "type": "loop", "mountpoint": "/opt/google/containers/arc-obb-mounter/mountpoints/container-root"},
				{"name": "loop4", "maj:min": "7:4", "rm": "0", "size": "111665152", "ro": "1", "type": "loop", "mountpoint": "/usr/share/chromeos-assets/speech_synthesis/patts"},
				{"name": "loop5", "maj:min": "7:5", "rm": "0", "size": "51994624", "ro": "1", "type": "loop", "mountpoint": null},
				{"name": "loop8", "maj:min": "7:8", "rm": "0", "size": "9670656", "ro": "1", "type": "loop", "mountpoint": "/usr/share/chromeos-assets/quickoffice/_platform_specific"},
				{"name": "mmcblk0", "maj:min": "179:0", "rm": "0", "size": "31268536320", "ro": "0", "type": "disk", "mountpoint": null,
					"children": [
						{"name": "mmcblk0p1", "maj:min": "179:1", "rm": "0", "size": "26812063744", "ro": "0", "type": "part", "mountpoint": "/mnt/stateful_partition"},
						{"name": "mmcblk0p2", "maj:min": "179:2", "rm": "0", "size": "16777216", "ro": "0", "type": "part", "mountpoint": null},
						{"name": "mmcblk0p3", "maj:min": "179:3", "rm": "0", "size": "2147483648", "ro": "0", "type": "part", "mountpoint": null},
						{"name": "mmcblk0p12", "maj:min": "179:12", "rm": null, "size": "33554432", "ro": "0", "type": "part", "mountpoint": null}
					]
				},
				{"name": "mmcblk0boot0", "maj:min": "179:16", "rm": "0", "size": "4194304", "ro": "1", "type": "disk", "mountpoint": null},
				{"name": "mmcblk0boot1", "maj:min": "179:32", "rm": "0", "size": "4194304", "ro": "1", "type": "disk", "mountpoint": null},
				{"name": "mmcblk0rpmb", "maj:min": "179:48", "rm": "0", "size": "4194304", "ro": "0", "type": "disk", "mountpoint": null},
				{"name": "zram0", "maj:min": "252:0", "rm": "0", "size": "5907427328", "ro": "0", "type": "disk", "mountpoint": "[SWAP]"}
			]
		}`),
			true,
			31268536320,
		},
		{
			// a real data from Eve, with some partitions removed
			[]byte(`{
				"blockdevices": [
				{"name": "loop0", "maj:min": "7:0", "rm": "0", "size": "148315029504", "ro": "0", "type": "loop", "mountpoint": null,
					"children": [
						{"name": "encstateful", "maj:min": "254:1", "rm": "0", "size": "148315029504", "ro": "0", "type": "dm", "mountpoint": "/mnt/stateful_partition/encrypted"}
					]
				},
				{"name": "loop1", "maj:min": "7:1", "rm": "0", "size": "512675840", "ro": "1", "type": "loop", "mountpoint": "/opt/google/containers/android/rootfs/root"},
				{"name": "loop2", "maj:min": "7:2", "rm": "0", "size": "4096", "ro": "1", "type": "loop", "mountpoint": "/run/chromeos-config/private"},
				{"name": "loop3", "maj:min": "7:3", "rm": "0", "size": "4096", "ro": "1", "type": "loop", "mountpoint": "/opt/google/containers/arc-sdcard/mountpoints/container-root"},
				{"name": "loop4", "maj:min": "7:4", "rm": "0", "size": "4096", "ro": "1", "type": "loop", "mountpoint": "/opt/google/containers/arc-obb-mounter/mountpoints/container-root"},
				{"name": "loop5", "maj:min": "7:5", "rm": "0", "size": "111665152", "ro": "1", "type": "loop", "mountpoint": "/usr/share/chromeos-assets/speech_synthesis/patts"},
				{"name": "loop6", "maj:min": "7:6", "rm": "0", "size": "102952960", "ro": "1", "type": "loop", "mountpoint": null},
				{"name": "loop9", "maj:min": "7:9", "rm": "0", "size": "9670656", "ro": "1", "type": "loop", "mountpoint": "/usr/share/chromeos-assets/quickoffice/_platform_specific"},
				{"name": "zram0", "maj:min": "253:0", "rm": "0", "size": "24439869440", "ro": "0", "type": "disk", "mountpoint": "[SWAP]"},
				{"name": "nvme0n1", "maj:min": "259:0", "rm": "0", "size": "512110190592", "ro": "0", "type": "disk", "mountpoint": null,
					"children": [
						{"name": "nvme0n1p1", "maj:min": "259:1", "rm": "0", "size": "503358750720", "ro": "0", "type": "part", "mountpoint": "/mnt/stateful_partition"},
						{"name": "nvme0n1p2", "maj:min": "259:2", "rm": "0", "size": "16777216", "ro": "0", "type": "part", "mountpoint": null},
						{"name": "nvme0n1p3", "maj:min": "259:3", "rm": "0", "size": "4294967296", "ro": "0", "type": "part", "mountpoint": null},
						{"name": "nvme0n1p12", "maj:min": "259:12", "rm": "0", "size": "33554432", "ro": "0", "type": "part", "mountpoint": null}
					]
				}
				]
			}`),
			true,
			512110190592,
		},
		{
			[]byte(`{
				"blockdevices": [
					{"name": "realdisk", "rm": "0", "size": "1", "type": "disk"},
					{"name": "realdisk2", "rm": "0", "size": "2", "type": "disk"},
					{"name": "loop", "rm": null, "size": "4", "ro": "0", "type": "loop"},
					{"name": "removable", "rm": "1", "size": "8", "type": "disk"},
					{"name": "zram0", "rm": "0", "size": "16", "type": "disk"}
				]
			}`),
			true,
			2,
		},
		{
			[]byte(`{
				"blockdevices": [
					{"name": "zram0", "rm": "0", "size": "8", "type": "disk"}
				]
			}`),
			// no disk found
			false,
			0,
		},
		{
			// lsblk from util-linux 2.36.1
			// size is number, rm is boolean instead of strings.
			[]byte(`{
				"blockdevices": [
					{"name":"sda", "maj:min":"8:0", "rm":false, "size":2147483648000, "ro":false, "type":"disk", "mountpoint":null,
						"children": [
							{"name":"sda1", "maj:min":"8:1", "rm":false, "size":2000000000, "ro":false, "type":"part", "mountpoint":"/boot/efi"},
							{"name":"sda2", "maj:min":"8:2", "rm":false, "size":2000000000, "ro":false, "type":"part", "mountpoint":"/boot"},
							{"name":"sda3", "maj:min":"8:3", "rm":false, "size":2143482582528, "ro":false, "type":"part", "mountpoint":null,
								"children": [
									{"name":"myhost-root", "maj:min":"254:0", "rm":false, "size":2141477404672, "ro":false, "type":"lvm", "mountpoint":"/"},
									{"name":"myhost-swap", "maj:min":"254:1", "rm":false, "size":2000683008, "ro":false, "type":"lvm", "mountpoint":"[SWAP]"}
								]
							}
						]
					}
				]
			}`),
			true,
			2147483648000,
		},
	}
	for _, tc := range testCases {
		r, err := findDiskSize(tc.input)
		if !tc.expectSuccess {
			if err == nil {
				t.Errorf("Unexpectedly succeeded: input=%s", string(tc.input))
			}
			continue
		}
		if err != nil {
			t.Errorf("Failed to find disk size: %v; input=%s", err, string(tc.input))
			continue
		}
		if r != tc.expectedSize {
			t.Errorf("Got %d, want %d; input=%s", r, tc.expectedSize, string(tc.input))
		}
	}
}

func TestFindIntelSOC(t *testing.T) {
	lscpu := func(model, modelName string) *lscpuResult {
		return &lscpuResult{
			Entries: []lscpuEntry{
				{Field: "CPU family:", Data: "6"},
				{Field: "Model:", Data: model},
				{Field: "Model name:", Data: modelName},
			},
		}
	}
	testCases := []struct {
		input *lscpuResult
		soc   protocol.DeprecatedDeviceConfig_SOC
	}{
		{
			lscpu("142", "Intel(R) Core(TM) m3-8100Y CPU @ 1.10GHz"),
			protocol.DeprecatedDeviceConfig_SOC_AMBERLAKE_Y,
		},
		{
			lscpu("142", "Intel(R) Core(TM) m3-7Y30 Processor @ 2.60GHz"),
			protocol.DeprecatedDeviceConfig_SOC_KABYLAKE_Y,
		},
	}
	for _, tc := range testCases {
		r, err := findIntelSOC(tc.input)
		if err != nil {
			t.Errorf("Failed to find Intel SoC for %v: %s", *tc.input, err)
		}
		if r != tc.soc {
			t.Errorf("Got %s, want %s: input=%v", r, tc.soc, *tc.input)
		}
	}
}

func TestFindMemorySize(t *testing.T) {
	testCases := []struct {
		input         []byte
		expectSuccess bool
		expectedSize  int64
	}{
		{
			[]byte(`MemTotal:       987654321 kB
			MemFree:         99999999 kB
			`), true, 1011358024704,
		},
		{
			[]byte(`
			MemFree:       11111111 kB
			MemTotal:      12345678 kB
			`), true, 12641974272,
		},
		{
			[]byte(``), false, 0,
		},
	}
	for _, tc := range testCases {
		r, err := findMemorySize(tc.input)
		if !tc.expectSuccess {
			if err == nil {
				t.Errorf("Unexpectedly succeeded: input=%s", string(tc.input))
			}
			continue
		}
		if err != nil {
			t.Errorf("Failed to find memory size: %v; input=%s", err, string(tc.input))
			continue
		}
		if r != tc.expectedSize {
			t.Errorf("Got %d, want %d; input=%s", r, tc.expectedSize, string(tc.input))
		}
	}
}

func TestIsBootTimeCalibrationEnabled(t *testing.T) {
	testCases := []struct {
		input  string
		expect bool
	}{
		{
			"boot_time_calibration_enabled : true",
			true,
		},
		{
			"boot_time_calibration_enabled : false",
			false,
		},
		{
			"boot_time_calibration_enabled    : false",
			false,
		},
		{
			"boot_time_calibration_enabled :  true",
			true,
		},
		{
			"boot_time_calibration_enabled:true",
			true,
		},
		{
			"boot_time_calibration_enabled:false",
			false,
		},
	}
	for _, tc := range testCases {
		enable, err := isBootTimeCalibrationEnabled(tc.input)

		if err != nil {
			t.Errorf("failed to call isBootTimeCalibrationEnabled: %v, input=%s", err, tc.input)
		}

		if enable != tc.expect {
			t.Errorf("Got %v, expect %v: input=%v", enable, tc.expect, tc.input)
		}
	}
}

func TestFindSpeakerAmplifier(t *testing.T) {
	testCases := []struct {
		input  string
		expect string
	}{
		{
			"MX98357A:00",
			configpb.HardwareFeatures_Audio_MAX98357.String(),
		},
		{
			"max98357a",
			configpb.HardwareFeatures_Audio_MAX98357.String(),
		},
		{
			"max98357a_1",
			configpb.HardwareFeatures_Audio_MAX98357.String(),
		},
		{
			"i2c-mx98357a:00",
			configpb.HardwareFeatures_Audio_MAX98357.String(),
		},
		{
			"i2c-MX98373:00",
			configpb.HardwareFeatures_Audio_MAX98373.String(),
		},
		{
			"MX98360A",
			configpb.HardwareFeatures_Audio_MAX98360.String(),
		},
		{
			"RTL1015",
			configpb.HardwareFeatures_Audio_RT1015.String(),
		},
		{
			"i2c-10EC1015:00",
			configpb.HardwareFeatures_Audio_RT1015.String(),
		},
		{
			"rt1015.6-0028",
			configpb.HardwareFeatures_Audio_RT1015.String(),
		},
		{
			"rt1015p",
			configpb.HardwareFeatures_Audio_RT1015P.String(),
		},
		{
			"rt1015p_1",
			configpb.HardwareFeatures_Audio_RT1015P.String(),
		},
		{
			"i2c-10EC1011:02",
			configpb.HardwareFeatures_Audio_ALC1011.String(),
		},
		{
			"i2c-MX98390:00",
			configpb.HardwareFeatures_Audio_MAX98390.String(),
		},
		{
			"i2c-CSC3541:03",
			configpb.HardwareFeatures_Audio_CS35L41.String(),
		},
		{
			"max98390.2-0039",
			configpb.HardwareFeatures_Audio_MAX98390.String(),
		},
		{
			"tasdev-codec.0-004f",
			configpb.HardwareFeatures_Audio_TAS2563.String(),
		},
	}
	for _, tc := range testCases {
		amp, match := matchSpeakerAmplifier(tc.input)
		if !match {
			t.Errorf("Failed to match amplifer; input=%s", string(tc.input))
			continue
		}
		if amp.GetName() != tc.expect {
			t.Errorf("Got %s, expect %s: input=%s", amp.GetName(), tc.expect, tc.input)
		}
	}
}

func TestParseKConfigs(t *testing.T) {
	origCBFSTool := cbfsToolExtractCmd
	defer func() {
		cbfsToolExtractCmd = origCBFSTool
	}()
	testCases := []struct {
		input  string
		expect *configpb.HardwareFeatures_FirmwareConfiguration
	}{
		{
			"CONFIG_A=y\n" +
				"CONFIG_B=n\n" +
				"# CONFIG_C is not set\n",
			&configpb.HardwareFeatures_FirmwareConfiguration{},
		},
		{
			"CONFIG_CHROMEOS_ENABLE_ESOL=y\n",
			&configpb.HardwareFeatures_FirmwareConfiguration{
				MainboardHasEarlySignOfLife: api.HardwareFeatures_PRESENT,
			},
		},
		{
			"# CONFIG_CHROMEOS_ENABLE_ESOL is not set\n",
			&configpb.HardwareFeatures_FirmwareConfiguration{
				MainboardHasEarlySignOfLife: api.HardwareFeatures_NOT_PRESENT,
			},
		},
		{
			"CONFIG_CHROMEOS_ENABLE_ESOL=n\n",
			&configpb.HardwareFeatures_FirmwareConfiguration{},
		},
	}
	for _, tc := range testCases {
		cbfsToolExtractCmd = func(ctx context.Context, corebootBinName, fileName, outputPath string) error {
			outfile, err := os.Create(outputPath)
			if err != nil {
				return err
			}
			defer outfile.Close()
			_, err = outfile.WriteString(tc.input)
			return err
		}
		features := api.HardwareFeatures{
			FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{},
		}
		if err := parseKConfigs(context.Background(), "coreboot.bin", &features); err != nil {
			t.Error("parseKConfigs returned error: ", err)
		}
		if !proto.Equal(features.GetFwConfig(), tc.expect) {
			t.Errorf("Got %+v, expect %+v: input=%s", features.GetFwConfig(), tc.expect, tc.input)
		}
	}
}

func TestParseECBuildConfig(t *testing.T) {
	origCBFSTool := cbfsToolExtractCmd
	defer func() {
		cbfsToolExtractCmd = origCBFSTool
	}()
	testCases := []struct {
		input  string
		expect map[string]configpb.HardwareFeatures_Present
	}{
		{
			"CONFIG_A=y\n" +
				"# CONFIG_C is not set\n",
			map[string]configpb.HardwareFeatures_Present{
				"CONFIG_A": configpb.HardwareFeatures_PRESENT,
				"CONFIG_C": configpb.HardwareFeatures_NOT_PRESENT,
			},
		},
	}
	for _, tc := range testCases {
		cbfsToolExtractCmd = func(ctx context.Context, corebootBinName, fileName, outputPath string) error {
			outfile, err := os.Create(outputPath)
			if err != nil {
				return err
			}
			defer outfile.Close()
			_, err = outfile.WriteString(tc.input)
			return err
		}
		features := api.HardwareFeatures{
			EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{},
		}
		if err := parseECBuildConfig(context.Background(), "coreboot.bin", &features); err != nil {
			t.Error("parseKConfigs returned error: ", err)
		}
		if !reflect.DeepEqual(features.EmbeddedController.BuildConfig, tc.expect) {
			t.Errorf("Got %+v, expect %+v: input=%s", features.EmbeddedController.BuildConfig, tc.expect, tc.input)
		}
	}
}

func TestParseFirmwareConfigs(t *testing.T) {
	origFlashrom, origCBFSTool := flashromExtractCoreBootCmd, cbfsToolExtractCmd
	defer func() {
		flashromExtractCoreBootCmd, cbfsToolExtractCmd = origFlashrom, origCBFSTool
	}()

	cbfsFiles := map[string]string{
		"config":      "CONFIG_CHROMEOS_ENABLE_ESOL=y\n",
		"ecrw.config": "CONFIG_A=y\n",
	}

	for _, tc := range []struct {
		name              string
		flashromErr       error
		cbfsErrs          map[string]error
		wantCBFSToolCalls []string
		wantFeatures      *configpb.HardwareFeatures
	}{
		{
			name:              "success",
			wantCBFSToolCalls: []string{"config", "ecrw.config"},
			wantFeatures: &configpb.HardwareFeatures{
				FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{
					MainboardHasEarlySignOfLife: configpb.HardwareFeatures_PRESENT,
				},
				EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{
					BuildConfig: map[string]configpb.HardwareFeatures_Present{
						"CONFIG_A": configpb.HardwareFeatures_PRESENT,
					},
				},
			},
		},
		{
			name:        "flashrom_failure",
			flashromErr: errors.New("flashrom failed"),
			wantFeatures: &configpb.HardwareFeatures{
				FwConfig:           &configpb.HardwareFeatures_FirmwareConfiguration{},
				EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{},
			},
		},
		{
			name:              "kconfig_failure",
			cbfsErrs:          map[string]error{"config": errors.New("config missing")},
			wantCBFSToolCalls: []string{"config", "ecrw.config"},
			wantFeatures: &configpb.HardwareFeatures{
				FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{},
				EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{
					BuildConfig: map[string]configpb.HardwareFeatures_Present{
						"CONFIG_A": configpb.HardwareFeatures_PRESENT,
					},
				},
			},
		},
		{
			name:              "ec_config_failure",
			cbfsErrs:          map[string]error{"ecrw.config": errors.New("ecrw.config missing")},
			wantCBFSToolCalls: []string{"config", "ecrw.config"},
			wantFeatures: &configpb.HardwareFeatures{
				FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{
					MainboardHasEarlySignOfLife: configpb.HardwareFeatures_PRESENT,
				},
				EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var flashromCalls int
			var flashromOut string
			flashromExtractCoreBootCmd = func(ctx context.Context, corebootBinName string) error {
				flashromCalls++
				flashromOut = corebootBinName
				return tc.flashromErr
			}
			var cbfsToolCalls []string
			cbfsToolExtractCmd = func(ctx context.Context, corebootBinName, fileName, outputPath string) error {
				cbfsToolCalls = append(cbfsToolCalls, fileName)
				if corebootBinName != flashromOut {
					t.Errorf("cbfstool read %q; want %q written by flashrom", corebootBinName, flashromOut)
				}
				if err := tc.cbfsErrs[fileName]; err != nil {
					return err
				}
				content, ok := cbfsFiles[fileName]
				if !ok {
					return errors.Errorf("unexpected CBFS file %q", fileName)
				}
				return os.WriteFile(outputPath, []byte(content), 0644)
			}

			features := &configpb.HardwareFeatures{
				FwConfig:           &configpb.HardwareFeatures_FirmwareConfiguration{},
				EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{},
			}
			parseFirmwareConfigs(t.Context(), features)

			if flashromCalls != 1 {
				t.Errorf("parseFirmwareConfigs() called flashrom %d times; want 1", flashromCalls)
			}
			if flashromOut != "" {
				if _, err := os.Stat(flashromOut); !os.IsNotExist(err) {
					t.Errorf("temp file %q was not removed (stat err=%v)", flashromOut, err)
				}
			}
			if diff := cmp.Diff(tc.wantCBFSToolCalls, cbfsToolCalls); diff != "" {
				t.Errorf("parseFirmwareConfigs() cbfstool calls diff (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantFeatures, features, protocmp.Transform()); diff != "" {
				t.Errorf("parseFirmwareConfigs() features diff (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCameraEnumerated(t *testing.T) {
	origCrosConfig := crosConfigCmd
	origUSB := cameraUSBEnumeratedCmd
	origCameraTool := crosCameraToolListCmd
	defer func() {
		crosConfigCmd = origCrosConfig
		cameraUSBEnumeratedCmd = origUSB
		crosCameraToolListCmd = origCameraTool
	}()

	for _, tc := range []struct {
		name                string
		cfg                 map[string]string
		cfgErrPaths         map[string]error
		usbIDs              []string
		mipiOut             string
		mipiErr             error
		wantEnumerated      bool
		wantCameraToolCalls int
	}{
		{
			name: "zero_cameras_skips_tool",
			cfg:  map[string]string{"/camera:count": "0"},
			// Ensure count == 0 does not probe /camera/devices/0.
			cfgErrPaths: map[string]error{
				"/camera/devices/0:interface": errors.New("unexpected device query"),
			},
			wantEnumerated:      true,
			wantCameraToolCalls: 0,
		},
		{
			name: "usb_only_skips_tool",
			cfg: map[string]string{
				"/camera:count":               "1",
				"/camera/devices/0:interface": "usb",
			},
			usbIDs:              []string{"1234:5678"},
			wantEnumerated:      true,
			wantCameraToolCalls: 0,
		},
		{
			name: "usb_only_missing_camera",
			cfg: map[string]string{
				"/camera:count":               "1",
				"/camera/devices/0:interface": "usb",
			},
			wantEnumerated:      false,
			wantCameraToolCalls: 0,
		},
		{
			name: "multiple_usb_only_skips_tool",
			cfg: map[string]string{
				"/camera:count":               "2",
				"/camera/devices/0:interface": "usb",
				"/camera/devices/1:interface": "usb",
			},
			usbIDs:              []string{"1234:5678", "2345:6789"},
			wantEnumerated:      true,
			wantCameraToolCalls: 0,
		},
		{
			name: "mipi_configured_runs_tool",
			cfg: map[string]string{
				"/camera:count":               "2",
				"/camera/devices/0:interface": "usb",
				"/camera/devices/1:interface": "mipi",
			},
			usbIDs:              []string{"1234:5678"},
			mipiOut:             `[{"module_id": "abc"}]`,
			wantEnumerated:      true,
			wantCameraToolCalls: 1,
		},
		{
			name: "mipi_tool_error_returns_not_enumerated",
			cfg: map[string]string{
				"/camera:count":               "1",
				"/camera/devices/0:interface": "mipi",
			},
			mipiErr:             errors.New("cros-camera-tool failed"),
			wantEnumerated:      false,
			wantCameraToolCalls: 1,
		},
		{
			name: "mipi_invalid_json_returns_not_enumerated",
			cfg: map[string]string{
				"/camera:count":               "1",
				"/camera/devices/0:interface": "mipi",
			},
			mipiOut:             `not json`,
			wantEnumerated:      false,
			wantCameraToolCalls: 1,
		},
		{
			name: "missing_device_config_runs_tool",
			cfg: map[string]string{
				"/camera:count": "1",
			},
			mipiOut:             `[{"module_id": "abc"}]`,
			wantEnumerated:      true,
			wantCameraToolCalls: 1,
		},
		{
			name: "incomplete_device_config_runs_tool",
			cfg: map[string]string{
				"/camera:count":               "2",
				"/camera/devices/0:interface": "usb",
			},
			usbIDs:              []string{"1234:5678"},
			mipiOut:             `[{"module_id": "abc"}]`,
			wantEnumerated:      true,
			wantCameraToolCalls: 1,
		},
		{
			name: "device_config_error_runs_tool",
			cfg: map[string]string{
				"/camera:count": "1",
			},
			cfgErrPaths: map[string]error{
				"/camera/devices/0:interface": errors.New("cros_config failed"),
			},
			mipiOut:             `[{"module_id": "abc"}]`,
			wantEnumerated:      true,
			wantCameraToolCalls: 1,
		},
		{
			name: "trailing_device_config_error_runs_tool",
			cfg: map[string]string{
				"/camera:count":               "1",
				"/camera/devices/0:interface": "usb",
			},
			cfgErrPaths: map[string]error{
				"/camera/devices/1:interface": errors.New("cros_config failed"),
			},
			usbIDs:              []string{"1234:5678"},
			mipiOut:             `[]`,
			wantEnumerated:      true,
			wantCameraToolCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			crosConfigCmd = func(p, prop string) (string, error) {
				key := p + ":" + prop
				if err := tc.cfgErrPaths[key]; err != nil {
					return "", err
				}
				return tc.cfg[key], nil
			}
			cameraUSBEnumeratedCmd = func() ([]string, error) {
				return tc.usbIDs, nil
			}
			var cameraToolCalls int
			crosCameraToolListCmd = func() ([]byte, error) {
				cameraToolCalls++
				if tc.mipiErr != nil {
					return nil, tc.mipiErr
				}
				return []byte(tc.mipiOut), nil
			}

			enumerated, gotUSBIDs, err := cameraEnumerated()
			if err != nil {
				t.Fatalf("cameraEnumerated() failed: %v", err)
			}
			if enumerated != tc.wantEnumerated {
				t.Errorf("cameraEnumerated() enumerated = %v; want %v", enumerated, tc.wantEnumerated)
			}
			if diff := cmp.Diff(tc.usbIDs, gotUSBIDs); diff != "" {
				t.Errorf("cameraEnumerated() usbIDs diff (-want +got):\n%s", diff)
			}
			if cameraToolCalls != tc.wantCameraToolCalls {
				t.Errorf("cameraEnumerated() called cros-camera-tool %d times; want %d", cameraToolCalls, tc.wantCameraToolCalls)
			}
		})
	}
}

func TestReadCrosConfig(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"name":                            "kappa",
		"hardware-properties/form-factor": "CLAMSHELL",
		"camera/devices/0/interface":      "usb",
	}
	if err := testutil.WriteFiles(root, files); err != nil {
		t.Fatal(err)
	}
	// Self-referential symlink triggers ELOOP deterministically even as root.
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		cfgPath string
		prop    string
		want    string
	}{
		{cfgPath: "/", prop: "name", want: "kappa"},
		{cfgPath: "/hardware-properties", prop: "form-factor", want: "CLAMSHELL"},
		{cfgPath: "/camera/devices/0", prop: "interface", want: "usb"},
		{cfgPath: "/missing", prop: "prop", want: ""},
		{cfgPath: "/", prop: "hardware-properties", want: ""}, // directory, not regular file (EISDIR)
		{cfgPath: "/name", prop: "sub", want: ""},             // parent is a file (ENOTDIR)
		{cfgPath: "", prop: "name", want: ""},                 // empty path
		{cfgPath: "relative", prop: "name", want: ""},         // missing leading slash
	} {
		got, err := readCrosConfig(root, tc.cfgPath, tc.prop)
		if err != nil {
			t.Errorf("readCrosConfig(%q, %q) failed: %v", tc.cfgPath, tc.prop, err)
			continue
		}
		if got != tc.want {
			t.Errorf("readCrosConfig(%q, %q) = %q; want %q", tc.cfgPath, tc.prop, got, tc.want)
		}
	}

	if got, err := readCrosConfig(root, "/", "loop"); err == nil || got != "" {
		t.Errorf("readCrosConfig(/, loop) = (%q, %v); want (\"\", non-nil error)", got, err)
	}
}

func buildTestFMAP(areas []string) []byte {
	buf := make([]byte, fmapHeaderSize+len(areas)*fmapAreaSize)
	copy(buf[0:8], fmapSignature)
	buf[fmapVerMajorOff] = fmapVerMajor
	buf[fmapVerMajorOff+1] = 1
	binary.LittleEndian.PutUint16(buf[fmapNAreasOff:fmapNAreasOff+2], uint16(len(areas)))
	for i, name := range areas {
		off := fmapHeaderSize + i*fmapAreaSize + fmapAreaNameOff
		copy(buf[off:off+fmapAreaNameSize], name)
	}
	return buf
}

func TestFmapHasArea(t *testing.T) {
	fullName := strings.Repeat("A", fmapAreaNameSize)
	for _, tc := range []struct {
		name    string
		data    []byte
		target  string
		want    bool
		wantErr bool
	}{
		{
			name:    "too_short",
			data:    []byte("not an fmap"),
			target:  "RECOVERY_MRC_CACHE",
			wantErr: true,
		},
		{
			name:    "bad_signature",
			data:    make([]byte, fmapHeaderSize),
			target:  "RECOVERY_MRC_CACHE",
			wantErr: true,
		},
		{
			name: "unsupported_major_version",
			data: func() []byte {
				b := buildTestFMAP(nil)
				b[fmapVerMajorOff] = 2
				return b
			}(),
			target:  "RECOVERY_MRC_CACHE",
			wantErr: true,
		},
		{
			name: "truncated_areas",
			data: func() []byte {
				b := buildTestFMAP([]string{"WP_RO"})
				return b[:len(b)-1]
			}(),
			target:  "WP_RO",
			wantErr: true,
		},
		{
			name:   "zero_areas",
			data:   buildTestFMAP(nil),
			target: "RECOVERY_MRC_CACHE",
			want:   false,
		},
		{
			name:   "full_32_byte_name_without_nul",
			data:   buildTestFMAP([]string{fullName}),
			target: fullName,
			want:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fmapHasArea(tc.data, tc.target)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("fmapHasArea() = (%v, nil); want error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("fmapHasArea() failed: %v", err)
			}
			if got != tc.want {
				t.Errorf("fmapHasArea() = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestHasRecoveryMRCCacheSection(t *testing.T) {
	origCbmem := cbmemReadFMAPCmd
	origRead := futilityReadFMAPCmd
	origDump := futilityDumpFMAPCmd
	defer func() {
		cbmemReadFMAPCmd = origCbmem
		futilityReadFMAPCmd = origRead
		futilityDumpFMAPCmd = origDump
	}()

	for _, tc := range []struct {
		name                  string
		cbmemOut              []byte
		cbmemErr              error
		futilityReadErr       error
		futilityDumpOut       string
		futilityDumpErr       error
		wantFutilityReadCalls int
		wantFutilityDumpCalls int
		wantPresent           configpb.HardwareFeatures_Present
		wantErr               bool
	}{
		{
			name:                  "cbmem_present",
			cbmemOut:              buildTestFMAP([]string{"WP_RO", "RECOVERY_MRC_CACHE", "RW_SECTION_A"}),
			wantFutilityReadCalls: 0,
			wantFutilityDumpCalls: 0,
			wantPresent:           configpb.HardwareFeatures_PRESENT,
		},
		{
			name:                  "cbmem_absent",
			cbmemOut:              buildTestFMAP([]string{"WP_RO", "RW_SECTION_A"}),
			wantFutilityReadCalls: 0,
			wantFutilityDumpCalls: 0,
			wantPresent:           configpb.HardwareFeatures_NOT_PRESENT,
		},
		{
			name:                  "cbmem_error_falls_back_to_futility",
			cbmemErr:              errors.New("cbmem unavailable"),
			futilityDumpOut:       "WP_RO 0 100\nRECOVERY_MRC_CACHE 100 200\n",
			wantFutilityReadCalls: 1,
			wantFutilityDumpCalls: 1,
			wantPresent:           configpb.HardwareFeatures_PRESENT,
		},
		{
			name:                  "cbmem_invalid_fmap_falls_back_to_futility",
			cbmemOut:              []byte("not an fmap"),
			futilityDumpOut:       "WP_RO 0 100\n",
			wantFutilityReadCalls: 1,
			wantFutilityDumpCalls: 1,
			wantPresent:           configpb.HardwareFeatures_NOT_PRESENT,
		},
		{
			name:                  "futility_read_error",
			cbmemErr:              errors.New("cbmem unavailable"),
			futilityReadErr:       errors.New("futility read failed"),
			wantFutilityReadCalls: 1,
			wantFutilityDumpCalls: 0,
			wantPresent:           configpb.HardwareFeatures_PRESENT_UNKNOWN,
			wantErr:               true,
		},
		{
			name:                  "futility_dump_error",
			cbmemErr:              errors.New("cbmem unavailable"),
			futilityDumpErr:       errors.New("futility dump failed"),
			wantFutilityReadCalls: 1,
			wantFutilityDumpCalls: 1,
			wantPresent:           configpb.HardwareFeatures_PRESENT_UNKNOWN,
			wantErr:               true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var readCalls, dumpCalls int
			var readPath, dumpPath string
			cbmemReadFMAPCmd = func(ctx context.Context) ([]byte, error) {
				return tc.cbmemOut, tc.cbmemErr
			}
			futilityReadFMAPCmd = func(ctx context.Context, outPath string) error {
				readCalls++
				readPath = outPath
				return tc.futilityReadErr
			}
			futilityDumpFMAPCmd = func(ctx context.Context, inPath string) ([]byte, error) {
				dumpCalls++
				dumpPath = inPath
				if tc.futilityDumpErr != nil {
					return nil, tc.futilityDumpErr
				}
				return []byte(tc.futilityDumpOut), nil
			}

			features := &configpb.HardwareFeatures{
				FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{},
			}
			err := hasRecoveryMRCCacheSection(t.Context(), features)
			if tc.wantErr {
				if err == nil {
					t.Fatal("hasRecoveryMRCCacheSection() succeeded; want error")
				}
			} else if err != nil {
				t.Fatalf("hasRecoveryMRCCacheSection() failed: %v", err)
			}
			if readCalls != tc.wantFutilityReadCalls {
				t.Errorf("futility read called %d times; want %d", readCalls, tc.wantFutilityReadCalls)
			}
			if dumpCalls != tc.wantFutilityDumpCalls {
				t.Errorf("futility dump called %d times; want %d", dumpCalls, tc.wantFutilityDumpCalls)
			}
			if dumpCalls > 0 && readPath != dumpPath {
				t.Errorf("futility dump path = %q; want %q", dumpPath, readPath)
			}
			if readPath != "" {
				if _, statErr := os.Stat(readPath); !os.IsNotExist(statErr) {
					t.Errorf("temp file %q still exists (stat err: %v)", readPath, statErr)
				}
			}
			if features.FwConfig.HasRecoveryMrcCache != tc.wantPresent {
				t.Errorf("HasRecoveryMrcCache = %v; want %v", features.FwConfig.HasRecoveryMrcCache, tc.wantPresent)
			}
		})
	}
}

func TestFirmwareProbeConcurrentAndMerge(t *testing.T) {
	t.Parallel()

	probeStarted := make(chan struct{})
	callerReady := make(chan struct{})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	p := startFirmwareProbe(ctx, func(ctx context.Context) *configpb.HardwareFeatures {
		close(probeStarted)
		select {
		case <-callerReady:
		case <-ctx.Done():
			return nil
		}
		return &configpb.HardwareFeatures{
			FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{
				VbootCbfsIntegration: configpb.HardwareFeatures_PRESENT,
				BmpLogo:              configpb.HardwareFeatures_NOT_PRESENT,
				HasRecoveryMrcCache:  configpb.HardwareFeatures_PRESENT,
			},
			EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{
				BuildConfig: map[string]configpb.HardwareFeatures_Present{
					"CONFIG_CROS_EC": configpb.HardwareFeatures_PRESENT,
				},
			},
		}
	})
	defer p.close()

	// Waiting for probeStarted before releasing callerReady proves the probe
	// executes concurrently with the caller.
	select {
	case <-probeStarted:
	case <-ctx.Done():
		t.Fatal("timed out waiting for background firmware probe to start")
	}
	close(callerReady)

	dst := &configpb.HardwareFeatures{
		FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{
			FwRwVersion: &configpb.HardwareFeatures_FirmwareConfiguration_SemVer{MajorVersion: 15217, MinorVersion: 100, PatchVersion: 1},
			FwRoVersion: &configpb.HardwareFeatures_FirmwareConfiguration_SemVer{MajorVersion: 15217, MinorVersion: 50, PatchVersion: 0},
			IntelIsh:    configpb.HardwareFeatures_PRESENT,
		},
		EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{
			Present: configpb.HardwareFeatures_PRESENT,
			EcType:  configpb.HardwareFeatures_EmbeddedController_EC_CHROME,
			Cbi:     configpb.HardwareFeatures_PRESENT,
		},
	}
	p.merge(dst)

	want := &configpb.HardwareFeatures{
		FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{
			FwRwVersion:          &configpb.HardwareFeatures_FirmwareConfiguration_SemVer{MajorVersion: 15217, MinorVersion: 100, PatchVersion: 1},
			FwRoVersion:          &configpb.HardwareFeatures_FirmwareConfiguration_SemVer{MajorVersion: 15217, MinorVersion: 50, PatchVersion: 0},
			IntelIsh:             configpb.HardwareFeatures_PRESENT,
			VbootCbfsIntegration: configpb.HardwareFeatures_PRESENT,
			BmpLogo:              configpb.HardwareFeatures_NOT_PRESENT,
			HasRecoveryMrcCache:  configpb.HardwareFeatures_PRESENT,
		},
		EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{
			Present: configpb.HardwareFeatures_PRESENT,
			EcType:  configpb.HardwareFeatures_EmbeddedController_EC_CHROME,
			Cbi:     configpb.HardwareFeatures_PRESENT,
			BuildConfig: map[string]configpb.HardwareFeatures_Present{
				"CONFIG_CROS_EC": configpb.HardwareFeatures_PRESENT,
			},
		},
	}
	if diff := cmp.Diff(want, dst, protocmp.Transform()); diff != "" {
		t.Errorf("firmwareProbe.merge() diff (-want +got):\n%s", diff)
	}

	// Verify merge handles a nil probe result and nil destination submessages.
	nilProbe := startFirmwareProbe(ctx, func(context.Context) *configpb.HardwareFeatures { return nil })
	defer nilProbe.close()
	emptyDst := &configpb.HardwareFeatures{}
	nilProbe.merge(emptyDst)
	if diff := cmp.Diff(&configpb.HardwareFeatures{}, emptyDst, protocmp.Transform()); diff != "" {
		t.Errorf("nil firmwareProbe.merge() diff (-want +got):\n%s", diff)
	}

	nonNilProbe := startFirmwareProbe(ctx, func(context.Context) *configpb.HardwareFeatures {
		return &configpb.HardwareFeatures{
			FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{
				HasRecoveryMrcCache: configpb.HardwareFeatures_PRESENT,
			},
			EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{
				BuildConfig: map[string]configpb.HardwareFeatures_Present{
					"CONFIG_FOO": configpb.HardwareFeatures_PRESENT,
				},
			},
		}
	})
	defer nonNilProbe.close()
	nonNilProbe.merge(emptyDst)
	if emptyDst.GetFwConfig().GetHasRecoveryMrcCache() != configpb.HardwareFeatures_PRESENT {
		t.Errorf("HasRecoveryMrcCache = %v; want PRESENT", emptyDst.GetFwConfig().GetHasRecoveryMrcCache())
	}
	if emptyDst.GetEmbeddedController().GetBuildConfig()["CONFIG_FOO"] != configpb.HardwareFeatures_PRESENT {
		t.Errorf("BuildConfig = %v; want CONFIG_FOO=PRESENT", emptyDst.GetEmbeddedController().GetBuildConfig())
	}
}

func TestFirmwareProbeEarlyCancel(t *testing.T) {
	t.Parallel()

	parentCtx, parentCancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer parentCancel()

	probeStarted := make(chan struct{})
	var fwCanceled atomic.Bool
	p := startFirmwareProbe(parentCtx, func(ctx context.Context) *configpb.HardwareFeatures {
		close(probeStarted)
		<-ctx.Done()
		fwCanceled.Store(true)
		return nil
	})

	<-probeStarted
	p.close()

	if !fwCanceled.Load() {
		t.Error("firmwareProbe.close() did not cancel derived context")
	}
	if parentCtx.Err() != nil {
		t.Errorf("parent context canceled unexpectedly: %v", parentCtx.Err())
	}
}

func TestFirmwareProbePanicPropagation(t *testing.T) {
	t.Parallel()

	p := startFirmwareProbe(t.Context(), func(context.Context) *configpb.HardwareFeatures {
		panic("firmware probe boom")
	})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		defer p.close()
		p.merge(&configpb.HardwareFeatures{})
	}()

	if recovered == nil {
		t.Fatal("firmwareProbe.merge() did not re-panic on caller goroutine")
	}
	msg := fmt.Sprint(recovered)
	if !strings.Contains(msg, "firmware probe boom") || !strings.Contains(msg, "goroutine") {
		t.Errorf("recovered panic = %q; want panic message and stack trace", msg)
	}
}

func TestProbeFirmwareSerialized(t *testing.T) {
	origFlashrom := flashromExtractCoreBootCmd
	origCBFS := cbfsToolExtractCmd
	origCbmem := cbmemReadFMAPCmd
	origRead := futilityReadFMAPCmd
	origDump := futilityDumpFMAPCmd
	defer func() {
		flashromExtractCoreBootCmd = origFlashrom
		cbfsToolExtractCmd = origCBFS
		cbmemReadFMAPCmd = origCbmem
		futilityReadFMAPCmd = origRead
		futilityDumpFMAPCmd = origDump
	}()

	var inFlight atomic.Int32
	var mu sync.Mutex
	var order []string
	enter := func(step string) func() {
		if n := inFlight.Add(1); n != 1 {
			t.Errorf("concurrent firmware step %q (inFlight=%d); want serialized", step, n)
		}
		mu.Lock()
		order = append(order, step)
		mu.Unlock()
		return func() { inFlight.Add(-1) }
	}

	flashromExtractCoreBootCmd = func(context.Context, string) error {
		defer enter("flashrom")()
		return nil
	}
	cbfsToolExtractCmd = func(_ context.Context, _, fileName, dstPath string) error {
		defer enter("cbfstool:" + fileName)()
		switch fileName {
		case "config":
			return os.WriteFile(dstPath, []byte("CONFIG_VBOOT_CBFS_INTEGRATION=y\n"), 0644)
		case "ecrw.config":
			return os.WriteFile(dstPath, []byte("CONFIG_EC_FEATURE=y\n"), 0644)
		}
		return errors.Errorf("unexpected cbfstool file %q", fileName)
	}
	cbmemReadFMAPCmd = func(context.Context) ([]byte, error) {
		defer enter("cbmem")()
		return nil, errors.New("cbmem unavailable")
	}
	futilityReadFMAPCmd = func(context.Context, string) error {
		defer enter("futility_read")()
		return nil
	}
	futilityDumpFMAPCmd = func(context.Context, string) ([]byte, error) {
		defer enter("futility_dump")()
		return []byte("RECOVERY_MRC_CACHE 0 100\n"), nil
	}

	got := probeFirmware(t.Context())
	wantOrder := []string{
		"flashrom",
		"cbfstool:config",
		"cbfstool:ecrw.config",
		"cbmem",
		"futility_read",
		"futility_dump",
	}
	if diff := cmp.Diff(wantOrder, order); diff != "" {
		t.Errorf("probeFirmware() call order diff (-want +got):\n%s", diff)
	}
	want := &configpb.HardwareFeatures{
		FwConfig: &configpb.HardwareFeatures_FirmwareConfiguration{
			VbootCbfsIntegration: configpb.HardwareFeatures_PRESENT,
			HasRecoveryMrcCache:  configpb.HardwareFeatures_PRESENT,
		},
		EmbeddedController: &configpb.HardwareFeatures_EmbeddedController{
			BuildConfig: map[string]configpb.HardwareFeatures_Present{
				"CONFIG_EC_FEATURE": configpb.HardwareFeatures_PRESENT,
			},
		},
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("probeFirmware() features diff (-want +got):\n%s", diff)
	}
}
