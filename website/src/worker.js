const securityHeaders = {
  "Content-Security-Policy": "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; base-uri 'self'; form-action 'none'; frame-ancestors 'none'",
  "X-Content-Type-Options": "nosniff",
  "Referrer-Policy": "strict-origin-when-cross-origin",
  "X-Frame-Options": "DENY",
  "Permissions-Policy": "camera=(), microphone=(), geolocation=(), interest-cohort=()",
};

function isHtml(response) {
  return response.headers.get("Content-Type")?.split(";")[0].trim().toLowerCase() === "text/html";
}

function withHeaders(response) {
  const headers = new Headers(response.headers);
  for (const [name, value] of Object.entries(securityHeaders)) {
    headers.set(name, value);
  }
  headers.set("Cache-Control", isHtml(response) ? "public, max-age=300" : "public, max-age=3600");

  return new Response(response.body, {
    status: response.status,
    statusText: response.statusText,
    headers,
  });
}

async function countView(request, url, env) {
  try {
    const hit = {
      path: url.pathname,
      title: "AYCA",
      user_agent: request.headers.get("User-Agent"),
      ip: request.headers.get("CF-Connecting-IP"),
      location: request.cf?.country,
    };
    const referer = request.headers.get("Referer");
    const referrerUrl = referer && URL.parse(referer);
    if (referrerUrl?.host && referrerUrl.host !== url.host) {
      hit.ref = referer;
    }
    if ([...url.searchParams.keys()].some((key) => key.startsWith("utm_") || key === "ref")) {
      hit.query = url.search;
    }

    const fields = Object.fromEntries(Object.entries(hit).filter(([, value]) => value));
    await fetch(env.GOATCOUNTER_URL, {
      method: "POST",
      headers: {
        Authorization: `Bearer ${env.GOATCOUNTER_TOKEN}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ no_sessions: false, hits: [fields] }),
    });
  } catch {
    // Analytics failures must never affect serving the page.
  }
}

function shouldCount(request, response, env) {
  const prefetch = ["Sec-Purpose", "Purpose"].some((name) =>
    request.headers.get(name)?.toLowerCase().includes("prefetch"));
  return request.method === "GET" && response.status === 200 && isHtml(response)
    && !prefetch && request.headers.get("Sec-Fetch-Dest")?.toLowerCase() === "document"
    && Boolean(env.GOATCOUNTER_TOKEN);
}

export default {
  async fetch(request, env, ctx) {
    const url = new URL(request.url);
    if (request.method !== "GET" && request.method !== "HEAD") {
      return withHeaders(new Response(null, { status: 405, headers: { Allow: "GET, HEAD" } }));
    }

    const response = await env.ASSETS.fetch(request);
    if (shouldCount(request, response, env)) {
      ctx.waitUntil(countView(request, url, env));
    }
    return withHeaders(response);
  },
};
