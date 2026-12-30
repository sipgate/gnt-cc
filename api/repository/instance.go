package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"gnt-cc/model"
	"gnt-cc/query"
	"gnt-cc/rapi_client"
)

type (
	queryPerformer interface {
		Perform(ctx context.Context, client rapi_client.Client, config query.RequestConfig) ([]query.Resource, error)
	}

	InstanceRepository struct {
		RAPIClient     rapi_client.Client
		QueryPerformer queryPerformer
	}
)

var (
	nicTypeMapping = map[string]string{
		"e1000":       "Intel E1000",
		"i82551":      "Intel 82551",
		"i82559er":    "Intel I82559ER",
		"i82557b":     "Intel I82557B",
		"ne2k_isa":    "NE2000 (ISA)",
		"ne2k_pci":    "NE2000 (PCI)",
		"paravirtual": "VirtIO",
		"pcnet":       "AMD PCnet",
		"rtl8139":     "Realtek RTL8139",
	}
	diskTypeMapping = map[string]string{
		"paravirtual": "VirtIO",
	}
	cpuTypeMapping = map[string]string{
		"host": "Host CPU (passthrough)",
	}
)

func (repo *InstanceRepository) Get(ctx context.Context, clusterName string, instanceName string) (model.InstanceResult, error) {
	slug := fmt.Sprintf("/2/instances/%s", instanceName)
	response, err := repo.RAPIClient.Get(ctx, clusterName, slug)

	if err != nil {
		return model.InstanceResult{}, err
	}

	if response.Status == 404 {
		return model.InstanceResult{
			Found: false,
		}, nil
	}

	var parsedInstance rapiInstanceResponse
	err = json.Unmarshal([]byte(response.Body), &parsedInstance)

	if err != nil {
		return model.InstanceResult{}, err
	}

	hv, err := parsedInstance.typedHvParams()
	if err != nil {
		return model.InstanceResult{}, err
	}

	return model.InstanceResult{
		Found:          true,
		NetworkPort:    parsedInstance.NetworkPort,
		ConsoleUsesTLS: hv.VncTLS,
		Instance: model.GntInstance{
			Name:           parsedInstance.Name,
			Hypervisor:     parsedInstance.Hypervisor,
			IsKvm:          isKvmInstance(parsedInstance.Hypervisor, parsedInstance.RawHvParams),
			PrimaryNode:    parsedInstance.Pnode,
			SecondaryNodes: parsedInstance.Snodes,
			CpuCount:       parsedInstance.BeParams.VCPUs,
			MemoryTotal:    parsedInstance.BeParams.Memory,
			IsRunning:      parsedInstance.OperState,
			OffersVNC:      hv.VncBindAddress != "",
			Disks:          extractDisks(parsedInstance),
			Nics:           extractNics(parsedInstance),
			NicInfo: model.GntNicInfo{
				NicType:         hv.NicType,
				NicTypeFriendly: getNicFriendlyType(hv.NicType),
				VhostNet:        hv.VhostNet,
				VnetHdr:         hv.VnetHdr,
				VirtioNetQueues: hv.VirtioNetQueues,
			},
			DiskInfo: model.GntDiskInfo{
				DiskType:         hv.DiskType,
				DiskTypeFriendly: getDiskFriendlyType(hv.DiskType),
				DiskAio:          hv.DiskAio,
				DiskCache:        hv.DiskCache,
				DiskDiscard:      hv.DiskDiscard,
			},
			Boot:               extractBootSettings(hv),
			HypervisorSettings: extractHypervisorSettings(hv),
			CustomHvParamNames: sortedCustomHvParamNames(parsedInstance.CustomHvParams),
			Tags:               parsedInstance.Tags,
			OS:                 parsedInstance.OS,
		},
	}, nil
}

func (repo *InstanceRepository) GetAll(ctx context.Context, clusterName string) ([]model.GntInstance, error) {
	resources, err := repo.QueryPerformer.Perform(ctx, repo.RAPIClient, query.RequestConfig{
		ClusterName:  clusterName,
		ResourceType: "instance",
		Fields: []string{
			"name",
			"pnode",
			"snodes",
			"beparams",
			"oper_state",
			"hvparams",
		},
	})

	if err != nil {
		return nil, err
	}

	return parseInstanceResourceArray(resources)
}

func (repo *InstanceRepository) GetAllNames(ctx context.Context, clusterName string) ([]string, error) {
	response, err := repo.RAPIClient.Get(ctx, clusterName, "/2/instances")

	if err != nil {
		return nil, err
	}

	var instanceList rapiInstanceNamesResponse
	err = json.Unmarshal([]byte(response.Body), &instanceList)

	if err != nil {
		return nil, err
	}

	instanceNames := make([]string, len(instanceList))
	for i, instance := range instanceList {
		instanceNames[i] = instance.ID
	}

	return instanceNames, nil
}

func parseInstanceResourceArray(resources []query.Resource) ([]model.GntInstance, error) {
	instances := make([]model.GntInstance, len(resources))

	for i, resource := range resources {
		instance, err := parseInstanceResource(resource)

		if err != nil {
			return nil, err
		}

		instances[i] = instance
	}

	return instances, nil
}

