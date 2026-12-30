import { GntJob } from "../../api/models";
import { applyEvent } from "./Jobs";

function job(id: number, status = "success"): GntJob {
  return {
    id,
    clusterName: "c1",
    summary: `INSTANCE_CREATE(vm${id})`,
    receivedAt: 1700000000,
    startedAt: 1700000001,
    endedAt: 1700000002,
    status,
  };
}

describe("applyEvent", () => {
  it("adds a new job sorted to the top by id", () => {
    const result = applyEvent([job(3), job(1)], {
      id: 2,
      type: "added",
      status: "running",
      summary: "INSTANCE_STARTUP(vm2)",
      receivedAt: 1700000000,
      startedAt: null,
      endedAt: null,
    });

    expect(result?.map((job) => job.id)).toEqual([3, 2, 1]);
    expect(result?.[1].status).toBe("running");
  });

  it("updates an existing job in place", () => {
    const result = applyEvent([job(1), job(2)], {
      id: 2,
      type: "updated",
      status: "success",
      summary: "INSTANCE_STARTUP(vm2)",
      receivedAt: 1700000000,
      startedAt: 1,
      endedAt: 2,
    });

    expect(result?.map((job) => job.id)).toEqual([1, 2]);
    expect(result?.[1].status).toBe("success");
    expect(result?.[1].endedAt).toBe(2);
  });

  it("removes a job", () => {
    const result = applyEvent([job(1), job(2)], {
      id: 1,
      type: "removed",
      status: "",
      summary: "",
      receivedAt: 0,
      startedAt: null,
      endedAt: null,
    });

    expect(result?.map((job) => job.id)).toEqual([2]);
  });

  it("falls back to a refetch when a new job has no summary", () => {
    const result = applyEvent([job(1)], {
      id: 2,
      type: "added",
      status: "running",
      summary: "",
      receivedAt: 0,
      startedAt: null,
      endedAt: null,
    });

    expect(result).toBeNull();
  });

  it("treats an added event for a known id as an update", () => {
    const result = applyEvent([job(1, "running")], {
      id: 1,
      type: "added",
      status: "success",
      summary: "INSTANCE_STARTUP(vm1)",
      receivedAt: 0,
      startedAt: null,
      endedAt: null,
    });

    expect(result?.length).toBe(1);
    expect(result?.[0].status).toBe("success");
  });
});

describe("applyEvent preserves timestamps from sparse update events", () => {
  it("does not overwrite timestamps when the update event carries none (waiter events)", () => {
    // the RAPI wait endpoint returns only id/status/summary; a terminal
    // update arriving that way must not zero out the row's timestamps
    const running = { ...job(7, "running"), startedAt: 1798633014 };
    const result = applyEvent([running], {
      id: 7,
      type: "updated",
      status: "success",
      summary: "",
      receivedAt: 0,
      startedAt: null,
      endedAt: null,
    });

    expect(result?.[0].status).toBe("success");
    expect(result?.[0].receivedAt).toBe(1700000000);
    expect(result?.[0].startedAt).toBe(1798633014);
    expect(result?.[0].endedAt).toBe(1700000002);
  });

  it("does overwrite timestamps when the update event carries them", () => {
    const result = applyEvent([job(7, "running")], {
      id: 7,
      type: "updated",
      status: "success",
      summary: "INSTANCE_MIGRATE(vm7)",
      receivedAt: 111,
      startedAt: 222,
      endedAt: 333,
    });

    expect(result?.[0].receivedAt).toBe(111);
    expect(result?.[0].startedAt).toBe(222);
    expect(result?.[0].endedAt).toBe(333);
  });
});
