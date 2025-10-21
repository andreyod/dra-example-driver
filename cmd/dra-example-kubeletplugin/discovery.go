/*
 * Copyright 2023 The Kubernetes Authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package main

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	resourceapi "k8s.io/api/resource/v1"
	"k8s.io/klog/v2"
	"k8s.io/utils/ptr"

	"github.com/google/uuid"
)

func enumerateAllPossibleDevices(numGPUs int) (AllocatableDevices, error) {
	seed := os.Getenv("NODE_NAME")
	// uuids := generateUUIDs(seed, numGPUs)

	alldevices := make(AllocatableDevices)
	// for i, uuid := range uuids {
	// 	device := resourceapi.Device{
	// 		Name: fmt.Sprintf("gpu-%d", i),
	// 		Attributes: map[resourceapi.QualifiedName]resourceapi.DeviceAttribute{
	// 			"index": {
	// 				IntValue: ptr.To(int64(i)),
	// 			},
	// 			"uuid": {
	// 				StringValue: ptr.To(uuid),
	// 			},
	// 			"model": {
	// 				StringValue: ptr.To("LATEST-GPU-MODEL"),
	// 			},
	// 			"driverVersion": {
	// 				VersionValue: ptr.To("1.0.0"),
	// 			},
	// 		},
	// 		Capacity: map[resourceapi.QualifiedName]resourceapi.DeviceCapacity{
	// 			"memory": {
	// 				Value: resource.MustParse("80Gi"),
	// 			},
	// 		},
	// 	}
	// 	alldevices[device.Name] = device
	// }

	// discoverDevices := discoverPCIDevices()
	discoverDevices := tempDiscoverPCIDevices()
	if len(discoverDevices) == 0 {
		klog.Warningf("No NVIDIA devices found on node %s", seed)
		return alldevices, nil
	}
	for i, dev := range discoverDevices {
		dev.Name = fmt.Sprintf("%s-%s-%d", dev.Name, seed, i)
		klog.Infof("Discovered device: %s", dev.Name)
		alldevices[dev.Name] = dev
	}

	return alldevices, nil
}

// TODO: should be configurable?
const (
	nvidiaVendorID = "10de"
	basePath       = "/sys/bus/pci/devices"
	pciIdsFilePath = "/usr/pci.ids"
)

// TODO: Replace the above func enumerateAllPossibleDevices with something like this(taken from KV-nvidia-device-plugin device_plugin.go):
func tempDiscoverPCIDevices() []resourceapi.Device {
	pciDevices := []resourceapi.Device{}
	lastDeviceId := ""   //TODO: Remove this. Maybe use a map...
	lastDeviceName := "" //TODO: Remove this. Maybe use a map...
	// Walk directory to discover PCI devices
	filepath.Walk(basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			klog.Errorf("Error accessing file path %q: %v\n", path, err)
			return err
		}
		if info.IsDir() {
			// Not a device
			return nil
		}
		vendorID, err := readIDFromFile(basePath, info.Name(), "vendor")
		if err != nil {
			klog.Error("Could not get vendor ID for device: ", info.Name())
			return nil
		}

		// Nvidia vendor id is "10de". Proceed if vendor id is 10de
		if vendorID != "" {
			klog.Info("---- Device discovered: ", info.Name())
			driver, err := readLink(basePath, info.Name(), "driver")
			if err != nil {
				klog.Error("Could not get driver for device: ", info.Name())
			}
			if driver != "vfio-pci" {
				klog.Infof("---- The device is not using vfio-pci. Skip")
				return nil
			}
			iommuGroup, err := readLink(basePath, info.Name(), "iommu_group")
			if err != nil {
				klog.Error("Could not get IOMMU Group for device: ", info.Name())
				return nil
			}
			deviceID, err := readIDFromFile(basePath, info.Name(), "device")
			if err != nil {
				klog.Error("Could not get device ID for device: ", info.Name())
				return nil
			}
			if deviceID != lastDeviceId {
				// lastDeviceName = getDeviceName(deviceID)
				lastDeviceName = fmt.Sprintf("dev-%s-%s", deviceID, iommuGroup)
				lastDeviceId = deviceID
			}

			pcidev := resourceapi.Device{
				//TODO: fill in the Device fields
				Name: lastDeviceName,
				Attributes: map[resourceapi.QualifiedName]resourceapi.DeviceAttribute{
					"model": {
						StringValue: ptr.To("LATEST-GPU-MODEL"), //TODO
					},
					"pciAddress": {
						StringValue: ptr.To(info.Name()),
					},
					"IOMMU": {
						StringValue: ptr.To(iommuGroup),
					},
					"driver": {
						StringValue: ptr.To(driver),
					},
				},
			}

			pciDevices = append(pciDevices, pcidev)
			klog.Infof("Device ID: %s ; IOMMU Group: %s ; Driver: %s", deviceID, iommuGroup, driver)
		}
		return nil
	})
	return pciDevices
}

// TODO: Replace the above func enumerateAllPossibleDevices with something like this(taken from KV-nvidia-device-plugin device_plugin.go):
func discoverPCIDevices() []resourceapi.Device {
	pciDevices := []resourceapi.Device{}
	lastDeviceId := ""   //TODO: Remove this. Maybe use a map...
	lastDeviceName := "" //TODO: Remove this. Maybe use a map...
	// Walk directory to discover PCI devices
	filepath.Walk(basePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			klog.Errorf("Error accessing file path %q: %v\n", path, err)
			return err
		}
		if info.IsDir() {
			// Not a device
			return nil
		}
		vendorID, err := readIDFromFile(basePath, info.Name(), "vendor")
		if err != nil {
			klog.Error("Could not get vendor ID for device: ", info.Name())
			return nil
		}

		// Nvidia vendor id is "10de". Proceed if vendor id is 10de
		if vendorID == nvidiaVendorID {
			klog.Info("Nvidia device discovered: ", info.Name())
			driver, err := readLink(basePath, info.Name(), "driver")
			if err != nil {
				klog.Error("Could not get driver for device: ", info.Name())
			}
			iommuGroup, err := readLink(basePath, info.Name(), "iommu_group")
			if err != nil {
				klog.Error("Could not get IOMMU Group for device: ", info.Name())
				return nil
			}
			deviceID, err := readIDFromFile(basePath, info.Name(), "device")
			if err != nil {
				klog.Error("Could not get device ID for device: ", info.Name())
				return nil
			}
			if deviceID != lastDeviceId {
				lastDeviceName = getDeviceName(deviceID)
				lastDeviceId = deviceID
			}

			pcidev := resourceapi.Device{
				//TODO: fill in the Device fields
				Name: lastDeviceName,
				Attributes: map[resourceapi.QualifiedName]resourceapi.DeviceAttribute{
					"model": {
						StringValue: ptr.To("LATEST-GPU-MODEL"), //TODO
					},
					"pciAddress": {
						StringValue: ptr.To(info.Name()),
					},
					"IOMMU": {
						StringValue: ptr.To(iommuGroup),
					},
					"driver": {
						StringValue: ptr.To(driver),
					},
				},
			}
			if driver != "vfio-pci" {
				klog.Infof("The device is not using vfio-pci kernel driver. Unhealthy for passthrough")
				//pcidev.health = pluginapi.Unhealthy
				//TODO: Find out howto: Set health to Unhealthy
			}
			pciDevices = append(pciDevices, pcidev)
			klog.Infof("Device ID: %s ; IOMMU Group: %s ; Driver: %s", deviceID, iommuGroup, driver)
		}
		return nil
	})
	return pciDevices
}

func readIDFromFile(basePath string, deviceAddress string, property string) (string, error) {
	data, err := os.ReadFile(filepath.Join(basePath, deviceAddress, property))
	if err != nil {
		klog.Errorf("Could not read %s for device %s: %s", property, deviceAddress, err)
		return "", err
	}
	id := strings.Trim(string(data[2:]), "\n")
	return id, nil
}

func readLink(basePath string, deviceAddress string, link string) (string, error) {
	path, err := os.Readlink(filepath.Join(basePath, deviceAddress, link))
	if err != nil {
		klog.Errorf("Could not read link %s for device %s: %s", link, deviceAddress, err)
		return "", err
	}
	_, file := filepath.Split(path)
	return file, nil
}

func getDeviceName(deviceID string) string {
	deviceName := ""
	file, err := os.Open(pciIdsFilePath)
	if err != nil {
		klog.Errorf("Error opening pci ids file %s", pciIdsFilePath)
		return ""
	}
	defer file.Close()

	// Locate beginning of NVIDIA device list in pci.ids file
	scanner, err := locateVendor(file, nvidiaVendorID)
	if err != nil {
		klog.Errorf("Error locating NVIDIA in pci.ds file: %v", err)
		return ""
	}

	// Find NVIDIA device by device id
	prefix := fmt.Sprintf("\t%s", deviceID)
	for scanner.Scan() {
		line := scanner.Text()
		// ignore comments
		if strings.HasPrefix(line, "#") {
			continue
		}
		// if line does not start with tab, we are visiting a different vendor
		if !strings.HasPrefix(line, "\t") {
			klog.Infof("Could not find NVIDIA device with id: %s", deviceID)
			return ""
		}
		if !strings.HasPrefix(line, prefix) {
			continue
		}

		deviceName = strings.TrimPrefix(line, prefix)
		deviceName = strings.TrimSpace(deviceName)
		deviceName = strings.Replace(deviceName, "/", "_", -1)
		deviceName = strings.Replace(deviceName, ".", "_", -1)
		// Replace all spaces with underscore
		reg, _ := regexp.Compile(`...`)
		deviceName = reg.ReplaceAllString(deviceName, "_")
		// Removes any char other than alphanumeric and underscore
		reg, _ = regexp.Compile("[^a-zA-Z0-9_.]+")
		deviceName = reg.ReplaceAllString(deviceName, "")
		break
	}

	if err := scanner.Err(); err != nil {
		klog.Errorf("Error reading pci ids file %s", err)
	}
	return deviceName
}

func locateVendor(pciIdsFile *os.File, vendorID string) (*bufio.Scanner, error) {
	scanner := bufio.NewScanner(pciIdsFile)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, vendorID) {
			return scanner, nil
		}
	}

	if err := scanner.Err(); err != nil {
		return scanner, fmt.Errorf("error reading pci.ids file: %v", err)
	}

	return scanner, fmt.Errorf("failed to find vendor id in pci.ids file: %s", vendorID)
}

func generateUUIDs(seed string, count int) []string {
	rand := rand.New(rand.NewSource(hash(seed)))

	uuids := make([]string, count)
	for i := 0; i < count; i++ {
		charset := make([]byte, 16)
		rand.Read(charset)
		uuid, _ := uuid.FromBytes(charset)
		uuids[i] = "gpu-" + uuid.String()
	}

	return uuids
}

func hash(s string) int64 {
	h := int64(0)
	for _, c := range s {
		h = 31*h + int64(c)
	}
	return h
}
