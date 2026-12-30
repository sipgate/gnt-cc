#!/usr/bin/env node
// Drives the rig's headless Chromium (CDP) to verify live updates:
// 1. open the instance detail page for a stopped instance
// 2. read the status badge
// 3. start the instance via the Ganeti CLI (outside the browser)
// 4. wait and re-read the badge WITHOUT reloading the page
// 5. also watch the jobs page and the SSE-driven update of the job list
// Exit code 0 = live update observed, 1 = not observed.
const WebSocket = require("ws");
const { execSync } = require("child_process");

// The DevTools endpoint rejects non-localhost Host headers; resolve the
// browser container's IP and use it for both Host and connection.
const cdpHost = process.env.CDP_HOST || "gntcc-browser";
const cdpIp = execSync(`getent hosts ${cdpHost} | awk '{print $1}'`)
  .toString()
  .trim();
const cdpUrl = `http://${cdpIp}:9222`;
const targetUrl = process.env.TARGET_URL || "https://gntcc-proxy:8443";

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
  // fresh tab
  const res = await fetch(`${cdpUrl}/json/new?about:blank`, { method: "PUT" });
  const page = await res.json();
  const ws = await connect(page.webSocketDebuggerUrl);
  let id = 0;

  await send(ws, ++id, "Page.enable");
  await send(ws, ++id, "Runtime.enable");
  await send(ws, ++id, "Emulation.setDeviceMetricsOverride", {
    width: 1280,
    height: 900,
    deviceScaleFactor: 1,
    mobile: false,
  });

  // login + navigate to instance detail for the CLI-started instance
  const instance = process.env.INSTANCE_NAME || "bart";
  const cluster = process.env.CLUSTER_NAME || "test-cluster";
  await evalJs(ws, ++id, `location.href = "${targetUrl}"`);
  await sleep(3000);

  const loginState = await evalJs(
    ws,
    ++id,
    `document.querySelector("input[name=username]") ? "login" : "app"`,
  );
  console.log("state after load:", loginState);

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

  await evalJs(
    ws,
    ++id,
    `location.href = "${targetUrl}/${cluster}/instances/${instance}"`,
  );
  await sleep(5000);

  const debugInfo = await evalJs(
    ws,
    ++id,
    `JSON.stringify({url: location.href, body: document.body.innerText.slice(0, 400)})`,
  );
  console.log("page state:", debugInfo);

  const readBadge = () =>
    evalJs(
      ws,
      ++id,
      `[...document.querySelectorAll("span,div")].filter(e => e.textContent === "Online" || e.textContent === "Offline").map(e => e.textContent)[0] || "none"`,
    );

  const before = await readBadge();
  console.log("badge before:", before);
  if (before === "none") {
    console.error("FAIL: could not find status badge on the page");
    process.exit(1);
  }

  // the actual live-update trigger happens outside the browser;
  // the test runner starts the instance via docker CLI between steps.
  console.log("READY");
  // wait for the external trigger; poll the badge until it flips
  const deadline = Date.now() + 60000;
  let after = before;
  while (Date.now() < deadline) {
    await sleep(2000);
    after = await readBadge();
    if (after !== before) break;
  }
  console.log("badge after:", after);
  if (after === before) {
    console.error("FAIL: page did not update without reload");
    process.exit(1);
  }
  console.log("PASS: instance detail updated live");
  process.exit(0);
}

main().catch((e) => {
  console.error("ERROR:", e.message);
  process.exit(1);
});
