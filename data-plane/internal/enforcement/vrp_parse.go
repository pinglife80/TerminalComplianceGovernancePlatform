package enforcement

import (
	"errors"
	"regexp"
	"strings"
)

// vrpPromptPattern 匹配华为 VRP 的用户视图 <HOST> 与系统视图 [HOST] 提示符。
// 真实设备提示符可能带接口上下文，如 [DEMO-GigabitEthernet0/0/1]。
var vrpPromptPattern = regexp.MustCompile(`(?m)^[<\[][A-Za-z0-9_.\-/]+[>\]]\s*$`)

var (
	vrpVersionPattern   = regexp.MustCompile(`VRP \(R\) software, Version ([^\s]+) \(([^\s]+) ([^)]+)\)`)
	vrpModelPattern     = regexp.MustCompile(`HUAWEI\s+(?:\(([^)]+)\)|([A-Za-z0-9_.\-]+))\s+Routing Switch`)
	vrpStatePattern     = regexp.MustCompile(`(?m)^(\S+)\s+current state\s*:\s*(.+?)\s*$`)
	vrpInterfacePattern = regexp.MustCompile(`(?m)^interface (\S+)\s*$`)
)

// VRPVersion 是 display version 中适配器关心的版本信息。
type VRPVersion struct {
	VRP      string `json:"vrp"`
	Model    string `json:"model"`
	Firmware string `json:"firmware"`
}

// ParseVRPVersion 解析 VRP 版本、设备型号与固件版本。
func ParseVRPVersion(output string) (VRPVersion, error) {
	var version VRPVersion
	if match := vrpVersionPattern.FindStringSubmatch(output); match != nil {
		version.VRP = match[1]
		version.Firmware = strings.TrimSpace(match[3])
	}
	if match := vrpModelPattern.FindStringSubmatch(output); match != nil {
		version.Model = match[1]
		if version.Model == "" {
			version.Model = match[2]
		}
	}
	if version.VRP == "" || version.Model == "" || version.Firmware == "" {
		return VRPVersion{}, errors.New("vrp: unable to parse version output")
	}
	return version, nil
}

// VRPInterfaceConfig 是接口运行配置中适配器关心的部分。
type VRPInterfaceConfig struct {
	Name     string `json:"name"`
	Shutdown bool   `json:"shutdown"`
}

// ParseVRPInterfaceConfig 解析 display current-configuration interface 输出。
// 接口块内出现独立的 shutdown 行即表示管理关闭。
func ParseVRPInterfaceConfig(output string) (VRPInterfaceConfig, error) {
	location := vrpInterfacePattern.FindStringSubmatchIndex(output)
	if location == nil {
		return VRPInterfaceConfig{}, errors.New("vrp: interface block not found")
	}
	config := VRPInterfaceConfig{Name: output[location[2]:location[3]]}
	for _, line := range strings.Split(output[location[1]:], "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "#" || trimmed == "return" || vrpPromptPattern.MatchString(trimmed) {
			break
		}
		if trimmed == "shutdown" {
			config.Shutdown = true
		}
	}
	return config, nil
}

// VRPInterfaceStatus 是 display interface 中适配器关心的状态。
type VRPInterfaceStatus struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// ParseVRPInterfaceStatus 解析 display interface 的 current state 行。
func ParseVRPInterfaceStatus(output string) (VRPInterfaceStatus, error) {
	match := vrpStatePattern.FindStringSubmatch(output)
	if match == nil {
		return VRPInterfaceStatus{}, errors.New("vrp: interface state not found")
	}
	return VRPInterfaceStatus{Name: match[1], State: strings.TrimSpace(match[2])}, nil
}
