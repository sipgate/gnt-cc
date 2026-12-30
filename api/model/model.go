package model

type GntDisk struct {
	Uuid     string `json:"uuid"`
	Name     string `json:"name"`
	Template string `json:"template"`
	Capacity int    `json:"capacity"`
}

type GntNic struct {
	Uuid   string `json:"uuid"`
	Mode   string `json:"mode"`
	Name   string `json:"name"`
	Mac    string `json:"mac"`
	Bridge string `json:"bridge"`
	Vlan   string `json:"vlan"`
}

type GntNicInfo struct {
	NicType         string `json:"nicType"`
	NicTypeFriendly string `json:"nicTypeFriendly"`
	VhostNet        bool   `json:"vhostNet"`
	VnetHdr         bool   `json:"vnetHdr"`
	VirtioNetQueues int    `json:"virtioNetQueues"`
}

type GntDiskInfo struct {
	DiskType         string `json:"diskType"`
	DiskTypeFriendly string `json:"diskTypeFriendly"`
	DiskAio          string `json:"diskAio"`
	DiskCache        string `json:"diskCache"`
	DiskDiscard      string `json:"diskDiscard"`
}

type GntBootSettings struct {
	// "direct_kernel", "direct_kernel_uefi", "bios" or "uefi"
	BootType string `json:"bootType"`
	// i440fx or the machine_version, e.g. q35
	MachineType string `json:"machineType"`
	// true if the instance boots a kernel handed to the hypervisor
	// (boot_type direct_kernel*/ or Ganeti 3 kernel_path set)
	DirectKernelBoot bool   `json:"directKernelBoot"`
	KernelPath       string `json:"kernelPath,omitempty"`
	InitrdPath       string `json:"initrdPath,omitempty"`
	KernelArgs       string `json:"kernelArgs,omitempty"`
	RootPath         string `json:"rootPath,omitempty"`
}

type GntHypervisorSettings struct {
	Acpi              bool   `json:"acpi"`
	CPUType           string `json:"cpuType,omitempty"`
	CPUTypeFriendly   string `json:"cpuTypeFriendly,omitempty"`
	RebootBehavior    string `json:"rebootBehavior,omitempty"`
	SerialConsole     bool   `json:"serialConsole"`
	UseChroot         bool   `json:"useChroot"`
	SecurityModel     string `json:"securityModel,omitempty"`
	SecurityDomain    string `json:"securityDomain,omitempty"`
	MigrationCaps     string `json:"migrationCaps,omitempty"`
	MigrationDowntime int    `json:"migrationDowntime"`
}

type GntInstance struct {
	Name               string                `json:"name"`
	Hypervisor         string                `json:"hypervisor"`
	// true if the instance runs under KVM: explicit hypervisor field
	// (Ganeti 4) or inferred from KVM-only hvparams (Ganeti 3)
	IsKvm              bool                  `json:"isKvm"`
	PrimaryNode        string                `json:"primaryNode"`
	SecondaryNodes     []string              `json:"secondaryNodes"`
	CpuCount           int                   `json:"cpuCount"`
	MemoryTotal        int                   `json:"memoryTotal"`
	IsRunning          bool                  `json:"isRunning"`
	OffersVNC          bool                  `json:"offersVnc"`
	Disks              []GntDisk             `json:"disks"`
	Nics               []GntNic              `json:"nics"`
	NicInfo            GntNicInfo            `json:"nicInfo"`
	DiskInfo           GntDiskInfo           `json:"diskInfo"`
	Boot               GntBootSettings       `json:"boot"`
	HypervisorSettings GntHypervisorSettings `json:"hypervisorSettings"`
	// hvparam names explicitly overridden on instance level (vs cluster defaults)
	CustomHvParamNames []string `json:"customHvParamNames"`
	Tags               []string `json:"tags"`
	OS                 string   `json:"OS"`
}

type GntCluster struct {
	Name        string `json:"name"`
	Hostname    string `json:"hostname"`
	Description string `json:"description"`
	Port        int    `json:"port"`
}

type GntNode struct {
	Name                    string `json:"name"`
	MemoryTotal             int    `json:"memoryTotal"`
	MemoryFree              int    `json:"memoryFree"`
	DiskTotal               int    `json:"diskTotal"`
	DiskFree                int    `json:"diskFree"`
	CPUCount                int    `json:"cpuCount"`
	GroupName               string `json:"groupName"`
	PrimaryInstancesCount   int    `json:"primaryInstancesCount"`
	SecondaryInstancesCount int    `json:"secondaryInstancesCount"`
	IsMaster                bool   `json:"isMaster"`
	IsMasterCandidate       bool   `json:"isMasterCandidate"`
	IsMasterCapable         bool   `json:"isMasterCapable"`
	IsDrained               bool   `json:"isDrained"`
	IsOffline               bool   `json:"isOffline"`
	IsVMCapable             bool   `json:"isVmCapable"`
}

type GntNodeWithInstances struct {
	GntNode
	PrimaryInstances   []string `json:"primaryInstances"`
	SecondaryInstances []string `json:"secondaryInstances"`
}

type GntGroup struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

type GntJobLogEntry struct {
	Serial    int    `json:"serial"`
	Message   string `json:"message"`
	StartedAt int    `json:"startedAt"`
}

type GntJob struct {
	ID          int               `json:"id"`
	ClusterName string            `json:"clusterName"`
	Summary     string            `json:"summary"`
	ReceivedAt  int               `json:"receivedAt"`
	StartedAt   int               `json:"startedAt"`
	EndedAt     int               `json:"endedAt"`
	Status      string            `json:"status"`
	Log         *[]GntJobLogEntry `json:"log"`
}

type ClusterResource struct {
	ClusterName string `json:"clusterName"`
	Name        string `json:"name"`
}

type Resource struct {
	Name string `json:"name"`
}

type SearchResults struct {
	Nodes     []ClusterResource `json:"nodes"`
	Instances []ClusterResource `json:"instances"`
	Clusters  []Resource        `json:"clusters"`
}
