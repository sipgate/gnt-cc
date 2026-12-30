export type GntDisk = {
  uuid: string;
  name: string;
  capacity: number;
  template: string;
};

export type GntNic = {
  uuid: string;
  name: string;
  mode: string;
  bridge: string;
  mac: string;
  vlan: string;
};

export type GntNicInfo = {
  nicType: string;
  nicTypeFriendly: string;
  vhostNet: boolean;
  vnetHdr: boolean;
  virtioNetQueues: number;
};

export type GntDiskInfo = {
  diskType: string;
  diskTypeFriendly: string;
  diskAio: string;
  diskCache: string;
  diskDiscard: string;
};

export type GntBootSettings = {
  bootType: string;
  machineType: string;
  directKernelBoot: boolean;
  kernelPath?: string;
  initrdPath?: string;
  kernelArgs?: string;
  rootPath?: string;
};

export type GntHypervisorSettings = {
  acpi: boolean;
  cpuType?: string;
  cpuTypeFriendly?: string;
  rebootBehavior?: string;
  serialConsole: boolean;
  useChroot: boolean;
  securityModel?: string;
  securityDomain?: string;
  migrationCaps?: string;
  migrationDowntime: number;
};

export type GntInstance = {
  name: string;
  hypervisor: string;
  isKvm: boolean;
  primaryNode: string;
  secondaryNodes: string[];
  cpuCount: number;
  memoryTotal: number;
  isRunning: boolean;
  offersVnc: boolean;
  disks: GntDisk[];
  nics: GntNic[];
  nicInfo: GntNicInfo;
  diskInfo: GntDiskInfo;
  boot: GntBootSettings;
  hypervisorSettings: GntHypervisorSettings;
  customHvParamNames: string[];
  tags: string[];
  OS: string;
};

export type GntNode = {
  name: string;
  memoryFree: number;
  memoryTotal: number;
  diskTotal: number;
  diskFree: number;
  cpuCount: number;
  primaryInstancesCount: number;
  secondaryInstancesCount: number;
  isMaster: boolean;
  isMasterCandidate: boolean;
  isMasterCapable: boolean;
  isDrained: boolean;
  isOffline: boolean;
  isVmCapable: boolean;
  groupName: string;
};

export type GntCluster = {
  name: string;
  hostname: string;
  description: string;
  port: number;
};

export type GntJob = {
  id: number;
  clusterName: string;
  summary: string;
  receivedAt: number;
  startedAt: number;
  endedAt: number;
  status: string;
};

export type GntJobLogEntry = {
  serial: number;
  message: string;
  startedAt: number;
};

export type GntJobWithLog = GntJob & {
  log: GntJobLogEntry[];
};

export type JobIdResponse = {
  jobId: number;
};
