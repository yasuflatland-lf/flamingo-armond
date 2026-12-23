import fc from "fast-check";
import { beforeEach, describe, expect, it, vi } from "vitest";

// The mock must throw because redirect() throws in the Next.js server runtime.
const REDIRECT_PREFIX = "REDIRECT:";

vi.mock("next/navigation", () => ({
  redirect: vi.fn((path: string) => {
    throw new Error(`${REDIRECT_PREFIX}${path}`);
  }),
}));

vi.mock("next/headers", () => ({
  headers: vi.fn(async () => new Headers()),
}));

import { headers } from "next/headers";
import { redirect } from "next/navigation";
import {
  AUTH_STATUS_HEADER,
  readAuthContext,
  requireAuthenticated,
  USER_EMAIL_HEADER,
  USER_IS_ADMIN_HEADER,
} from "./auth-status";

function headersWith(entries: Record<string, string>): Headers {
  const h = new Headers();
  for (const [k, v] of Object.entries(entries)) h.set(k, v);
  return h;
}

const canonicalStatuses = ["authenticated", "anonymous", "stale", "error"];
const statusValue = fc.oneof(
  fc.constantFrom(...canonicalStatuses),
  fc.constantFrom("Authenticated", "authenticated2", "authenticated, anonymous", "true", ""),
  fc.string(),
);
const statusHeader = fc.option(statusValue, { nil: undefined });
const adminHeader = fc.option(fc.constantFrom("true", "TRUE", "True", "1", "false", ""), {
  nil: undefined,
});
const target = fc.constantFrom("/login", "/");

function optionalHeader(name: string, value: string | undefined) {
  return value === undefined ? new Headers() : headersWith({ [name]: value });
}

describe("readAuthContext", () => {
  it("reads an authenticated admin context", () => {
    const ctx = readAuthContext(
      headersWith({
        [AUTH_STATUS_HEADER]: "authenticated",
        [USER_EMAIL_HEADER]: "a@b.c",
        [USER_IS_ADMIN_HEADER]: "true",
      }),
    );
    expect(ctx).toEqual({ status: "authenticated", email: "a@b.c", isAdmin: true });
  });

  it("maps an empty email header to null and missing admin to false", () => {
    const ctx = readAuthContext(
      headersWith({ [AUTH_STATUS_HEADER]: "anonymous", [USER_EMAIL_HEADER]: "" }),
    );
    expect(ctx).toEqual({ status: "anonymous", email: null, isAdmin: false });
  });

  it("readAuthContext keeps a canonical status and maps every other header value to anonymous (property)", () => {
    fc.assert(
      fc.property(statusHeader, (value) => {
        const h = optionalHeader(AUTH_STATUS_HEADER, value);
        const raw = h.get(AUTH_STATUS_HEADER);
        expect(readAuthContext(h).status).toBe(
          raw !== null && canonicalStatuses.includes(raw) ? raw : "anonymous",
        );
      }),
    );
  });

  it('readAuthContext sets isAdmin only when the admin header is exactly "true" (property)', () => {
    fc.assert(
      fc.property(adminHeader, (value) => {
        const h = optionalHeader(USER_IS_ADMIN_HEADER, value);
        expect(readAuthContext(h).isAdmin).toBe(h.get(USER_IS_ADMIN_HEADER) === "true");
      }),
    );
  });
});

describe("requireAuthenticated", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("returns the full auth context without redirecting when authenticated", async () => {
    vi.mocked(headers).mockResolvedValue(
      headersWith({
        [AUTH_STATUS_HEADER]: "authenticated",
        [USER_EMAIL_HEADER]: "a@b.c",
        [USER_IS_ADMIN_HEADER]: "true",
      }) as unknown as Awaited<ReturnType<typeof headers>>,
    );

    await expect(requireAuthenticated("/login")).resolves.toEqual({
      status: "authenticated",
      email: "a@b.c",
      isAdmin: true,
    });
    expect(redirect).not.toHaveBeenCalled();
  });

  it('requireAuthenticated redirects to the target unless the status header is exactly "authenticated" (property)', async () => {
    await fc.assert(
      fc.asyncProperty(statusHeader, target, async (value, destination) => {
        vi.mocked(redirect).mockClear();
        const h = optionalHeader(AUTH_STATUS_HEADER, value);
        vi.mocked(headers).mockResolvedValue(h as unknown as Awaited<ReturnType<typeof headers>>);
        if (h.get(AUTH_STATUS_HEADER) === "authenticated") {
          await expect(requireAuthenticated(destination)).resolves.toMatchObject({
            status: "authenticated",
          });
          expect(redirect).not.toHaveBeenCalled();
        } else {
          await expect(requireAuthenticated(destination)).rejects.toThrow(
            `${REDIRECT_PREFIX}${destination}`,
          );
          expect(redirect).toHaveBeenCalledTimes(1);
          expect(redirect).toHaveBeenCalledWith(destination);
        }
      }),
      {
        examples: [
          ["anonymous", "/login"],
          ["stale", "/login"],
          ["error", "/"],
          [undefined, "/login"],
        ],
      },
    );
  });

  it("uses the caller-supplied target rather than a hard-coded /login", async () => {
    vi.mocked(headers).mockResolvedValue(
      headersWith({ [AUTH_STATUS_HEADER]: "anonymous" }) as unknown as Awaited<
        ReturnType<typeof headers>
      >,
    );

    await expect(requireAuthenticated("/")).rejects.toThrow(`${REDIRECT_PREFIX}/`);
    expect(redirect).toHaveBeenCalledWith("/");
  });
});
