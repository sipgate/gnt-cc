#!/usr/bin/env node
// Verifies the jobs page updates live: opens the jobs view, records the
// visible job IDs, waits for an externally created job (the runner
// starts an instance via the Ganeti CLI), and re-reads the table
// without reloading. Exit 0 = new job appeared live.
const WebSocket = require("ws");
const { execSync } = require("child_process");

const cdpHost = process.env.CDP_HOST || "gntcc-browser";
const cdpIp = execSync(`getent hosts ${cdpHost} | awk '{print $1}'`)
  .toString()
  .trim();
const cdpUrl = `http://${cdpIp}:9222`;
const targetUrl = process.env.TARGET_URL || "https://gntcc-proxy:8443";
const cluster = process.env.CLUSTER_NAME || "test-cluster";

function connect(wsUrl) {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(wsUrl, { rejectAuthorization: false });
    ws.on("open", () => resolve(ws));
    ws.on("error", reject);
  });
}

function send(ws, id, method, params = {}) {
  return new Promise((resolve, reject) => {
    const onMsg = (data) => {
      const m = JSON.parse(data);
      if (m.id === id) {
        ws.off("message", onMsg);
        if (m.error) reject(new Error(`${method}: ${m.error.message}`));
        else resolve(m.result);
      }
    };
    ws.on("message", onMsg);
    ws.send(JSON.stringify({ id, method, params }));
    setTimeout(() => reject(new Error("timeout " + method)), 30000);
  });
}

async function evalJs(ws, id, expression) {
  const r = await send(ws, id, "Runtime.evaluate", {
    expression,
    awaitPromise: true,
    returnByValue: true,
  });
  if (r.exceptionDetails)
    throw new Error("eval failed: " + JSON.stringify(r.exceptionDetails));
  return r.result.value;
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function main() {
  const res = await fetch(`${cdpUrl}/json/new?about:blank`, { method: "PUT" });
  const page = await res.json();
  const ws = await connect(page.webSocketDebuggerUrl);
  let id = 0;

  await send(ws, ++id, "Page.enable");
  await send(ws, ++id, "Runtime.enable");

  await evalJs(ws, ++id, `location.href = "${targetUrl}"`);
  await sleep(3000);

  const loginState = await evalJs(
    ws,
    ++id,
    `document.querySelector("input[name=username]") ? "login" : "app"`,
  );

  if (loginState === "login") {
    await evalJs(
      ws,
      ++id,
      `const setVal = (selector, value) => {
         const el = document.querySelector(selector);
         const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value").set;
         setter.call(el, value);
         el.dispatchEvent(new Event("input", { bubbles: true }));
       };
       setVal("input[name=username]", "admin");
       setVal("input[name=password]", "baseline-admin");
       document.querySelector("form button[type=submit]").click();`,
    );
    await sleep(4000);
  }

  await evalJs(ws, ++id, `location.href = "${targetUrl}/${cluster}/jobs"`);
  await sleep(4000);

  const readJobIds = () =>
    evalJs(
      ws,
      ++id,
      `[...document.querySelectorAll("a[href*='/jobs/']")].map(a => a.textContent).filter(t => /^\\d+$/.test(t)).map(Number).sort((a,b)=>a-b)`,
    );

  const before = await readJobIds();
  const maxBefore = Math.max(...before);
  console.log("job ids before:", JSON.stringify(before));
  if (before.length === 0) {
    console.error("FAIL: jobs table appears empty");
    process.exit(1);
  }
  console.log("READY");

  // the table is paginated, so the row count may stay constant; what
  // matters is that a job with a higher id than any known one appears
  const deadline = Date.now() + 60000;
  let after = before;
  while (Date.now() < deadline) {
    await sleep(2000);
    after = await readJobIds();
    if (Math.max(...after) > maxBefore) break;
  }
  console.log("job ids after:", JSON.stringify(after));
  if (Math.max(...after) <= maxBefore) {
    console.error("FAIL: jobs page did not update without reload");
    process.exit(1);
  }
  console.log("PASS: jobs page updated live");
  process.exit(0);
}

main().catch((e) => {
  console.error("ERROR:", e.message);
  process.exit(1);
});
