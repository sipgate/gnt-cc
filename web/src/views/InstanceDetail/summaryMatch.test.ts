import { jobSummaryTarget } from "./InstanceDetail";

describe("jobSummaryTarget", () => {
  it("extracts the instance name from an instance job", () => {
    expect(jobSummaryTarget("INSTANCE_STARTUP(homer)")).toBe("homer");
  });

  it("extracts FQDN instance names", () => {
    expect(jobSummaryTarget("INSTANCE_MIGRATE(vm.example.com)")).toBe(
      "vm.example.com",
    );
  });

  it("returns null for cluster-level jobs", () => {
    expect(jobSummaryTarget("CLUSTER_POST_INIT")).toBeNull();
    expect(jobSummaryTarget("NODE_ADD(node2)")).toBe("node2");
  });

  it("does not confuse prefix-colliding instances", () => {
    // homer's page must not react to homero's jobs: the target is the
    // exact parenthesized argument, never a substring
    expect(jobSummaryTarget("INSTANCE_STARTUP(homero)")).toBe("homero");
    expect(jobSummaryTarget("INSTANCE_STARTUP(homero)")).not.toBe("homer");
  });

  it("returns null for empty or malformed summaries", () => {
    expect(jobSummaryTarget("")).toBeNull();
    expect(jobSummaryTarget("no parentheses here")).toBeNull();
  });
});
