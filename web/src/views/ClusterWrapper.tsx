import React, { ReactElement, useEffect } from "react";
import { Navigate, Outlet, useParams } from "react-router-dom";
import { useApi } from "../api";
import { GntCluster } from "../api/models";
import Breadcrumbs from "../components/Breadcrumbs/Breadcrumbs";
import ClusterNotFound from "../components/ClusterNotFound/ClusterNotFound";
import CommandBar from "../components/CommandBar/CommandBar";
import LoadingIndicator from "../components/LoadingIndicator/LoadingIndicator";
import Navbar from "../components/Navbar/Navbar";

interface ClusterResponse {
  clusters: GntCluster[];
}

const LAST_CLUSTER_ID = "last-cluster";

const ClusterWrapper = (): ReactElement => {
  const [
    { data: clusterData, isLoading: clustersLoading, error: clusterLoadError },
  ] = useApi<ClusterResponse>("clusters");

  const { clusterName } = useParams<{ clusterName: string }>();

  const cluster =
    clusterData &&
    clusterData.clusters.find((cluster) => cluster.name === clusterName);

  const clusterExists = cluster !== undefined;

  // remember the last visited cluster so a later visit reopens it (#48)
  useEffect(() => {
    if (clusterName && clusterExists) {
      localStorage.setItem(LAST_CLUSTER_ID, clusterName);
    }
  }, [clusterName, clusterExists]);

  const lastCluster = clusterData && localStorage.getItem(LAST_CLUSTER_ID);

  return (
    <>
      {clusterData && clusterData.clusters.length > 0 && (
        <>
          {!clusterName && (
            <Navigate
              to={`${
                (
                  clusterData.clusters.find((c) => c.name === lastCluster) ??
                  clusterData.clusters[0]
                ).name
              }`}
              replace
            />
          )}

          {!clusterExists && clusterName && (
            <ClusterNotFound clusters={clusterData.clusters} />
          )}

          {clusterExists && (
            <>
              <Navbar clusters={clusterData.clusters} />
              <Breadcrumbs />
              <Outlet />
              <CommandBar />
            </>
          )}
        </>
      )}
      {clustersLoading && <LoadingIndicator />}
      {clusterLoadError && <div>API Error: {clusterLoadError}</div>}
    </>
  );
};

export default ClusterWrapper;
