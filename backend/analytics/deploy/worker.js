// The edge in front of the report server, on route bento.threedots.tech/a/*.
// It passes a POST on to Cloud Run with only the headers a report needs,
// adds the country Cloudflare sees and the edge secret, and leaves the
// sender's address behind: Cloud Run sees Cloudflare's.
//
// Bindings (deploy/terraform/cloudflare.tf):
//   ORIGIN       the Cloud Run service's URL
//   EDGE_SECRET  what the server expects in Bento-Edge-Secret

// The one path a report comes on, and the server's path for it: nothing
// else goes on, so no path ("/a//other.host/") can send the secret
// anywhere but ORIGIN.
const ROUTE = "/a/bento.reports.v1.ReportService/SendReport";
const TARGET = "/bento.reports.v1.ReportService/SendReport";

// The request headers that go on; every other one stays here.
const FORWARDED = [
  "content-type",
  "content-encoding",
  "connect-protocol-version",
  "content-length",
];

export default {
  async fetch(request, env) {
    if (request.method !== "POST") {
      return new Response(null, { status: 405, headers: { allow: "POST" } });
    }
    const url = new URL(request.url);
    if (url.pathname !== ROUTE) {
      return new Response(null, { status: 404 });
    }

    const headers = new Headers();
    for (const name of FORWARDED) {
      const value = request.headers.get(name);
      if (value !== null) {
        headers.set(name, value);
      }
    }
    const country = request.cf && request.cf.country;
    if (country) {
      headers.set("bento-country", country);
    }
    headers.set("bento-edge-secret", env.EDGE_SECRET);

    const target = new URL(env.ORIGIN);
    target.pathname = TARGET;
    const response = await fetch(target, {
      method: "POST",
      headers,
      body: request.body,
      redirect: "manual",
    });
    // The status is the answer bento reads; the body is Connect's error,
    // if any. Cloud Run's own headers stay here.
    return new Response(response.body, {
      status: response.status,
      headers: { "content-type": response.headers.get("content-type") || "application/proto" },
    });
  },
};
