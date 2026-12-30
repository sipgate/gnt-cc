import {
  faHdd,
  faMicrochip,
  faNetworkWired,
  faRocket,
} from "@fortawesome/free-solid-svg-icons";
import React, { ReactElement } from "react";
import { useParams } from "react-router-dom";
import { useApi } from "../../api";
import { GntInstance } from "../../api/models";
import ApiDataRenderer from "../../components/ApiDataRenderer/ApiDataRenderer";
import Card from "../../components/Card/Card";
import ContentWrapper from "../../components/ContentWrapper/ContentWrapper";
import InstanceActions from "../../components/InstanceActions/InstanceActions";
import InstanceBanner from "../../components/InstanceBanner/InstanceBanner";
import StatusBadge, {
  BadgeStatus,
} from "../../components/StatusBadge/StatusBadge";
import { useClusterName } from "../../helpers/hooks";
import {
  useJobEvents,
  useVisibleReload,
} from "../../providers/JobEventsProvider";
import { prettyPrintMiB } from "../../helpers/numbers";
import styles from "./InstanceDetail.module.scss";

type InstanceResponse = {
  instance: GntInstance;
};

const bootTypeLabels: Record<string, string> = {
  direct_kernel: "Direct kernel boot (BIOS)",
  direct_kernel_uefi: "Direct kernel boot (UEFI)",
  bios: "BIOS boot (SeaBIOS)",
  uefi: "UEFI boot (OVMF)",
};

const rebootBehaviorLabels: Record<string, string> = {
  reboot: "Reboot",
  destroy: "Power off",
  preserve: "Preserve",
};

function Setting({
  label,
  value,
  overridden = false,
}: {
  label: string;
  value: React.ReactNode;
  overridden?: boolean;
}) {
  return (
    <div className={styles.setting}>
      <span className={styles.settingLabel}>
        {label}
        {overridden && (
          <span
            className={styles.overrideMarker}
            title="Overridden on instance level"
          />
        )}
      </span>
      <span className={styles.settingValue}>{value}</span>
    </div>
  );
}

function EnabledBadge({ enabled }: { enabled: boolean }) {
  return (
    <StatusBadge status={enabled ? BadgeStatus.SUCCESS : undefined}>
      {enabled ? "Enabled" : "Disabled"}
    </StatusBadge>
  );
}

// Ganeti job summaries look like INSTANCE_STARTUP(homer) or
// INSTANCE_MIGRATE(vm.example.com); returns the instance name the job
// touches, or null for non-instance summaries.
export function jobSummaryTarget(summary: string): string | null {
  const matches = summary.match(/[A-Z_]+\((.*)\)/);
  return matches ? matches[1] : null;
}

