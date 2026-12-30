import { render, screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import React from "react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { GntInstance } from "../../api/models";
import JobEventsProvider from "../../providers/JobEventsProvider";
import InstanceDetail from "./InstanceDetail";

const server = setupServer();

// jsdom has no EventSource implementation; the live-update
// subscription is not under test here, so a stub suffices.
class EventSourceStub {
  url: string;
  constructor(url: string) {
    this.url = url;
  }
  addEventListener() {}
  removeEventListener() {}
  close() {}
}
Object.assign(globalThis, { EventSource: EventSourceStub });

beforeAll(() => server.listen());
beforeEach(() => server.resetHandlers());
afterAll(() => server.close());

function createKvmInstance(): GntInstance {
  return {
    name: "testInstance.example.com",
    hypervisor: "kvm",
    isKvm: true,
    primaryNode: "node1",
    secondaryNodes: [],
    cpuCount: 2,
    memoryTotal: 2048,
    isRunning: true,
    offersVnc: true,
    disks: [
      {
        uuid: "disk-uuid",
        name: "disk0",
        capacity: 10240,
        template: "drbd",
      },
    ],
    nics: [
      {
        uuid: "nic-uuid",
        name: "NIC 0",
        mode: "bridged",
        mac: "aa:00:00:d5:7e:29",
        bridge: "gnt-bridge",
        vlan: ".290",
      },
    ],
    nicInfo: {
      nicType: "paravirtual",
      nicTypeFriendly: "VirtIO",
      vhostNet: true,
      vnetHdr: true,
      virtioNetQueues: 2,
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
      securityModel: "none",
      migrationCaps: "postcopy-ram",
      migrationDowntime: 30,
    },
    customHvParamNames: ["cpu_type"],
    tags: [],
    OS: "debootstrap+bullseye",
  };
}

function renderWithInstance(instance: GntInstance) {
  server.use(
    http.get("/api/v1/clusters/testCluster/nodes", () =>
      HttpResponse.json({
        cluster: "testCluster",
        numberOfNodes: 0,
        nodes: [],
      }),
    ),
    http.get("/api/v1/clusters/testCluster/instances/testInstance", () =>
      HttpResponse.json({ instance }),
    ),
  );

  return render(
    <JobEventsProvider>
      <MemoryRouter initialEntries={["/testCluster/instances/testInstance"]}>
        <Routes>
          <Route
            path="/:clusterName/instances/:instanceName"
            element={<InstanceDetail />}
          />
        </Routes>
      </MemoryRouter>
    </JobEventsProvider>,
  );
}

test("renders hypervisor-specific settings for KVM instances", async () => {
  renderWithInstance(createKvmInstance());

  await waitFor(() => {
    expect(screen.getByText("Boot")).toBeInTheDocument();
  });

  expect(screen.getByText("BIOS boot (SeaBIOS)")).toBeInTheDocument();
  expect(screen.getByText("i440fx")).toBeInTheDocument();
  expect(screen.getAllByText("VirtIO").length).toBe(2);
  expect(screen.getByText("vhost-net")).toBeInTheDocument();
  expect(screen.getByText("vnet header")).toBeInTheDocument();
  expect(screen.getByText("Queues")).toBeInTheDocument();
  expect(screen.getByText("Host CPU (passthrough)")).toBeInTheDocument();
  // cpu_type is in customHvParamNames → marker next to the CPU model label
  expect(
    screen
      .getAllByText("CPU model")[0]
      .querySelector('[title="Overridden on instance level"]'),
  ).toBeInTheDocument();
  // migration_caps is not overridden → no marker
  expect(
    screen
      .getAllByText("Live migration capabilities")[0]
      .querySelector('[title="Overridden on instance level"]'),
  ).toBeNull();
  expect(screen.getByText("postcopy-ram")).toBeInTheDocument();
  expect(
    screen.getByText(
      /marks settings overridden on instance level \(cluster default otherwise\)/,
    ),
  ).toBeInTheDocument();
  expect(screen.getByText("30 ms")).toBeInTheDocument();
  expect(screen.getByText("Hypervisor")).toBeInTheDocument();
});

test("renders direct kernel boot details when kernel path is set", async () => {
  const instance = createKvmInstance();
  instance.boot = {
    bootType: "direct_kernel",
    machineType: "i440fx",
    directKernelBoot: true,
    kernelPath: "/boot/vmlinuz",
    initrdPath: "/boot/initrd.img",
    kernelArgs: "ro",
    rootPath: "/dev/vda1",
  };

  renderWithInstance(instance);

  await waitFor(() => {
    expect(screen.getByText("Direct kernel boot (BIOS)")).toBeInTheDocument();
  });

  expect(screen.getByText("/boot/vmlinuz")).toBeInTheDocument();
  expect(screen.getByText("/boot/initrd.img")).toBeInTheDocument();
  expect(screen.getByText("ro")).toBeInTheDocument();
  expect(screen.getByText("/dev/vda1")).toBeInTheDocument();
});

test("omits hypervisor-specific cards for non-KVM instances", async () => {
  const instance = createKvmInstance();
  instance.isKvm = false;
  instance.hypervisor = "fake";

  renderWithInstance(instance);

  await waitFor(() => {
    expect(screen.getByText("Networking")).toBeInTheDocument();
  });

  expect(screen.queryByText("Boot")).not.toBeInTheDocument();
  expect(screen.queryByText("Hypervisor")).not.toBeInTheDocument();
  expect(screen.queryByText("vhost-net")).not.toBeInTheDocument();
  expect(screen.queryByText("Disk type")).not.toBeInTheDocument();
  // legend is gated on KVM too, even though the fixture has overrides
  expect(
    screen.queryByText(
      /marks settings overridden on instance level \(cluster default otherwise\)/,
    ),
  ).not.toBeInTheDocument();
});
