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
import { GntInstance } from "../../api/models";
import JobWatchContext from "../../contexts/JobWatchContext";

type Actions = "failover" | "migrate" | "start" | "restart" | "shutdown";

const jobIds: Record<Actions, number> = {
  failover: 421,
  migrate: 422,
  start: 423,
  restart: 424,
  shutdown: 425,
};

const server = setupServer(
  http.post(
    "/api/v1/clusters/testClusterName/instances/testInstance/:action",
    ({ params }) => {
      const jobId = jobIds[params.action as Actions];

      if (!jobId) {
        return new HttpResponse("invalid action", { status: 400 });
      }

      return HttpResponse.json({ jobId });
    },
  ),
);

beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

function createMockInstance(overrideParams: Partial<GntInstance>): GntInstance {
  return {
    name: "testInstance",
    cpuCount: 1,
    disks: [],
    isRunning: true,
    memoryTotal: 1024,
    nics: [],
    nicInfo: {
      nicTypeFriendly: "Realtek RTL8139",
      nicType: "rtl8139",
    },
    offersVnc: false,
    primaryNode: "",
    secondaryNodes: [],
    tags: [],
    OS: "noop",
    ...overrideParams,
  };
}

test.each<[Actions, Matcher, GntInstance]>([
  ["failover", /^failover$/i, createMockInstance({ isRunning: true })],
  ["migrate", /^migrate$/i, createMockInstance({ isRunning: true })],
  ["start", /^start$/i, createMockInstance({ isRunning: false })],
  ["restart", /^restart$/i, createMockInstance({ isRunning: true })],
  ["shutdown", /^shutdown$/i, createMockInstance({ isRunning: true })],
])(
  "%s action button triggers corresponding action",
  async (name: Actions, matcher: Matcher, instance: GntInstance) => {
    const mockTrackJob = vi.fn();

    const { findByText, findByRole } = render(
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
