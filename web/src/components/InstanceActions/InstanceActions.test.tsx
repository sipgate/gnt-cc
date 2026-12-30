import React from "react";
import {
  findByText as findByTextGlobal,
  fireEvent,
  Matcher,
  render,
  waitFor,
} from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import InstanceActions from "./InstanceActions";
import { GntDisk, GntInstance, GntNode } from "../../api/models";
import JobWatchContext from "../../contexts/JobWatchContext";

type Actions = "failover" | "migrate" | "start" | "restart" | "shutdown";

const jobIds: Record<Actions, number> = {
  failover: 421,
  migrate: 422,
  start: 423,
  restart: 424,
  shutdown: 425,
};

const shutdownRequests: { timeout?: number }[] = [];

function createMockNode(name: string): GntNode {
  return {
    name,
    memoryFree: 1024,
    memoryTotal: 2048,
    diskTotal: 1024,
    diskFree: 512,
    cpuCount: 4,
    primaryInstancesCount: 1,
    secondaryInstancesCount: 0,
    isMaster: name === "node1",
    isMasterCandidate: true,
    isMasterCapable: true,
    isDrained: false,
    isOffline: false,
    isVmCapable: true,
    groupName: "group",
  };
}

function createMockDisk(template: string): GntDisk {
  return {
    uuid: "disk-uuid",
    name: "disk0",
    capacity: 10240,
    template,
  };
}

const server = setupServer(
  http.get("/api/v1/clusters/testClusterName/nodes", () => {
    return HttpResponse.json({
      cluster: "testClusterName",
      numberOfNodes: 2,
      nodes: [createMockNode("node1"), createMockNode("node2")],
    });
  }),
  http.post(
    "/api/v1/clusters/testClusterName/instances/testInstance/:action",
    async ({ params, request }) => {
      const jobId = jobIds[params.action as Actions];

      if (!jobId) {
        return new HttpResponse("invalid action", { status: 400 });
      }

      if (params.action === "shutdown") {
        const body = (await request.json().catch(() => null)) as {
          timeout?: number;
        } | null;
        shutdownRequests.push({ timeout: body?.timeout });
      }

      return HttpResponse.json({ jobId });
    },
  ),
);

beforeAll(() => server.listen());
beforeEach(() => {
  shutdownRequests.length = 0;
});
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function createMockInstance(overrideParams: Partial<GntInstance>): GntInstance {
  return {
    name: "testInstance",
    hypervisor: "kvm",
    isKvm: true,
    cpuCount: 1,
    disks: [createMockDisk("drbd")],
    isRunning: true,
    memoryTotal: 1024,
    nics: [],
    nicInfo: {
      nicTypeFriendly: "Realtek RTL8139",
      nicType: "rtl8139",
      vhostNet: true,
      vnetHdr: true,
      virtioNetQueues: 1,
    },
    diskInfo: {
      diskType: "paravirtual",
      diskTypeFriendly: "VirtIO",
      diskAio: "native",
      diskCache: "none",
      diskDiscard: "ignore",
    },
    boot: {
      bootType: "bios",
      machineType: "i440fx",
      directKernelBoot: false,
    },
    hypervisorSettings: {
      acpi: true,
      cpuType: "host",
      cpuTypeFriendly: "Host CPU (passthrough)",
      rebootBehavior: "reboot",
      serialConsole: false,
      useChroot: false,
      migrationDowntime: 0,
    },
    customHvParamNames: [],
    offersVnc: false,
    primaryNode: "node1",
    secondaryNodes: [],
    tags: [],
    OS: "noop",
    ...overrideParams,
  };
}

function renderComponent(instance: GntInstance) {
  const mockTrackJob = vi.fn();

  const view = render(
    <JobWatchContext.Provider
      value={{
        trackedJobs: [],
        trackJob: mockTrackJob,
        untrackJob: vi.fn(),
      }}
    >
      <InstanceActions clusterName="testClusterName" instance={instance} />
    </JobWatchContext.Provider>,
  );

  return { ...view, mockTrackJob };
}

test.each<[Actions, Matcher, GntInstance]>([
  ["failover", /^failover$/i, createMockInstance({ isRunning: true })],
  ["migrate", /^migrate$/i, createMockInstance({ isRunning: true })],
  ["start", /^start$/i, createMockInstance({ isRunning: false })],
  ["restart", /^restart$/i, createMockInstance({ isRunning: true })],
])(
  "%s action button triggers corresponding action",
  async (name: Actions, matcher: Matcher, instance: GntInstance) => {
    const { mockTrackJob, findByText, findAllByText, findByRole } =
      renderComponent(instance);

    const button = await findByText(matcher);

    fireEvent.click(button);

    const dialog = await findByRole("dialog");
    const confirmButton = await findByTextGlobal(dialog, matcher);

    fireEvent.click(confirmButton);

    await waitFor(() => {
      expect(mockTrackJob).toHaveBeenCalledWith({
        clusterName: "testClusterName",
        id: jobIds[name],
      });
    });
  },
);

test("shutdown via dropdown sends no timeout by default", async () => {
  const { mockTrackJob, findByText, findAllByText, findByRole } =
    renderComponent(createMockInstance({ isRunning: true }));

  fireEvent.click((await findAllByText(/^shutdown$/i))[0]);
  fireEvent.click((await findAllByText(/^shutdown$/i)).at(-1)!);

  const dialog = await findByRole("dialog");
  fireEvent.click(await findByTextGlobal(dialog, /^shutdown$/i));

  await waitFor(() => {
    expect(mockTrackJob).toHaveBeenCalledWith({
      clusterName: "testClusterName",
      id: jobIds.shutdown,
    });
  });
  expect(shutdownRequests).toEqual([{}]);
});

