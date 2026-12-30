import React, { ReactElement, useContext, useEffect, useState } from "react";
import { buildApiUrl } from "../../api";
import SearchBarContext from "../../contexts/SearchBarContext";
import styles from "./CommandBar.module.scss";
import SearchInput from "./SearchInput/SearchInput";
import SearchResult from "./SearchResult/SearchResult";
import SearchResults from "./SearchResults/SearchResults";

type ClusterSearchResult = {
  name: string;
};

type ResourceSearchResult = {
  clusterName: string;
  name: string;
};

type SearchResultsResponse = {
  clusters: ClusterSearchResult[];
  instances: ResourceSearchResult[];
  nodes: ResourceSearchResult[];
};

const QUERY_EXPIRY_TIME = 5 * 60 * 1000;
const SEARCH_DEBOUNCE_TIME = 250;

const initialState = {
  clusters: [],
  instances: [],
  nodes: [],
};

function useSearchResults(): [
  {
    query: string;
    results: SearchResultsResponse;
    isLoading: boolean;
    hasError: boolean;
  },
  (query: string) => void,
] {
  const [query, setQuery] = useState("");
  const [isLoading, setIsLoading] = useState(false);
  const [hasError, setHasError] = useState(false);
  const [results, setResults] = useState<SearchResultsResponse>(initialState);

  async function loadResults(
    query: string,
    abortController: AbortController,
  ): Promise<SearchResultsResponse> {
    const response = await fetch(buildApiUrl(`search?query=${query}`), {
      signal: abortController.signal,
    });

    if (!response.ok) {
      throw new Error(`search failed (${response.status})`);
    }

    return response.json();
  }

  useEffect(() => {
    if (query.length === 0) {
      setResults(initialState);
      setHasError(false);
      return;
    }

    const abortController = new AbortController();
    // debounce: typing shouldn't fan out a search per keystroke
    const timeout = setTimeout(() => {
      setIsLoading(true);
      setHasError(false);
      loadResults(query, abortController)
        .then((data) => {
          setResults(data);
          setIsLoading(false);
        })
        .catch((e) => {
          // a newer query aborted this request - not an error
          if (e instanceof DOMException && e.name === "AbortError") {
            return;
          }
          setHasError(true);
          setIsLoading(false);
        });
    }, SEARCH_DEBOUNCE_TIME);

    return () => {
      clearTimeout(timeout);
      abortController.abort();
    };
  }, [query]);

  return [
    {
      query,
      results,
      isLoading,
      hasError,
    },
    setQuery,
  ];
}

export default function (): ReactElement | null {
  const { isVisible, setVisible } = useContext(SearchBarContext);
  const [selectionIndex, setSelectionIndex] = useState(0);

  const [{ query, results, isLoading, hasError }, setQuery] =
    useSearchResults();

  useEffect(() => {
    let timeout: number;

    if (!isVisible) {
      timeout = setTimeout(() => {
        if (!isVisible) {
          setQuery("");
        }
      }, QUERY_EXPIRY_TIME);
    }

    return () => clearTimeout(timeout);
  }, [isVisible]);

  useEffect(() => {
    window.addEventListener("click", () => {
      setVisible(false);
    });
  }, [isVisible]);

  useEffect(() => {
    function handleKeyDown(event: KeyboardEvent) {
      if (
        isModKey(event) &&
        event.key === "k" &&
        event.defaultPrevented === false
      ) {
        event.preventDefault();

        setVisible(!isVisible);
      }

      if (!isVisible) {
        return;
      }

      if (event.key === "Escape") {
        event.stopPropagation();
        setVisible(false);
      }

      const { clusters, instances, nodes } = results;
      const totalResults = clusters.length + instances.length + nodes.length;

      if (totalResults === 0) {
        return;
      }

      if (event.key === "ArrowDown") {
        event.preventDefault();
        setSelectionIndex((selectionIndex) => {
          const index = selectionIndex + 1;
          return index === totalResults ? 0 : index;
        });
      }

      if (event.key === "ArrowUp") {
        event.preventDefault();
        setSelectionIndex((selectionIndex) => {
          const index = selectionIndex - 1;
          return index === -1 ? totalResults - 1 : index;
        });
      }

      if (event.key === "Enter") {
        document.querySelector<HTMLElement>('[data-selected="true"]')?.click();
      }
    }

    setSelectionIndex(0);

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [isVisible, results]);

  if (!isVisible) {
    return null;
  }

  const { clusters, instances, nodes } = results;

  return (
    <div className={styles.root} onClick={(e) => e.stopPropagation()}>
      <SearchInput value={query} isLoading={isLoading} onChange={setQuery} />

      <div className={styles.resultsWrapper}>
        {isLoading && <p className={styles.status}>Searching clusters…</p>}
        {hasError && !isLoading && (
          <p className={styles.status}>
            Search failed — some clusters may be unreachable. Please retry.
          </p>
        )}
        {!isLoading &&
          !hasError &&
          results.instances.length === 0 &&
          results.clusters.length === 0 &&
          results.nodes.length === 0 &&
          query.length > 0 && <p className={styles.status}>No results found</p>}
        {instances.length > 0 && (
          <SearchResults headline="Instances">
            {instances.map((result, i) => (
              <SearchResult
                key={result.name}
                name={result.name}
                url={`/${result.clusterName}/instances/${result.name}`}
                selected={i === selectionIndex}
                onClick={() => setVisible(false)}
              />
            ))}
          </SearchResults>
        )}
        {clusters.length > 0 && (
          <SearchResults headline="Clusters">
            {clusters.map((result, i) => (
              <SearchResult
                key={result.name}
                name={result.name}
                url={`/${result.name}`}
                selected={i + instances.length === selectionIndex}
                onClick={() => setVisible(false)}
              />
            ))}
          </SearchResults>
        )}
        {nodes.length > 0 && (
          <SearchResults headline="Nodes">
            {nodes.map((result, i) => (
              <SearchResult
                key={result.name}
                name={result.name}
                url={`/${result.clusterName}/nodes/${result.name}`}
                selected={
                  i + instances.length + clusters.length === selectionIndex
                }
                onClick={() => setVisible(false)}
              />
            ))}
          </SearchResults>
        )}
      </div>
      <div className={styles.footer}>Use CTRL-K or ⌘-K to open this search</div>
    </div>
  );
}

export function isModKey(
  event: KeyboardEvent | MouseEvent | React.KeyboardEvent,
) {
  return event.metaKey || event.ctrlKey;
}
