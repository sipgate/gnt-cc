import { faRedoAlt } from "@fortawesome/free-solid-svg-icons";
import React, { ReactElement, useCallback, useState } from "react";
import { useApi } from "../../api";
import { GntJob } from "../../api/models";
import ApiDataRenderer from "../../components/ApiDataRenderer/ApiDataRenderer";
import Button from "../../components/Button/Button";
import ContentWrapper from "../../components/ContentWrapper/ContentWrapper";
import JobList from "../../components/JobList/JobList";
import { useClusterName } from "../../helpers/hooks";
import {
  useJobEvents,
  useVisibleReload,
} from "../../providers/JobEventsProvider";

interface JobResponse {
  jobs: GntJob[];
}

const jobSortKey = (job: GntJob): number => job.id;

function sortJobs(jobs: GntJob[]): GntJob[] {
  return [...jobs].sort((a, b) => jobSortKey(b) - jobSortKey(a));
}

// Applies a live event to a loaded job list. Unknown events (e.g. a new
// job without enough data to render a row) fall back to a full refetch,
// signaled by returning null.
export function applyEvent(
  jobs: GntJob[],
  event: {
    id: number;
    type: string;
    status: string;
    summary: string;
    receivedAt: number;
    startedAt: number | null;
    endedAt: number | null;
  },
): GntJob[] | null {
  if (event.type === "removed") {
    return jobs.filter((job) => job.id !== event.id);
  }

  // waiter "updated" events carry only id/status/summary (the RAPI
  // wait endpoint returns no timestamps), so merge onto the existing
  // row instead of overwriting it with zeros
  const patch: Partial<GntJob> & { id: number; status: string } = {
    id: event.id,
    status: event.status,
  };
  if (event.summary) {
    patch.summary = event.summary;
  }
  if (event.receivedAt) {
    patch.receivedAt = event.receivedAt;
  }
  if (event.startedAt) {
    patch.startedAt = event.startedAt;
  }
  if (event.endedAt) {
    patch.endedAt = event.endedAt;
  }

  if (event.type === "added" && !jobs.some((job) => job.id === event.id)) {
    if (!event.summary) {
      return null; // cannot render a row without a summary
    }
    return sortJobs([
      ...jobs,
      {
        id: event.id,
        clusterName: "",
        summary: event.summary,
        receivedAt: event.receivedAt,
        startedAt: event.startedAt ?? 0,
        endedAt: event.endedAt ?? 0,
        status: event.status,
      },
    ]);
  }

  return jobs.map((job) => (job.id === event.id ? { ...job, ...patch } : job));
}

const Jobs = (): ReactElement => {
  const clusterName = useClusterName();
  const [apiProps, reload] = useApi<JobResponse>(
    `clusters/${clusterName}/jobs`,
  );

  // liveJobs is the loaded list plus applied live events. Whenever a
  // fresh fetch arrives it replaces the event-patched state (setState
  // during render is React's documented pattern for derived state).
  const [fetchedData, setFetchedData] = useState<JobResponse | null>(null);
  const [liveJobs, setLiveJobs] = useState<GntJob[] | null>(null);

  if (apiProps.data !== fetchedData) {
    setFetchedData(apiProps.data);
    setLiveJobs(apiProps.data?.jobs ?? null);
  }

  const refresh = useCallback(() => {
    reload();
  }, [reload]);

  useJobEvents(clusterName, (event) => {
    if (event.clusterName !== clusterName) {
      return;
    }
    setLiveJobs((jobs) => {
      if (jobs === null) {
        return null; // nothing loaded yet; the initial fetch will cover it
      }
      const next = applyEvent(jobs, event);
      if (next === null) {
        reload();
        return jobs;
      }
      return next;
    });
  });

  useVisibleReload(refresh);

  return (
    <ContentWrapper>
      <Button label="Refresh" icon={faRedoAlt} onClick={() => refresh()} />
      <ApiDataRenderer
        isLoading={apiProps.isLoading}
        error={apiProps.error}
        data={liveJobs ? { jobs: liveJobs } : null}
        render={({ jobs }) => <JobList jobs={jobs} />}
      />
    </ContentWrapper>
  );
};

export default Jobs;