const InstanceDetail = (): ReactElement => {
  const { instanceName } = useParams<{ instanceName: string }>();
  const clusterName = useClusterName();

  const [apiProps, reload] = useApi<InstanceResponse>(
    `clusters/${clusterName}/instances/${instanceName}`,
  );

  // hot reload: a job whose summary touches this instance (start,
  // shutdown, migrate, ... — from any user) means the shown data is
  // stale. Ganeti puts the instance name in the summary's parentheses;
  // match it exactly so homer does not react to homero's jobs.
  const shortName = (instanceName ?? "").split(".")[0];
  const touchesThisInstance = (summary: string): boolean => {
    const target = jobSummaryTarget(summary);
    return target === instanceName || target === shortName;
  };
  useJobEvents(clusterName, (event) => {
    if (touchesThisInstance(event.summary)) {
      reload();
    }
  });
  useVisibleReload(reload);

  return (
    <ContentWrapper>
      <ApiDataRenderer<InstanceResponse>
        {...apiProps}
        render={({ instance }) => {
          const hostname = instance.name.split(".")[0];
          const { boot, nicInfo, diskInfo, hypervisorSettings } = instance;
          const isKvm = instance.isKvm;
          const overrides = new Set(instance.customHvParamNames);

          return (
            <>
              <header className={styles.header}>
                <h1>{hostname}</h1>
                {instance.isRunning ? (
                  <StatusBadge status={BadgeStatus.SUCCESS}>Online</StatusBadge>
                ) : (
                  <StatusBadge status={BadgeStatus.FAILURE}>
                    Offline
                  </StatusBadge>
                )}

                <InstanceActions
                  clusterName={clusterName}
                  instance={instance}
                />
              </header>

              <InstanceBanner instance={instance} />

              <div className={styles.cards}>
                <Card icon={faNetworkWired} title="Networking">
                  {instance.nics.map(({ name, mode, bridge, mac }) => (
                    <div className={styles.nic} key={name}>
                      <p>
                        <b>{name}</b>
                      </p>
                      <p>
                        {mode}: {mode === "bridged" ? bridge : ""} • {mac}
                      </p>
                    </div>
                  ))}
                  {isKvm && (
                    <div className={styles.settings}>
                      <Setting
                        label="NIC type"
                        overridden={overrides.has("nic_type")}
                        value={nicInfo.nicTypeFriendly}
                      />
                      {nicInfo.nicType === "paravirtual" && (
                        <>
                          <Setting
                            label="vhost-net"
                            overridden={overrides.has("vhost_net")}
                            value={<EnabledBadge enabled={nicInfo.vhostNet} />}
                          />
                          <Setting
                            label="vnet header"
                            overridden={overrides.has("vnet_hdr")}
                            value={<EnabledBadge enabled={nicInfo.vnetHdr} />}
                          />
                          {nicInfo.virtioNetQueues > 1 && (
                            <Setting
                              label="Queues"
                              overridden={overrides.has("virtio_net_queues")}
                              value={nicInfo.virtioNetQueues}
                            />
                          )}
                        </>
                      )}
                    </div>
                  )}
                </Card>
                <Card icon={faHdd} title="Disks">
                  {instance.disks.map(({ name, template, capacity }) => (
                    <div className={styles.disk} key={name}>
                      <p>
                        <b>{name}</b>
                      </p>
                      <p>
                        {template} • {prettyPrintMiB(capacity)}
                      </p>
                    </div>
                  ))}
                  {isKvm && (
                    <div className={styles.settings}>
                      <Setting
                        label="Disk type"
                        overridden={overrides.has("disk_type")}
                        value={diskInfo.diskTypeFriendly}
                      />
                      <Setting
                        label="Cache"
                        value={diskInfo.diskCache}
                        overridden={overrides.has("disk_cache")}
                      />{" "}
                      <Setting
                        label="AIO"
                        value={diskInfo.diskAio}
                        overridden={overrides.has("disk_aio")}
                      />{" "}
                      {diskInfo.diskDiscard !== "" && (
                        <Setting
                          label="Discard"
                          value={diskInfo.diskDiscard}
                          overridden={overrides.has("disk_discard")}
                        />
                      )}
                    </div>
                  )}
                </Card>
                {isKvm && (
                  <Card icon={faRocket} title="Boot">
                    <div className={styles.settings}>
                      <Setting
                        label="Boot type"
                        overridden={overrides.has("boot_type")}
                        value={bootTypeLabels[boot.bootType] ?? boot.bootType}
                      />
                      <Setting
                        label="Machine"
                        value={boot.machineType}
                        overridden={overrides.has("machine_version")}
                      />{" "}
                      {boot.directKernelBoot && (
                        <>
                          <Setting
                            label="Kernel"
                            value={boot.kernelPath}
                            overridden={overrides.has("kernel_path")}
                          />{" "}
                          {boot.initrdPath && (
                            <Setting
                              label="Initrd"
                              value={boot.initrdPath}
                              overridden={overrides.has("initrd_path")}
                            />
                          )}
                          <Setting
                            label="Kernel args"
                            overridden={overrides.has("kernel_args")}
                            value={boot.kernelArgs}
                          />
                          <Setting
                            label="Root device"
                            value={boot.rootPath}
                            overridden={overrides.has("root_path")}
                          />{" "}
                        </>
                      )}
                    </div>
                  </Card>
                )}
                {isKvm && (
                  <Card icon={faMicrochip} title="Hypervisor">
                    <div className={styles.settings}>
                      <Setting
                        label="CPU model"
                        overridden={overrides.has("cpu_type")}
                        value={
                          hypervisorSettings.cpuTypeFriendly ||
                          hypervisorSettings.cpuType
                        }
                      />
                      <Setting
                        label="ACPI"
                        overridden={overrides.has("acpi")}
                        value={
                          <EnabledBadge enabled={hypervisorSettings.acpi} />
                        }
                      />
                      <Setting
                        label="Serial console"
                        overridden={overrides.has("serial_console")}
                        value={
                          <EnabledBadge
                            enabled={hypervisorSettings.serialConsole}
                          />
                        }
                      />
                      <Setting
                        label="Chrooted QEMU"
                        overridden={overrides.has("use_chroot")}
                        value={
                          <EnabledBadge
                            enabled={hypervisorSettings.useChroot}
                          />
                        }
                      />
                      {hypervisorSettings.securityModel &&
                        hypervisorSettings.securityModel !== "none" && (
                          <Setting
                            label="Security"
                            overridden={overrides.has("security_model")}
                            value={`${hypervisorSettings.securityModel} (${hypervisorSettings.securityDomain || "–"})`}
                          />
                        )}
                      {hypervisorSettings.rebootBehavior &&
                        hypervisorSettings.rebootBehavior !== "reboot" && (
                          <Setting
                            label="Reboot behavior"
                            overridden={overrides.has("reboot_behavior")}
                            value={
                              rebootBehaviorLabels[
                                hypervisorSettings.rebootBehavior
                              ] ?? hypervisorSettings.rebootBehavior
                            }
                          />
                        )}
                      <Setting
                        label="Live migration capabilities"
                        overridden={overrides.has("migration_caps")}
                        value={
                          hypervisorSettings.migrationCaps || "unrestricted"
                        }
                      />
                      {hypervisorSettings.migrationDowntime > 0 && (
                        <Setting
                          label="Max downtime"
                          overridden={overrides.has("migration_downtime")}
                          value={`${hypervisorSettings.migrationDowntime} ms`}
                        />
                      )}
                    </div>
                  </Card>
                )}
              </div>
              {isKvm && overrides.size > 0 && (
                <p className={styles.overrideLegend}>
                  <span className={styles.overrideMarker} /> marks settings
                  overridden on instance level (cluster default otherwise)
                </p>
              )}
            </>
          );
        }}
      />
    </ContentWrapper>
  );
};

export default InstanceDetail;
