package dockerapi

import (
	"strconv"
	"strings"
)

// Docker 客户端会发送大量默认字段。只接受镜像原始命令和空的宿主配置。
type createRequest struct {
	Image                      string
	Labels                     map[string]string
	AttachStdout, AttachStderr bool
	ExposedPorts               map[string]struct{}
	containerDefaults
	HostConfig struct {
		NetworkMode  string
		ExtraHosts   []string
		PortBindings map[string][]struct{ HostIP, HostPort string }
		hostDefaults
	}
	NetworkingConfig struct {
		EndpointsConfig map[string]struct {
			Aliases []string
			endpointDefaults
		}
	}
}

type containerDefaults struct {
	Hostname, Domainname, User, WorkingDir string
	AttachStdin, Tty, OpenStdin, StdinOnce bool
	Env, Cmd, Volumes, Entrypoint, OnBuild *struct{}
}

type hostDefaults struct {
	ContainerIDFile, VolumeDriver, CgroupnsMode, IpcMode, Cgroup, PidMode   string
	UTSMode, UsernsMode, Isolation, CgroupParent, CpusetCpus, CpusetMems    string
	AutoRemove, Privileged, PublishAllPorts, ReadonlyRootfs, OomKillDisable bool
	ConsoleSize                                                             [2]int
	LogConfig                                                               struct {
		Type   string
		Config *struct{}
	}
	RestartPolicy struct {
		Name              string
		MaximumRetryCount int
	}
	Binds, VolumesFrom, CapAdd, CapDrop, Dns, DnsOptions, DnsSearch, GroupAdd, Links, SecurityOpt                                 *struct{}
	BlkioWeightDevice, BlkioDeviceReadBps, BlkioDeviceWriteBps, BlkioDeviceReadIOps, BlkioDeviceWriteIOps                         *struct{}
	Devices, DeviceCgroupRules, DeviceRequests, MemorySwappiness, PidsLimit, Ulimits, MaskedPaths, ReadonlyPaths                  *struct{}
	OomScoreAdj, ShmSize, CpuShares, Memory, NanoCpus, BlkioWeight, CpuPeriod, CpuQuota                                           int64
	CpuRealtimePeriod, CpuRealtimeRuntime, MemoryReservation, MemorySwap, CpuCount, CpuPercent, IOMaximumIOps, IOMaximumBandwidth int64
}

type endpointDefaults struct {
	IPAMConfig, Links, DriverOpts, DNSNames                                               *struct{}
	MacAddress, NetworkID, EndpointID, Gateway, IPAddress, IPv6Gateway, GlobalIPv6Address string
	GwPriority, IPPrefixLen, GlobalIPv6PrefixLen                                          int
}

func (r *createRequest) supported() bool {
	h := r.HostConfig
	endpoints := r.NetworkingConfig.EndpointsConfig
	ep, ok := endpoints[h.NetworkMode]
	if !ok || len(endpoints) != 1 || r.containerDefaults != (containerDefaults{}) ||
		h.hostDefaults != (hostDefaults{}) || len(h.ExtraHosts) != 0 ||
		ep.endpointDefaults != (endpointDefaults{}) {
		return false
	}
	for _, alias := range ep.Aliases {
		if !networkName.MatchString(alias) {
			return false
		}
	}
	return true
}

// 允许一个显式的 IPv4 回环映射，宿主端口由系统分配。
func (r *createRequest) publishedPort() (uint16, bool) {
	bindings := r.HostConfig.PortBindings
	if len(r.ExposedPorts) == 0 && len(bindings) == 0 {
		return 0, true
	}
	if len(r.ExposedPorts) != 1 || len(bindings) != 1 {
		return 0, false
	}
	for key := range r.ExposedPorts {
		entries := bindings[key]
		if len(entries) != 1 || entries[0].HostIP != "127.0.0.1" || entries[0].HostPort != "" && entries[0].HostPort != "0" {
			return 0, false
		}
		port, tcp := strings.CutSuffix(key, "/tcp")
		n, err := strconv.ParseUint(port, 10, 16)
		return uint16(n), tcp && err == nil && n > 0
	}
	return 0, false
}
