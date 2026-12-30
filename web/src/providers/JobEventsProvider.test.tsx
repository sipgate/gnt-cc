import { act, render, waitFor } from "@testing-library/react";
import React, { ReactElement } from "react";
import JobEventsProvider, { JobEvent, useJobEvents } from "./JobEventsProvider";

type JobEventCallback = (event: JobEvent) => void;

let capturedListener: ((ev: MessageEvent) => void) | null = null;
const closeMock = vi.fn();

class MockEventSource {
  static instances: MockEventSource[] = [];
  url: string;
  constructor(url: string) {
    this.url = url;
    MockEventSource.instances.push(this);
  }
  addEventListener(_type: string, listener: (ev: MessageEvent) => void) {
    capturedListener = listener;
  }
  removeEventListener() {
    capturedListener = null;
  }
  close() {
    closeMock();
  }
}

function makeEvent(overrides: Partial<JobEvent> = {}): JobEvent {
  return {
    clusterName: "c1",
    id: 1,
    status: "running",
    summary: "INSTANCE_STARTUP(homer)",
    receivedAt: 1700000000,
    startedAt: null,
    endedAt: null,
    type: "updated",
    ...overrides,
  };
}

function emitEvent(event: JobEvent) {
  act(() => {
    capturedListener?.({
      data: JSON.stringify(event),
    } as MessageEvent);
  });
}

describe("JobEventsProvider", () => {
  let originalEventSource: typeof EventSource;

  beforeAll(() => {
    originalEventSource = globalThis.EventSource;
    Object.assign(globalThis, { EventSource: MockEventSource });
  });

  afterAll(() => {
    Object.assign(globalThis, { EventSource: originalEventSource });
  });

  beforeEach(() => {
    MockEventSource.instances = [];
    capturedListener = null;
    closeMock.mockClear();
  });

  function Fixture({ onEvent }: { onEvent: JobEventCallback }): ReactElement {
    useJobEvents("c1", onEvent);
    return <span>fixture</span>;
  }

  it("creates a single EventSource per cluster", () => {
    const handler = vi.fn();
    render(
      <JobEventsProvider>
        <Fixture onEvent={handler} />
      </JobEventsProvider>,
    );

    expect(MockEventSource.instances.length).toBe(1);
    expect(MockEventSource.instances[0].url).toContain(
      `clusters=${encodeURIComponent("c1")}`,
    );
  });

  it("shares one EventSource per cluster between subscribers", () => {
    const handler1 = vi.fn();
    const handler2 = vi.fn();

    render(
      <JobEventsProvider>
        <Fixture onEvent={handler1} />
        <Fixture onEvent={handler2} />
      </JobEventsProvider>,
    );

    expect(MockEventSource.instances.length).toBe(1);

    emitEvent(makeEvent());
    expect(handler1).toHaveBeenCalled();
    expect(handler2).toHaveBeenCalled();
  });

  it("closes the EventSource when the last subscriber goes away", async () => {
    const handler = vi.fn();

    const { unmount } = render(
      <JobEventsProvider>
        <Fixture onEvent={handler} />
      </JobEventsProvider>,
    );

    expect(MockEventSource.instances.length).toBe(1);
    unmount();

    await waitFor(() => expect(closeMock).toHaveBeenCalled());
  });

  it("ignores malformed event payloads", () => {
    const handler = vi.fn();
    render(
      <JobEventsProvider>
        <Fixture onEvent={handler} />
      </JobEventsProvider>,
    );

    act(() => {
      capturedListener?.({ data: "not json" } as MessageEvent);
    });

    expect(handler).not.toHaveBeenCalled();
  });

  it("isolates handler errors", () => {
    const handler = vi.fn(() => {
      throw new Error("broken handler");
    });
    const secondHandler = vi.fn();

    function TwoHandlers(): ReactElement {
      useJobEvents("c1", handler);
      useJobEvents("c1", secondHandler);
      return <span>fixture</span>;
    }

    render(
      <JobEventsProvider>
        <TwoHandlers />
      </JobEventsProvider>,
    );

    emitEvent(makeEvent());
    expect(handler).toHaveBeenCalled();
    expect(secondHandler).toHaveBeenCalled();
  });
});
