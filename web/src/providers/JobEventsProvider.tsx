import React, {
  PropsWithChildren,
  ReactElement,
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
} from "react";
import { buildApiUrl } from "../api";

export type JobEventType = "added" | "updated" | "removed";

export type JobEvent = {
  clusterName: string;
  id: number;
  status: string;
  summary: string;
  receivedAt: number;
  startedAt: number | null;
  endedAt: number | null;
  type: JobEventType;
};

type JobEventHandler = (event: JobEvent) => void;

type JobEventsContextValue = {
  // Registers a handler for job events of the given cluster and returns
  // an unsubscribe function.
  subscribe: (clusterName: string, handler: JobEventHandler) => () => void;
};

export const JobEventsContext = createContext<JobEventsContextValue>({
  subscribe: () => () => {
    throw new Error("JobEventsProvider is missing");
  },
});

// One EventSource per cluster for the whole app, refcounted across all
// subscribers (JobWatcher, jobs page, instance detail, ...). The server
// starts/stops polling the cluster's RAPI based on this connection.
function JobEventsProvider({
  children,
}: PropsWithChildren<unknown>): ReactElement {
  // cluster -> set of handlers
  const handlers = useRef(new Map<string, Set<JobEventHandler>>());
  // cluster -> EventSource, created lazily, dropped with last handler
  const sources = useRef(new Map<string, EventSource>());

  const deliver = useCallback((event: JobEvent) => {
    const clusterHandlers = handlers.current.get(event.clusterName);
    if (!clusterHandlers) {
      return;
    }
    for (const handler of clusterHandlers) {
      try {
        handler(event);
      } catch {
        // a broken handler must not break the others
      }
    }
  }, []);

  const subscribe = useCallback(
    (clusterName: string, handler: JobEventHandler) => {
      const clusterHandlers =
        handlers.current.get(clusterName) ?? new Set<JobEventHandler>();
      const isFirst = clusterHandlers.size === 0;
      clusterHandlers.add(handler);
      handlers.current.set(clusterName, clusterHandlers);

      if (isFirst) {
        const url = buildApiUrl(
          `events?clusters=${encodeURIComponent(clusterName)}`,
        );
        const source = new EventSource(url, { withCredentials: true });
        const listener = (ev: MessageEvent) => {
          try {
            deliver(JSON.parse(ev.data) as JobEvent);
          } catch {
            // malformed event: ignore
          }
        };
        source.addEventListener("job", listener as EventListener);
        sources.current.set(clusterName, source);
      }

      return () => {
        const current = handlers.current.get(clusterName);
        if (!current) {
          return;
        }
        current.delete(handler);
        if (current.size === 0) {
          handlers.current.delete(clusterName);
          const source = sources.current.get(clusterName);
          if (source) {
            source.close();
            sources.current.delete(clusterName);
          }
        }
      };
    },
    [deliver],
  );

  // close everything on unmount (logout, hot module replacement)
  useEffect(() => {
    const sourcesToClose = sources.current;
    const handlersToClear = handlers.current;
    return () => {
      for (const source of sourcesToClose.values()) {
        source.close();
      }
      sourcesToClose.clear();
      handlersToClear.clear();
    };
  }, []);

  const value = useMemo(() => ({ subscribe }), [subscribe]);

  return (
    <JobEventsContext.Provider value={value}>
      {children}
    </JobEventsContext.Provider>
  );
}

export default JobEventsProvider;

export function useJobEvents(
  clusterName: string,
  onEvent: JobEventHandler,
): void {
  const { subscribe } = useContext(JobEventsContext);
  const handlerRef = useRef(onEvent);

  useEffect(() => {
    handlerRef.current = onEvent;
  }, [onEvent]);

  useEffect(() => {
    const handler = (event: JobEvent) => handlerRef.current(event);
    return subscribe(clusterName, handler);
  }, [clusterName, subscribe]);
}

// Refetches when the tab becomes visible again. SSE events keep being
// delivered to hidden tabs, but pages that batch data (e.g. the jobs
// list) skip applying them while hidden and reload instead.
export function useVisibleReload(reload: () => void): void {
  const reloadRef = useRef(reload);

  useEffect(() => {
    reloadRef.current = reload;
  }, [reload]);

  useEffect(() => {
    const listener = () => {
      if (document.visibilityState === "visible") {
        reloadRef.current();
      }
    };
    document.addEventListener("visibilitychange", listener);
    return () => {
      document.removeEventListener("visibilitychange", listener);
    };
  }, []);
}
