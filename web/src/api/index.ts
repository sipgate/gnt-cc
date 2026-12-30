import { useCallback, useEffect, useRef, useState } from "react";

export enum HttpMethod {
  Get = "GET",
  Post = "POST",
  Put = "PUT",
  Delete = "DELETE",
  Patch = "PATCH",
}

export interface RequestConfig {
  headers?: HeadersInit;

  body?: BodyInit | null;

  slug: string;

  method?: HttpMethod;
}

const stripLeadingSlug = (slug: string): string => {
  if (slug.length > 0 && slug[0] === "/") {
    return slug.slice(1);
  }

  return slug;
};

export const buildApiUrl = (slug: string): string => {
  return `/api/v1/${stripLeadingSlug(slug)}`;
};

export const buildWSURL = (slug: string): string => {
  const { hostname, port, protocol } = window.location;

  const wsProtocol = protocol === "http:" ? "ws:" : "wss:";
  return `${wsProtocol}//${hostname}:${port}/api/v1/${stripLeadingSlug(slug)}`;
};

const makeRequestInit = (config?: RequestConfig): RequestInit => {
  const requestInit: RequestInit = {
    method: config?.method ? config.method : HttpMethod.Get,
    headers: config?.headers,
  };

  if (config?.body) {
    requestInit.body = config.body;
    requestInit.headers = {
      ...requestInit.headers,
      "Content-type": "application/json",
    };
  }

  return requestInit;
};

interface UseApiState<TData> {
  data: TData | null;
  isLoading: boolean;
  error: string | null;
}

export interface RequestConfigOverride {
  body?: BodyInit | null;
}

interface RequestOptions {
  noAuth?: boolean;
  manual?: boolean;
}

export const useApi = <TData>(
  requestConfig: RequestConfig | string,
  options?: RequestOptions,
): [
  UseApiState<TData>,
  (configOverride?: RequestConfigOverride) => Promise<TData | string>,
] => {
  if (typeof requestConfig === "string") {
    requestConfig = {
      slug: requestConfig,
    };
  }

  options = {
    manual: false,
    noAuth: false,
    ...options,
  };

  const stringifiedConfig = JSON.stringify(requestConfig);

  const [data, setData] = useState<TData | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // execute is memoized on the request config, so performRequest must
  // not read the data state through its (stale) closure. The ref tells
  // refetches apart from the initial load.
  const hasDataRef = useRef(false);

  const performRequest = async (
    configOverride?: RequestConfigOverride,
  ): Promise<TData | string> => {
    const request = {
      ...(requestConfig as RequestConfig),
      ...configOverride,
    };

    setError(null);

    // only the initial load shows the loading indicator; refetches
    // (live updates, visibility reload, manual refresh) keep the
    // previous data mounted while the request runs, so pages patch
    // in place instead of flashing a spinner
    setIsLoading(!hasDataRef.current);

    const response = await fetch(
      buildApiUrl(request.slug),
      makeRequestInit(request),
    );

    if (response.status === 401) {
      // TODO: try to refresh token
      setIsLoading(!hasDataRef.current);

      return response.statusText;
    }

    if (!response.ok) {
      // on a failed refetch the previously loaded data stays
      // mounted; only surface the error when there is nothing to show
      if (hasDataRef.current) {
        return response.statusText;
      }
      setError(response.statusText);
      setIsLoading(false);

      return response.statusText;
    }

    const fetched = (await response.json()) as TData;
    hasDataRef.current = true;
    setData(fetched);
    setIsLoading(false);
    return fetched;
  };

  useEffect(() => {
    if (!options?.manual) {
      performRequest();
    }
  }, [stringifiedConfig]);

  const execute = useCallback(
    (configOverride?: RequestConfigOverride) => {
      return performRequest(configOverride);
    },
    [stringifiedConfig],
  );

  return [{ data, isLoading, error }, execute];
};
