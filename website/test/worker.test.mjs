import assert from "node:assert/strict";
import test from "node:test";
import worker from "../src/worker.js";

const origin = "https://ayca.roelnuyts.com";
const countUrl = "https://stats.roelnuyts.com/api/v0/count";

const doc = { "Sec-Fetch-Dest": "document" };

// Counting tests navigate like a browser; pass noDest to leave the header off.
function withDest(init = {}) {
  if (init.noDest) return init;
  return { ...init, headers: { ...doc, ...init.headers } };
}

function setup(t, { token = "test-token", countFails = false, redirects = {} } = {}) {
  const calls = [];
  const assetRequests = [];
  const pending = [];
  const env = {
    GOATCOUNTER_URL: countUrl,
    GOATCOUNTER_TOKEN: token,
    ASSETS: {
      async fetch(request) {
        assetRequests.push(request);
        const { pathname } = new URL(request.url);
        if (Object.hasOwn(redirects, pathname)) {
          return new Response(null, { status: 308, headers: { Location: redirects[pathname] } });
        }
        if (pathname === "/") {
          return new Response(request.method === "HEAD" ? null : "<h1>AYCA</h1>", {
            headers: { "Content-Type": "text/html; charset=utf-8" },
          });
        }
        if (pathname === "/app.js") {
          return new Response("void 0;", { headers: { "Content-Type": "text/javascript" } });
        }
        return new Response("Missing", { status: 404 });
      },
    },
  };
  const ctx = { waitUntil: (promise) => pending.push(promise) };
  t.mock.method(globalThis, "fetch", async (input, init) => {
    calls.push({ input, init });
    if (input === countUrl && countFails) throw new Error("GoatCounter unavailable");
    return new Response("OK");
  });

  return {
    calls,
    assetRequests,
    pending,
    async serve(pathOrRequest, init) {
      const request = typeof pathOrRequest === "string"
        ? new Request(origin + pathOrRequest, withDest(init))
        : pathOrRequest;
      const response = await worker.fetch(request, env, ctx);
      await Promise.all(pending);
      return response;
    },
  };
}

test("serves HTML with security headers and counts one view", async (t) => {
  const { serve, calls, assetRequests, pending } = setup(t);
  const response = await serve("/");
  assert.equal(response.status, 200);
  assert.equal(await response.text(), "<h1>AYCA</h1>");
  assert.equal(response.headers.get("Content-Security-Policy"),
    "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; base-uri 'self'; form-action 'none'; frame-ancestors 'none'");
  assert.equal(response.headers.get("X-Content-Type-Options"), "nosniff");
  assert.equal(response.headers.get("Referrer-Policy"), "strict-origin-when-cross-origin");
  assert.equal(response.headers.get("Permissions-Policy"), "camera=(), microphone=(), geolocation=(), interest-cohort=()");
  assert.equal(response.headers.get("Cache-Control"), "public, max-age=300");
  assert.equal(assetRequests[0].url, origin + "/");
  assert.equal(pending.length, 1);
  assert.equal(calls.length, 1);
  const [{ input, init }] = calls;
  assert.equal(input, countUrl);
  assert.equal(init.method, "POST");
  assert.equal(new Headers(init.headers).get("Authorization"), "Bearer test-token");
  assert.equal(new Headers(init.headers).get("Content-Type"), "application/json");
  assert.deepEqual(JSON.parse(init.body), {
    no_sessions: false,
    hits: [{ path: "/", title: "AYCA" }],
  });
});

test("serves app.js without counting a view", async (t) => {
  const { serve, calls, assetRequests } = setup(t);
  const response = await serve("/app.js");
  assert.equal(response.status, 200);
  assert.equal(response.headers.get("Cache-Control"), "public, max-age=3600");
  assert.equal(assetRequests[0].url, origin + "/app.js");
  assert.equal(calls.length, 0);
});

test("rejects POST and lists allowed methods", async (t) => {
  const { serve, calls, assetRequests } = setup(t);
  const response = await serve("/", { method: "POST" });
  assert.equal(response.status, 405);
  assert.equal(response.headers.get("Allow"), "GET, HEAD");
  assert.equal(response.headers.get("X-Frame-Options"), "DENY");
  assert.equal(assetRequests.length, 0);
  assert.equal(calls.length, 0);
});

test("a failed count leaves the page response intact", async (t) => {
  const { serve, calls } = setup(t, { countFails: true });
  const response = await serve("/");
  assert.equal(response.status, 200);
  assert.equal(await response.text(), "<h1>AYCA</h1>");
  assert.equal(calls.length, 1);
});

test("skips counting when the token is unset", async (t) => {
  const { serve, calls } = setup(t, { token: null });
  assert.equal((await serve("/")).status, 200);
  assert.equal(calls.length, 0);
});

test("skips counting prefetches detected by either header", async (t) => {
  const { serve, calls } = setup(t);
  assert.equal((await serve("/", { headers: { "Sec-Purpose": "prefetch;prerender" } })).status, 200);
  assert.equal((await serve("/", { headers: { Purpose: "Prefetch" } })).status, 200);
  assert.equal(calls.length, 0);
});

test("skips counting HEAD and 404 responses", async (t) => {
  const { serve, calls, assetRequests } = setup(t);
  const head = await serve("/", { method: "HEAD" });
  assert.equal(head.status, 200);
  assert.equal(head.body, null);
  assert.equal(assetRequests[0].method, "HEAD");
  assert.equal((await serve("/missing")).status, 404);
  assert.equal(calls.length, 0);
});

test("includes external referrer, campaign query, and available request metadata", async (t) => {
  const { serve, calls } = setup(t);
  const request = new Request(origin + "/?utm_source=example&other=1", {
    headers: {
      Referer: "https://example.com/article",
      ...doc,
      "User-Agent": "Test browser",
      "CF-Connecting-IP": "192.0.2.1",
    },
  });
  request.cf = { country: "NL" };
  await serve(request);
  await serve("/?other=1", { headers: { Referer: origin + "/other" } });
  await serve("/?ref=example");

  assert.deepEqual(calls.map(({ init }) => JSON.parse(init.body).hits[0]), [
    {
      path: "/",
      title: "AYCA",
      ref: "https://example.com/article",
      query: "?utm_source=example&other=1",
      user_agent: "Test browser",
      ip: "192.0.2.1",
      location: "NL",
    },
    { path: "/", title: "AYCA" },
    { path: "/", title: "AYCA", query: "?ref=example" },
  ]);
});

test("passes /index.html through whatever the assets return, with headers", async (t) => {
  const { serve, calls } = setup(t, { redirects: { "/index.html": "/" } });
  const response = await serve("/index.html");
  assert.equal(response.status, 308);
  assert.equal(response.headers.get("Location"), "/");
  assert.equal(response.headers.get("X-Frame-Options"), "DENY");
  assert.equal(calls.length, 0);
});

test("skips counting without Sec-Fetch-Dest document", async (t) => {
  const { serve, calls } = setup(t);
  assert.equal((await serve("/", { noDest: true })).status, 200);
  assert.equal((await serve("/", { headers: { "Sec-Fetch-Dest": "empty" } })).status, 200);
  assert.equal(calls.length, 0);
  assert.equal((await serve("/", { headers: { "Sec-Fetch-Dest": "Document" } })).status, 200);
  assert.equal(calls.length, 1);
});
