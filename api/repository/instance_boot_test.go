package repository_test

import (
	"context"
	"testing"

	"gnt-cc/mocking"
	"gnt-cc/model"
	"gnt-cc/rapi_client"
	"gnt-cc/repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func getBootSettings(t *testing.T, body string) model.GntBootSettings {
	t.Helper()
	client := mocking.NewRAPIClient()
	client.On("Get", mock.Anything, mock.Anything).
		Once().Return(rapi_client.Response{Status: 200, Body: body}, nil)
	repo := repository.InstanceRepository{RAPIClient: client}
	result, err := repo.Get(context.Background(), "test", "instance")
	assert.NoError(t, err)
	assert.True(t, result.Found)
	return result.Instance.Boot
}

func TestBootSettingsDefaultsToEmulatedBios_WhenNeitherBootTypeNorKernelPathSet(t *testing.T) {
	boot := getBootSettings(t, `{"hvparams": {}, "beparams": {}, "disk.sizes": [], "nic.uuids": []}`)

	assert.Equal(t, "bios", boot.BootType)
	assert.False(t, boot.DirectKernelBoot)
	assert.Equal(t, "i440fx", boot.MachineType)
}

func TestBootSettingsDerivesDirectKernelBoot_FromKernelPathOnGaneti3(t *testing.T) {
	boot := getBootSettings(t, `{
		"hvparams": {"kernel_path": "/boot/vmlinuz", "initrd_path": "/boot/initrd.img", "kernel_args": "ro", "root_path": "/dev/vda1"},
		"beparams": {}, "disk.sizes": [], "nic.uuids": []
	}`)

	assert.Equal(t, "direct_kernel", boot.BootType)
	assert.True(t, boot.DirectKernelBoot)
	assert.Equal(t, "/boot/vmlinuz", boot.KernelPath)
	assert.Equal(t, "/boot/initrd.img", boot.InitrdPath)
	assert.Equal(t, "ro", boot.KernelArgs)
	assert.Equal(t, "/dev/vda1", boot.RootPath)
}

func TestBootSettingsUsesBootType_WhenPresent(t *testing.T) {
	boot := getBootSettings(t, `{
		"hvparams": {"boot_type": "uefi", "machine_version": "q35"},
		"beparams": {}, "disk.sizes": [], "nic.uuids": []
	}`)

	assert.Equal(t, "uefi", boot.BootType)
	assert.False(t, boot.DirectKernelBoot)
	assert.Equal(t, "q35", boot.MachineType)
}

func TestBootSettingsTakesPrecedenceOverKernelPath(t *testing.T) {
	boot := getBootSettings(t, `{
		"hvparams": {"boot_type": "bios", "kernel_path": "/boot/vmlinuz"},
		"beparams": {}, "disk.sizes": [], "nic.uuids": []
	}`)

	assert.Equal(t, "bios", boot.BootType)
	assert.False(t, boot.DirectKernelBoot)
}

func TestBootSettingsKeepsKernelPathEmpty_WithoutDirectKernelBoot(t *testing.T) {
	boot := getBootSettings(t, `{"hvparams": {}, "beparams": {}, "disk.sizes": [], "nic.uuids": []}`)

	assert.Empty(t, boot.KernelPath)
	assert.Empty(t, boot.InitrdPath)
	assert.Empty(t, boot.KernelArgs)
	assert.Empty(t, boot.RootPath)
}

func TestCustomHvParamNamesIsSortedKeySetOfCustomHvParams(t *testing.T) {
	client := mocking.NewRAPIClient()
	client.On("Get", mock.Anything, mock.Anything).
		Once().Return(rapi_client.Response{Status: 200, Body: `{
			"hvparams": {},
			"custom_hvparams": {"cpu_type": "host", "vhost_net": false, "kernel_args": "ro"},
			"beparams": {}, "disk.sizes": [], "nic.uuids": []
		}`}, nil)
	repo := repository.InstanceRepository{RAPIClient: client}
	result, err := repo.Get(context.Background(), "test", "instance")

	assert.NoError(t, err)
	assert.True(t, result.Found)
	assert.Equal(t, []string{"cpu_type", "kernel_args", "vhost_net"}, result.Instance.CustomHvParamNames)
}

func TestIsKvmInferredFromHvParams_WhenHypervisorFieldIsAbsent(t *testing.T) {
	client := mocking.NewRAPIClient()
	client.On("Get", mock.Anything, mock.Anything).
		Once().Return(rapi_client.Response{Status: 200, Body: `{
			"hvparams": {"vhost_net": true, "cpu_type": "host"},
			"beparams": {}, "disk.sizes": [], "nic.uuids": []
		}`}, nil)
	repo := repository.InstanceRepository{RAPIClient: client}
	result, err := repo.Get(context.Background(), "test", "instance")

	assert.NoError(t, err)
	assert.True(t, result.Found)
	assert.True(t, result.Instance.IsKvm)
}

func TestIsKvmNotInferredForXenHvmStyleHvParams(t *testing.T) {
	// vnc_bind_address also exists on xen-hvm; its presence alone must
	// not mark the instance as KVM
	client := mocking.NewRAPIClient()
	client.On("Get", mock.Anything, mock.Anything).
		Once().Return(rapi_client.Response{Status: 200, Body: `{
			"hvparams": {"vnc_bind_address": "0.0.0.0", "boot_order": "cd", "nic_type": "e1000"},
			"beparams": {}, "disk.sizes": [], "nic.uuids": []
		}`}, nil)
	repo := repository.InstanceRepository{RAPIClient: client}
	result, err := repo.Get(context.Background(), "test", "instance")

	assert.NoError(t, err)
	assert.True(t, result.Found)
	assert.False(t, result.Instance.IsKvm)
}

func TestIsKvmExplicitHypervisorFieldWins(t *testing.T) {
	client := mocking.NewRAPIClient()
	client.On("Get", mock.Anything, mock.Anything).
		Once().Return(rapi_client.Response{Status: 200, Body: `{
			"hypervisor": "xen-pvm",
			"hvparams": {"vhost_net": true},
			"beparams": {}, "disk.sizes": [], "nic.uuids": []
		}`}, nil)
	repo := repository.InstanceRepository{RAPIClient: client}
	result, err := repo.Get(context.Background(), "test", "instance")

	assert.NoError(t, err)
	assert.True(t, result.Found)
	assert.False(t, result.Instance.IsKvm)
}
