#!/bin/bash
# Drive the rig's headless Chromium (CDP) through the three key views and
# save screenshots. Requires: make test-ui-up (and a running gntcc-app).
# Runs INSIDE a node container on the rig network (see Makefile):
#   -e CDP_URL=http://gntcc-browser:9222 -e TARGET_URL=https://gntcc-proxy:8443
set -euo pipefail

CDP_URL="${CDP_URL:-http://gntcc-browser:9222}"
# Chrome's DevTools endpoint rejects non-localhost Host headers; connect
# via the browser container's IP and keep Host matching it.
CDP_IP=$(getent hosts gntcc-browser | awk '{print $1}')
CDP_URL="http://${CDP_IP}:9222"
TARGET_URL="${TARGET_URL:-https://gntcc-proxy:8443}"
OUT_DIR="${OUT_DIR:-test-evidence/ui}"
mkdir -p "$OUT_DIR"

if [ ! -d node_modules/ws ]; then
  npm install --no-save --silent ws >/dev/null 2>&1 || npm install --no-save ws
fi

exec node - "$CDP_URL" "$TARGET_URL" "$OUT_DIR" <<'EOF'
const WebSocket = require("ws");
const fs = require("fs");
const [cdpUrl, targetUrl, outDir] = process.argv.slice(2);

async function newPage() {
  const res = await fetch(`${cdpUrl}/json/new?about:blank`, { method: "PUT" });
  return (await res.json()).webSocketDebuggerUrl;
}
function connect(wsUrl) {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(wsUrl, { rejectUnauthorized: false });
    ws.on("open", () => resolve(ws));
    ws.on("error", reject);
  });
}
function send(ws, id, method, params = {}) {
  return new Promise((resolve, reject) => {
    const onMsg = (data) => {
      const m = JSON.parse(data);
      if (m.id === id) { ws.off("message", onMsg); resolve(m.result); }
    };
    ws.on("message", onMsg);
    ws.send(JSON.stringify({ id, method, params }));
    setTimeout(() => reject(new Error("timeout " + method)), 30000);
  });
}
async function evalJs(ws, id, expression) {
  const r = await send(ws, id, "Runtime.evaluate",
    { expression, awaitPromise: true, returnByValue: true });
  return r.result.value;
}
const sleep = (ms) => new Promise(r => setTimeout(r, ms));

(async () => {
  const ws = await connect(await newPage());
  let id = 0;
  await send(ws, ++id, "Page.enable");
  await send(ws, ++id, "Network.enable");
  await send(ws, ++id, "Network.clearBrowserCookies");
  await send(ws, ++id, "Network.clearBrowserCache");
  await send(ws, ++id, "Network.setCacheDisabled", { cacheDisabled: true });
  await send(ws, ++id, "Emulation.setDeviceMetricsOverride",
    { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });

  // login (rig config credentials) and keep the JWT cookie
  await evalJs(ws, ++id, `location.href='${targetUrl}/login'; 'nav'`);
  await sleep(3000);
  const status = await evalJs(ws, ++id,
    `fetch('${targetUrl}/api/v1/login',{method:'POST',headers:{'Content-Type':'application/json'},` +
    `body:JSON.stringify({username:'admin',password:'baseline-admin'})}).then(r=>r.status)`);
  if (status !== 200) throw new Error("login failed: " + status);
  console.log("login: 200");

  for (const [file, path] of [
    ["01-login.png", "/login"],
    ["02-dashboard.png", "/test-cluster"],
    ["03-instances.png", "/test-cluster/instances"],
  ]) {
    await evalJs(ws, ++id, `location.href='${targetUrl}${path}'; 'nav'`);
    await sleep(4000);
    const shot = await send(ws, ++id, "Page.captureScreenshot", { format: "png" });
    fs.writeFileSync(`${outDir}/${file}`, Buffer.from(shot.data, "base64"));
    // prove which build is served (chunk name differs per bundler)
    const script = await evalJs(ws, ++id,
      `document.querySelector('script[src*="/static/js/"]')?.src || 'none'`);
    console.log(`captured ${file} (served: ${script})`);
  }
  ws.close();
})().catch(e => { console.error(e.message); process.exit(1); });
EOF