test("kill via dropdown sends timeout 0", async () => {
  const { mockTrackJob, findByText, findAllByText, findByRole } =
    renderComponent(createMockInstance({ isRunning: true }));

  fireEvent.click((await findAllByText(/^shutdown$/i))[0]);
  fireEvent.click(await findByText(/^kill$/i));

  const dialog = await findByRole("dialog");
  fireEvent.click(await findByTextGlobal(dialog, /^kill$/i));

  await waitFor(() => {
    expect(mockTrackJob).toHaveBeenCalledWith({
      clusterName: "testClusterName",
      id: jobIds.shutdown,
    });
  });
  expect(shutdownRequests).toEqual([{ timeout: 0 }]);
});

test("shutdown with custom timeout sends the entered timeout", async () => {
  const { mockTrackJob, findByText, findAllByText, findByRole } =
    renderComponent(createMockInstance({ isRunning: true }));

  fireEvent.click((await findAllByText(/^shutdown$/i))[0]);
  fireEvent.click((await findAllByText(/^shutdown$/i)).at(-1)!);

  const dialog = await findByRole("dialog");
  // timeout input is hidden behind the collapsed "Adjust shutdown timeout"
  // disclosure; it must not be visible by default
  expect(dialog.querySelector("input[name='timeout']")).toBeNull();

  fireEvent.click(await findByTextGlobal(dialog, /adjust shutdown timeout/i));

  fireEvent.click(await findByTextGlobal(dialog, /custom timeout/i));

  const input = await waitFor(() => {
    const el = dialog.querySelector("input[name='timeout']");
    expect(el).not.toBeNull();
    return el as HTMLInputElement;
  });

  fireEvent.change(input, { target: { value: "300" } });
  fireEvent.click(await findByTextGlobal(dialog, /^shutdown$/i));

  await waitFor(() => {
    expect(mockTrackJob).toHaveBeenCalledWith({
      clusterName: "testClusterName",
      id: jobIds.shutdown,
    });
  });
  expect(shutdownRequests).toEqual([{ timeout: 300 }]);
});

test("migrate button is hidden for non-migratable disk templates", async () => {
  const { queryByText } = renderComponent(
    createMockInstance({ disks: [createMockDisk("plain")] }),
  );

  await waitFor(() => {
    expect(queryByText(/^migrate$/i)).toBeNull();
  });
});

test("failover button is hidden on single-node clusters", async () => {
  server.use(
    http.get("/api/v1/clusters/testClusterName/nodes", () => {
      return HttpResponse.json({
        cluster: "testClusterName",
        numberOfNodes: 1,
        nodes: [createMockNode("node1")],
      });
    }),
  );

  const { queryByText } = renderComponent(createMockInstance({}));

  await waitFor(() => {
    expect(queryByText(/^failover$/i)).toBeNull();
    expect(queryByText(/^migrate$/i)).toBeNull();
  });
});

test("failover button is hidden when the second node is drained or offline", async () => {
  const nodes: GntNode[] = [createMockNode("node1"), createMockNode("node2")];

  for (const drained of [true, false]) {
    server.use(
      http.get("/api/v1/clusters/testClusterName/nodes", () => {
        return HttpResponse.json({
          cluster: "testClusterName",
          numberOfNodes: 2,
          nodes: [
            nodes[0],
            { ...nodes[1], isDrained: drained, isOffline: !drained },
          ],
        });
      }),
    );

    const { queryByText } = renderComponent(createMockInstance({}));

    await waitFor(() => {
      expect(queryByText(/^failover$/i)).toBeNull();
      expect(queryByText(/^migrate$/i)).toBeNull();
    });
  }
});

test("custom timeout does not leak into a reopened shutdown modal", async () => {
  const { findByText, findAllByText, findByRole } = renderComponent(
    createMockInstance({ isRunning: true }),
  );

  // first shutdown: opt into a custom timeout and confirm
  fireEvent.click((await findAllByText(/^shutdown$/i))[0]);
  fireEvent.click((await findAllByText(/^shutdown$/i)).at(-1)!);

  let dialog = await findByRole("dialog");
  fireEvent.click(await findByTextGlobal(dialog, /adjust shutdown timeout/i));
  fireEvent.click(await findByTextGlobal(dialog, /custom timeout/i));
  const input = (await waitFor(() => {
    const el = dialog.querySelector("input[name='timeout']");
    expect(el).not.toBeNull();
    return el as HTMLInputElement;
  }))!;
  fireEvent.change(input, { target: { value: "300" } });
  fireEvent.click(await findByTextGlobal(dialog, /^shutdown$/i));
  await waitFor(() => {
    expect(shutdownRequests).toEqual([{ timeout: 300 }]);
  });
  fireEvent.click(await findByTextGlobal(dialog, /^cancel$/i));

  // second shutdown: the checkbox must be unticked again (no body sent)
  fireEvent.click((await findAllByText(/^shutdown$/i))[0]);
  fireEvent.click((await findAllByText(/^shutdown$/i)).at(-1)!);

  dialog = await findByRole("dialog");
  const checkbox = await findByTextGlobal(dialog, /custom timeout/i).then(() =>
    dialog.querySelector("details input[type=checkbox]")!,
  );
  expect((checkbox as HTMLInputElement).checked).toBe(false);

  fireEvent.click(await findByTextGlobal(dialog, /^shutdown$/i));
  await waitFor(() => {
    expect(shutdownRequests).toEqual([{ timeout: 300 }, {}]);
  });
});
