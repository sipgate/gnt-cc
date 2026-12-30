import { act, render, screen, waitFor } from "@testing-library/react";
import React, { ReactElement } from "react";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { useApi } from "../api";

const server = setupServer();

beforeAll(() => server.listen());
beforeEach(() => {
  server.resetHandlers();
  fetchCount = 0;
});
afterAll(() => server.close());

type TestResponse = {
  value: string;
};

let fetchCount = 0;

function Fixture(): ReactElement {
  const [{ data, isLoading }, reload] = useApi<TestResponse>("test/slug");

  return (
    <div>
      {isLoading && <span>loading</span>}
      {data && <span>{data.value}</span>}
      <button onClick={() => reload(undefined)}>reload</button>
    </div>
  );
}

test("initial load shows the loading indicator, refetches do not", async () => {
  server.use(
    http.get("*/api/v1/test/slug", () => {
      fetchCount++;
      return HttpResponse.json({ value: `v${fetchCount}` });
    }),
  );

  render(<Fixture />);

  // initial load: spinner, then data
  expect(screen.getByText("loading")).toBeInTheDocument();
  await waitFor(() => {
    expect(screen.getByText("v1")).toBeInTheDocument();
  });

  // refetch: the old value stays mounted, no spinner appears
  await act(async () => {
    screen.getByText("reload").click();
  });

  await waitFor(() => {
    expect(screen.getByText("v2")).toBeInTheDocument();
  });
  expect(screen.queryByText("loading")).not.toBeInTheDocument();
  expect(screen.queryByText("v1")).not.toBeInTheDocument();
});

test("a failed refetch keeps the previous data and hides the error", async () => {
  server.use(
    http.get("*/api/v1/test/slug", () => {
      fetchCount++;
      if (fetchCount === 1) {
        return HttpResponse.json({ value: "good" });
      }
      return new HttpResponse("server error", { status: 500 });
    }),
  );

  render(<Fixture />);

  await waitFor(() => {
    expect(screen.getByText("good")).toBeInTheDocument();
  });

  await act(async () => {
    screen.getByText("reload").click();
  });

  // error response on refetch: the loaded data stays visible
  await waitFor(() => {
    expect(fetchCount).toBe(2);
  });
  expect(screen.getByText("good")).toBeInTheDocument();
});