func parseInstanceResource(resource query.Resource) (model.GntInstance, error) {
	parsed, err := convertQueryResourceToStruct(resource)

	if err != nil {
		return model.GntInstance{}, err
	}

	return model.GntInstance{
		Name:           parsed.Name,
		PrimaryNode:    parsed.Pnode,
		SecondaryNodes: parsed.Snodes,
		CpuCount:       parsed.BeParams.VCPUs,
		MemoryTotal:    parsed.BeParams.MaxMem,
		IsRunning:      parsed.OperState,
		OffersVNC:      parsed.HvParams.VncBindAddress != "",
	}, nil
}

func convertQueryResourceToStruct(resource query.Resource) (instanceQueryResource, error) {
	var parsed instanceQueryResource
	data, err := json.Marshal(resource)

	if err != nil {
		return parsed, err
	}

	err = json.Unmarshal(data, &parsed)

	return parsed, err
}

func extractDisks(instance rapiInstanceResponse) []model.GntDisk {
	disks := []model.GntDisk{}
	diskNames := instance.DiskNames
	diskSizes := instance.DiskSizes

	for i, uuid := range instance.DiskUuids {
		var name string

		if diskNameAsString, ok := diskNames[i].(string); ok {
			name = diskNameAsString
		} else {
			name = fmt.Sprintf("Disk %d", i)
		}

		disks = append(disks, model.GntDisk{
			Uuid:     uuid,
			Name:     name,
			Template: instance.DiskTemplate,
			Capacity: diskSizes[i],
		})
	}

	return disks
}

func extractNics(instance rapiInstanceResponse) []model.GntNic {
	nics := []model.GntNic{}

	for i, uuid := range instance.NicUuids {
		mode := instance.NicModes[i]
		mac := instance.NicMacs[i]
		vlan := instance.CustomNicParams[i].Vlan
		var name string

		if nicNameAsString, ok := instance.NicNames[i].(string); ok {
			name = nicNameAsString
		} else {
			name = fmt.Sprintf("NIC %d", i)
		}

		bridge := ""
		if nicBridgeAsString, ok := instance.NicBridges[i].(string); ok {
			bridge = nicBridgeAsString
		}

		nics = append(nics, model.GntNic{
			Uuid:   uuid,
			Mode:   mode,
			Mac:    mac,
			Name:   name,
			Bridge: bridge,
			Vlan:   vlan,
		})
	}

	return nics
}

func getNicFriendlyType(nicType string) string {
	friendlyType, ok := nicTypeMapping[nicType]
	if !ok {
		return nicType
	}
	return friendlyType
}

func getDiskFriendlyType(diskType string) string {
	friendlyType, ok := diskTypeMapping[diskType]
	if !ok {
		return diskType
	}
	return friendlyType
}

// extractBootSettings derives the boot configuration from the effective
// hypervisor parameters. Ganeti 4 exposes boot_type; on Ganeti 3 the
// only option is BIOS boot, direct kernel boot being indicated by
// kernel_path being set.
func extractBootSettings(hv hvParams) model.GntBootSettings {
	bootType := hv.BootType

	if bootType == "" {
		if hv.KernelPath != "" {
			bootType = "direct_kernel"
		} else {
			bootType = "bios"
		}
	}

	directKernelBoot := bootType == "direct_kernel" || bootType == "direct_kernel_uefi"

	machineType := hv.MachineVersion
	if machineType == "" {
		// i440fx is the only machine type supported by Ganeti 3.x
		machineType = "i440fx"
	}

	return model.GntBootSettings{
		BootType:         bootType,
		MachineType:      machineType,
		DirectKernelBoot: directKernelBoot,
		KernelPath:       hv.KernelPath,
		InitrdPath:       hv.InitrdPath,
		KernelArgs:       hv.KernelArgs,
		RootPath:         hv.RootPath,
	}
}

func getCPUFriendlyType(cpuType string) string {
	friendlyType, ok := cpuTypeMapping[cpuType]
	if !ok {
		return cpuType
	}
	return friendlyType
}

// Ganeti 3's RAPI instance GET (I_FIELDS) does not include the
// "hypervisor" field; Ganeti 4 does. When it is absent, infer KVM from
// the presence of hvparams that only the KVM hypervisor defines
// (verified against lib/hypervisor/hv_kvm and hv_xen in Ganeti 3.0).
var kvmOnlyHvParams = []string{
	"vhost_net",
	"kvm_path",
	"spice_bind",
	"disk_aio",
	"migration_caps",
	"vnet_hdr",
	"virtio_net_queues",
}

func isKvmInstance(hypervisor string, rawHvParams map[string]interface{}) bool {
	if hypervisor != "" {
		return hypervisor == "kvm"
	}
	for _, param := range kvmOnlyHvParams {
		if _, ok := rawHvParams[param]; ok {
			return true
		}
	}
	return false
}

func sortedCustomHvParamNames(custom map[string]interface{}) []string {
	names := make([]string, 0, len(custom))
	for name := range custom {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func extractHypervisorSettings(hv hvParams) model.GntHypervisorSettings {
	return model.GntHypervisorSettings{
		Acpi:              hv.Acpi,
		CPUType:           hv.CPUType,
		CPUTypeFriendly:   getCPUFriendlyType(hv.CPUType),
		RebootBehavior:    hv.RebootBehavior,
		SerialConsole:     hv.SerialConsole,
		UseChroot:         hv.UseChroot,
		SecurityModel:     hv.SecurityModel,
		SecurityDomain:    hv.SecurityDomain,
		MigrationCaps:     hv.MigrationCaps,
		MigrationDowntime: hv.MigrationDowntime,
	}
}
