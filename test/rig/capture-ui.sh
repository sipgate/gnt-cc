#!/bin/bash
# Drive the rig's headless Chromium (CDP) through the key views, including
# the instance detail page and its action confirmation modals, and save
# screenshots. Requires: make test-ui-up (and a running gntcc-app).
# Runs INSIDE a node container on the rig network (see Makefile):
#   -e CDP_URL=http://gntcc-browser:9222 -e TARGET_URL=https://gntcc-proxy:8443
# Extra env (optional):
#   RUNNING_INSTANCE  name of a running instance (captures shutdown dropdown
#                     and kill confirmation modal); if unset those captures
#                     are skipped (all instances down in the rig).
set -euo pipefail

CDP_URL="${CDP_URL:-http://gntcc-browser:9222}"
# Chrome's DevTools endpoint rejects non-localhost Host headers; connect
# via the browser container's IP and keep Host matching it.
CDP_IP=$(getent hosts gntcc-browser | awk '{print $1}')
CDP_URL="http://${CDP_IP}:9222"
TARGET_URL="${TARGET_URL:-https://gntcc-proxy:8443}"
OUT_DIR="${OUT_DIR:-test-evidence/ui}"
RUNNING_INSTANCE="${RUNNING_INSTANCE:-}"
mkdir -p "$OUT_DIR"

if [ ! -d node_modules/ws ]; then
  npm install --no-save --silent ws >/dev/null 2>&1 || npm install --no-save ws
fi

exec node - "$CDP_URL" "$TARGET_URL" "$OUT_DIR" "$RUNNING_INSTANCE" <<'EOF'
const WebSocket = require("ws");
const fs = require("fs");
const [cdpUrl, targetUrl, outDir, runningInstance] = process.argv.slice(2);

async function newPage() {
  const res = await fetch(`${cdpUrl}/json/new?about:blank`, { method: "PUT" });
  return (await res.json()).webSocketDebuggerUrl;
}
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
  if (r.exceptionDetails) throw new Error("eval failed: " + r.exceptionDetails.text);
  return r.result.value;
}
const sleep = (ms) => new Promise(r => setTimeout(r, ms));

async function capture(ws, idRef, file, label) {
  await sleep(4000);
  const shot = await send(ws, ++idRef.id, "Page.captureScreenshot", { format: "png" });
  fs.writeFileSync(`${outDir}/${file}`, Buffer.from(shot.data, "base64"));
  const script = await evalJs(ws, ++idRef.id,
    `document.querySelector('script[src*="/static/js/"]')?.src || 'none'`);
  console.log(`captured ${file} (served: ${script}) ${label ? "- " + label : ""}`);
}

(async () => {
  const ws = await connect(await newPage());
  const idRef = { id: 0 };
  const send2 = (method, params) => send(ws, ++idRef.id, method, params);
  const eval2 = (expr) => evalJs(ws, ++idRef.id, expr);

  await send2("Page.enable");
  await send2("Network.enable");
  await send2("Network.clearBrowserCookies");
  await send2("Network.clearBrowserCache");
  await send2("Network.setCacheDisabled", { cacheDisabled: true });
  await send2("Emulation.setDeviceMetricsOverride",
    { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });

  // login (rig config credentials) and keep the JWT cookie
  await eval2(`location.href='${targetUrl}/login'; 'nav'`);
  await sleep(3000);
  const status = await eval2(
    `fetch('${targetUrl}/api/v1/login',{method:'POST',headers:{'Content-Type':'application/json'},` +
    `body:JSON.stringify({username:'admin',password:'baseline-admin'})}).then(r=>r.status)`);
  if (status !== 200) throw new Error("login failed: " + status);
  console.log("login: 200");

  await capture(ws, idRef, "01-login.png", "");

  await eval2(`location.href='${targetUrl}/test-cluster'; 'nav'`);
  await capture(ws, idRef, "02-dashboard.png", "");

  await eval2(`location.href='${targetUrl}/test-cluster/instances'; 'nav'`);
  await capture(ws, idRef, "03-instances.png", "");

  // instance detail of a STOPPED instance: expect Start + Failover visible,
  // Migrate/Restart/Shutdown hidden (not running).
  await eval2(`location.href='${targetUrl}/test-cluster/instances/bart'; 'nav'`);
  await capture(ws, idRef, "04-instance-detail-stopped.png",
    "stopped instance: start+failover only");

  // failover confirmation modal (destructive action prompt)
  await eval2(`[...document.querySelectorAll('button')].find(b => b.textContent.trim()==='Failover')?.click(); 'clicked'`);
  await capture(ws, idRef, "05-failover-modal.png", "destructive-action confirm modal");
  await eval2(`[...document.querySelectorAll('button')].find(b => b.textContent.trim()==='Cancel')?.click(); 'cancel'`);
  await sleep(500);

  if (runningInstance) {
    // running instance: Migrate/Restart + Shutdown dropdown visible
    await eval2(`location.href='${targetUrl}/test-cluster/instances/${runningInstance}'; 'nav'`);
    await sleep(4000);
    await capture(ws, idRef, "06-instance-detail-running.png",
      `running instance ${runningInstance}: migrate/restart/shutdown dropdown`);

    // open the shutdown dropdown
    const opened = await eval2(
      `[...document.querySelectorAll('button,div')].filter(e => e.textContent.trim().match(/^shutdown$/i)).length`);
    await eval2(`[...document.querySelectorAll('button,div')].find(e => e.textContent.trim().toLowerCase()==='shutdown')?.click(); 'dropdown'`);
    await capture(ws, idRef, "07-shutdown-dropdown.png",
      "shutdown dropdown: shutdown / with timeout / kill (candidates=" + opened + ")");

    // kill confirmation modal (timeout 0 variant, destructive warning)
    await eval2(`[...document.querySelectorAll('div')].find(e => e.textContent.trim()==='Kill')?.click(); 'kill'`);
    await capture(ws, idRef, "08-kill-modal.png", "kill confirmation (hard power-off warning)");

    await eval2(`[...document.querySelectorAll('button')].find(b => b.textContent.trim()==='Cancel')?.click(); 'cancel'`);
    await sleep(500);

    // shutdown modal with collapsed "Adjust shutdown timeout" disclosure:
    // the timeout must NOT be in the operator's face by default
    await eval2(`[...document.querySelectorAll('button,div')].find(e => e.textContent.trim().toLowerCase()==='shutdown')?.click(); 'dropdown'`);
    await sleep(500);
    await eval2(`[...document.querySelectorAll('div')].filter(e => e.textContent.trim().toLowerCase()==='shutdown').pop()?.click(); 'shutdown'`);
    await capture(ws, idRef, "09-shutdown-timeout-modal.png",
      "shutdown modal, timeout collapsed by default");
    await eval2(`[...document.querySelectorAll('summary')].find(e => e.textContent.includes('Adjust shutdown timeout'))?.click(); 'expand'`);
    await sleep(500);
    await eval2(`[...document.querySelectorAll('label')].find(e => e.textContent.includes('custom timeout'))?.click(); 'checkbox'`);
    await capture(ws, idRef, "10-shutdown-timeout-expanded.png",
      "timeout disclosure expanded, custom timeout checked, input visible");
    await eval2(`[...document.querySelectorAll('button')].find(b => b.textContent.trim()==='Cancel')?.click(); 'cancel'`);
  } else {
    console.log("no running instance: skipping running-state captures");
  }

  ws.close();
})().catch(e => { console.error(e.message); process.exit(1); });
EOF
