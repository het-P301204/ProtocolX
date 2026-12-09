import { describe, expect, it } from "vitest";
import { ApiError, parseErrorBody, request } from "@/lib/api";

function fakeFetch(status: number, body: string | null, capture?: { url?: string; init?: RequestInit }) {
  return async (url: string, init?: RequestInit) => {
    if (capture) {
      capture.url = url;
      capture.init = init;
    }
    return new Response(body, { status });
  };
}

async function failure(p: Promise<unknown>): Promise<ApiError> {
  try {
    await p;
  } catch (e) {
    if (e instanceof ApiError) return e;
    throw e;
  }
  throw new Error("expected the request to fail");
}

describe("parseErrorBody", () => {
  it("parses the documented error shape", () => {
    expect(parseErrorBody({ error: { code: "blocked_target", message: "private address" } })).toEqual({
      code: "blocked_target",
      message: "private address",
    });
  });
  it("falls back to the code when message is missing", () => {
    expect(parseErrorBody({ error: { code: "timeout" } })).toEqual({ code: "timeout", message: "timeout" });
  });
  it.each([null, "x", {}, { error: "nope" }, { error: { message: "no code" } }])("rejects %j", (b) => {
    expect(parseErrorBody(b)).toBeNull();
  });
});

describe("request", () => {
  it("preserves null fields instead of coercing them", async () => {
    const data = await request<{ ttfbMs: number | null; n: number }>(
      "/bench/x",
      {},
      fakeFetch(200, JSON.stringify({ ttfbMs: null, n: 0 })),
    );
    expect(data.ttfbMs).toBeNull();
    expect(data.n).toBe(0);
  });

  it("sends JSON bodies to the /api base", async () => {
    const cap: { url?: string; init?: RequestInit } = {};
    await request("/scan", { method: "POST", json: { target: "example.com" } }, fakeFetch(200, "{}", cap));
    expect(cap.url).toBe("/api/scan");
    expect(cap.init?.body).toBe(JSON.stringify({ target: "example.com" }));
    expect(new Headers(cap.init?.headers).get("Content-Type")).toBe("application/json");
  });

  it("maps a network failure to an offline error", async () => {
    const failing = async () => {
      throw new TypeError("fetch failed");
    };
    await expect(request("/health", {}, failing)).rejects.toMatchObject({ kind: "offline", status: null });
  });

  it("maps documented error bodies to typed http errors", async () => {
    const err = await failure(
      request(
        "/lab/netsim",
        {},
        fakeFetch(503, JSON.stringify({ error: { code: "capability_unavailable", message: "netem missing" } })),
      ),
    );
    expect(err).toBeInstanceOf(ApiError);
    expect(err.kind).toBe("http");
    expect(err.isCapabilityUnavailable).toBe(true);
    expect(err.message).toBe("netem missing");
  });

  it("treats a bare 5xx from the proxy as offline", async () => {
    const err = await failure(request("/health", {}, fakeFetch(502, "Bad Gateway")));
    expect(err.isOffline).toBe(true);
  });

  it("treats a bare 4xx as an http error", async () => {
    const err = await failure(request("/nope", {}, fakeFetch(404, "")));
    expect(err.kind).toBe("http");
    expect(err.status).toBe(404);
  });

  it("returns undefined for an empty 2xx body", async () => {
    await expect(request("/x", {}, fakeFetch(204, null))).resolves.toBeUndefined();
  });

  it("rejects non-JSON 2xx bodies", async () => {
    await expect(request("/x", {}, fakeFetch(200, "<html>"))).rejects.toMatchObject({ kind: "http" });
  });
});
