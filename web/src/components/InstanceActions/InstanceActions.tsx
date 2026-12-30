import { faChevronDown, faTerminal } from "@fortawesome/free-solid-svg-icons";
import React, { ReactElement, useContext, useState } from "react";
import { HttpMethod, useApi } from "../../api";
import { GntInstance, GntNode, JobIdResponse } from "../../api/models";
import JobWatchContext from "../../contexts/JobWatchContext";
import Button from "../Button/Button";
import Dropdown, { Alignment } from "../Dropdown/Dropdown";
import InstanceActionConfirmationModal from "../InstanceActionConfirmationModal/InstanceActionConfirmationModal";
import PrefixLink from "../PrefixLink";
import styles from "./InstanceActions.module.scss";

type Props = {
  clusterName: string;
  instance: GntInstance;
};

// Disk templates that store their data locally on exactly one node and can
// therefore never be live-migrated (everything else sits on shared storage).
const NON_MIGRATABLE_DISK_TEMPLATES = ["plain", "file"];

type AllNodesResponse = {
  numberOfNodes: number;
  nodes: GntNode[];
};

function supportsLiveMigration(instance: GntInstance): boolean {
  return instance.disks.every(
    (disk) => !NON_MIGRATABLE_DISK_TEMPLATES.includes(disk.template),
  );
}

function useInstanceAction(
  clusterName: string,
  instanceName: string,
  action: string,
) {
  const [, execute] = useApi<JobIdResponse>(
    {
      slug: `/clusters/${clusterName}/instances/${instanceName}/${action}`,
      method: HttpMethod.Post,
    },
    {
      manual: true,
    },
  );

  return (body?: string) => execute(body ? { body } : undefined);
}

type InstanceAction = "start" | "failover" | "migrate" | "restart" | "shutdown";

type ConfirmationState = {
  action: InstanceAction;
  label: string;
  description: string;
  // undefined: no timeout parameter is sent.
  // number: this exact timeout is sent (0 = kill the hypervisor process).
  timeout?: number;
};

function InstanceActions({ clusterName, instance }: Props): ReactElement {
  const [confirmationState, setConfirmationState] =
    useState<ConfirmationState | null>(null);
  const [customTimeout, setCustomTimeout] = useState("120");
  const [sendTimeout, setSendTimeout] = useState(false);

  const { trackJob } = useContext(JobWatchContext);

  const [nodesResponse] = useApi<AllNodesResponse>(
    `/clusters/${clusterName}/nodes`,
  );
  // Only nodes that could actually take the instance count towards the gate;
  // a drained/offline node as the sole "second" node would make failover
  // or migrate show but always fail.
  const availableNodes = (nodesResponse.data?.nodes ?? []).filter(
    (node) => !node.isOffline && !node.isDrained && node.isVmCapable,
  );
  const hasMultipleNodes = availableNodes.length > 1;
  const canMigrate =
    instance.isRunning && hasMultipleNodes && supportsLiveMigration(instance);

  const executeStart = useInstanceAction(clusterName, instance.name, "start");
  const executeMigrate = useInstanceAction(
    clusterName,
    instance.name,
    "migrate",
  );
  const executeFailover = useInstanceAction(
    clusterName,
    instance.name,
    "failover",
  );
  const executeRestart = useInstanceAction(
    clusterName,
    instance.name,
    "restart",
  );
  const executeShutdown = useInstanceAction(
    clusterName,
    instance.name,
    "shutdown",
  );

  function createExecutor(
    action: (body?: string) => Promise<string | JobIdResponse>,
    body?: string,
  ) {
    return async () => {
      const response = await action(body);

      if (typeof response === "string") {
        alert(`An error occured: ${response}`);
      } else {
        trackJob({ clusterName, id: response.jobId });
      }
    };
  }

  function onAction(
    action: InstanceAction,
    label: string,
    description: string,
    timeout?: number,
  ) {
    setConfirmationState({
      action,
      label,
      description,
      timeout,
    });
  }

  async function onActionConfirmed() {
    if (confirmationState === null) {
      return;
    }

    let body: string | undefined;

    if (confirmationState.action === "shutdown") {
      if (confirmationState.timeout !== undefined) {
        // fixed timeout (kill = 0)
        body = JSON.stringify({ timeout: confirmationState.timeout });
      } else if (sendTimeout) {
        const parsedTimeout = parseInt(customTimeout, 10);

        if (isNaN(parsedTimeout) || parsedTimeout < 0) {
          return;
        }

        body = JSON.stringify({ timeout: parsedTimeout });
      }
    }

    const executors: Record<
      InstanceAction,
      () => Promise<string | JobIdResponse>
    > = {
      start: executeStart,
      migrate: executeMigrate,
      failover: executeFailover,
      restart: executeRestart,
      shutdown: executeShutdown,
    };

    await createExecutor(executors[confirmationState.action], body)();
  }

  return (
    <>
      <section className={styles.wrapper}>
        {hasMultipleNodes && (
          <Button
            onClick={() =>
              onAction(
                "failover",
                "failover",
                "This will STOP the instance, move it to another node and start it there again. If it is currently running, it will be shut down uncleanly.",
              )
            }
            label="Failover"
          />
        )}
        {!instance.isRunning && (
          <Button
            onClick={() => onAction("start", "start", "")}
            label="Start"
          />
        )}
        {instance.isRunning && canMigrate && (
          <Button
            onClick={() =>
              onAction(
                "migrate",
                "migrate",
                "The instance will be live-migrated to another node without interruption.",
              )
            }
            label="Migrate"
          />
        )}
        {instance.isRunning && (
          <Button
            onClick={() => onAction("restart", "restart", "")}
            label="Restart"
          />
        )}
        {instance.isRunning && (
          <Dropdown
            label="Shutdown"
            icon={faChevronDown}
            align={Alignment.RIGHT}
            buttonStyle
          >
            <div
              className={styles.dropdownOption}
              onClick={() =>
                onAction(
                  "shutdown",
                  "shutdown",
                  "The instance will be asked to shut itself down. If it does not finish within the shutdown timeout, Ganeti kills it.",
                )
              }
            >
              Shutdown
            </div>
            <div
              className={styles.dropdownOption}
              onClick={() =>
                onAction(
                  "shutdown",
                  "kill",
                  "The instance's process will be killed immediately. This is a hard power-off: unsaved data will be lost.",
                  0,
                )
              }
            >
              Kill
            </div>
          </Dropdown>
        )}

        {instance.offersVnc && (
          <PrefixLink to={`/instances/${instance.name}/console`}>
            <Button label="Open Console" icon={faTerminal} />
          </PrefixLink>
        )}
      </section>
      <InstanceActionConfirmationModal
        isVisible={confirmationState !== null}
        onHide={() => {
          setConfirmationState(null);
          // don't leak a previously-ticked custom timeout into the next modal
          setSendTimeout(false);
          setCustomTimeout("120");
        }}
        onConfirm={onActionConfirmed}
        actionName={confirmationState?.label || ""}
        description={confirmationState?.description || ""}
        showTimeoutOption={
          confirmationState?.action === "shutdown" &&
          confirmationState?.timeout === undefined
        }
        timeoutValue={customTimeout}
        onTimeoutValueChange={setCustomTimeout}
        sendTimeout={sendTimeout}
        onSendTimeoutChange={setSendTimeout}
        instanceName={instance.name}
      />
    </>
  );
}

export default InstanceActions;
