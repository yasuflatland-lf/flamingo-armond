import { beforeAll, describe, expect, test, vi } from "vitest";

// The element lookup depends on mock components retaining their function names.
vi.mock("@/components/conditional-shell", () => ({
  ConditionalShell: function ConditionalShell(props: {
    user?: { email: string | null } | null;
    isAdmin?: boolean;
    children?: React.ReactNode;
  }) {
    return props as unknown as React.ReactElement;
  },
}));

vi.mock("@/app/providers", () => ({
  Providers: function Providers(props: { children?: React.ReactNode; nonce: string | undefined }) {
    return props as unknown as React.ReactElement;
  },
}));

// Transitive imports may need navigation hooks.
vi.mock("next/navigation", () => ({
  redirect: vi.fn((path: string) => {
    throw new Error(`REDIRECT:${path}`);
  }),
  usePathname: vi.fn(() => "/"),
}));

const mockGetHeader = vi.fn<(name: string) => string | null>(() => null);
vi.mock("next/headers", () => ({
  headers: vi.fn(() => Promise.resolve({ get: mockGetHeader })),
}));

// These stubs prevent transitive import errors.
vi.mock("@/components/pwa/sw-register", () => ({
  SwRegister: () => null,
}));
vi.mock("@vercel/speed-insights/next", () => ({
  SpeedInsights: () => null,
}));

// Vitest does not run the Next.js font transform.
vi.mock("next/font/google", () => ({
  Inter: () => ({ variable: "__inter_variable", className: "__inter" }),
}));

// Vitest has no Next.js request context.
vi.mock("next-intl", () => ({
  NextIntlClientProvider: function NextIntlClientProvider(props: { children?: React.ReactNode }) {
    return props as unknown as React.ReactElement;
  },
}));
vi.mock("next-intl/server", () => ({
  getLocale: vi.fn(() => Promise.resolve("en")),
  getTranslations: vi.fn(() =>
    Promise.resolve((key: string) => (key === "description" ? "Swiping flashcard app." : key)),
  ),
}));

import { getLocale } from "next-intl/server";
import RootLayout, { generateMetadata, viewport } from "@/app/layout";
import manifest from "@/app/manifest";

type ReactElementLike = {
  type: unknown;
  props?: {
    children?: unknown;
    nonce?: unknown;
    [key: string]: unknown;
  };
};

function findElement(
  node: unknown,
  predicate: (el: ReactElementLike) => boolean,
): ReactElementLike | null {
  if (node == null || typeof node !== "object") return null;
  const el = node as ReactElementLike;

  if ("type" in el && predicate(el)) return el;

  const props = el.props;
  if (props == null) return null;

  const { children } = props;
  if (Array.isArray(children)) {
    for (const child of children) {
      const found = findElement(child, predicate);
      if (found != null) return found;
    }
  } else if (children != null) {
    const found = findElement(children, predicate);
    if (found != null) return found;
  }

  return null;
}

function byName(name: string): (el: ReactElementLike) => boolean {
  return (el) => {
    const t = el.type;
    if (typeof t === "function") {
      return (t as { name?: string }).name === name;
    }
    return false;
  };
}

describe("RootLayout — shell mounting and identity forwarding", () => {
  test("mounts ConditionalShell with the layout's children and anonymous identity by default", async () => {
    mockGetHeader.mockReturnValue(null);

    const tree = await RootLayout({ children: <div /> });

    const shellEl = findElement(tree, byName("ConditionalShell"));
    expect(shellEl).not.toBeNull();

    expect(shellEl?.props?.children).toBeDefined();

    expect(shellEl?.props?.user).toBeNull();
    expect(shellEl?.props?.isAdmin).toBe(false);
  });

  test("sets <html lang> to the active locale", async () => {
    vi.mocked(getLocale).mockResolvedValueOnce("ja");
    mockGetHeader.mockReturnValue(null);

    const tree = (await RootLayout({ children: <div /> })) as { props: { lang: string } };

    expect(tree.props.lang).toBe("ja");
  });

  test("passes middleware-forwarded identity into ConditionalShell", async () => {
    const headerMap: Record<string, string> = {
      "x-auth-status": "authenticated",
      "x-user-email": "a@b.c",
      "x-user-is-admin": "true",
    };
    mockGetHeader.mockImplementation((name: string) => headerMap[name] ?? null);

    const tree = await RootLayout({ children: <p>child</p> });

    const shellEl = findElement(tree, byName("ConditionalShell"));
    expect(shellEl).not.toBeNull();
    const props = shellEl?.props as { user: { email: string | null }; isAdmin: boolean };
    expect(props.user.email).toBe("a@b.c");
    expect(props.isAdmin).toBe(true);
  });

  test("nonce from x-nonce header is forwarded to Providers", async () => {
    mockGetHeader.mockImplementation((name) => (name === "x-nonce" ? "test-nonce-value" : null));
    const tree = await RootLayout({ children: <div /> });
    const providersEl = findElement(tree, byName("Providers"));
    expect(providersEl).not.toBeNull();
    expect(providersEl?.props?.nonce).toBe("test-nonce-value");
  });

  test.each(["stale", "error"])(
    "%s status yields an anonymous shell even if x-user-is-admin is true",
    async (authStatus: string) => {
      const headerMap: Record<string, string> = {
        "x-auth-status": authStatus,
        "x-user-email": "a@b.c",
        "x-user-is-admin": "true",
      };
      mockGetHeader.mockImplementation((name: string) => headerMap[name] ?? null);

      const tree = await RootLayout({ children: <p>child</p> });

      const shellEl = findElement(tree, byName("ConditionalShell"));
      expect(shellEl).not.toBeNull();
      const props = shellEl?.props as { user: { email: string | null } | null; isAdmin: boolean };
      expect(props.user).toBeNull();
      expect(props.isAdmin).toBe(false);
    },
  );

  test("absent x-nonce header passes undefined nonce to Providers", async () => {
    mockGetHeader.mockReturnValue(null);
    const tree = await RootLayout({ children: <div /> });
    const providersEl = findElement(tree, byName("Providers"));
    expect(providersEl).not.toBeNull();
    expect(providersEl?.props?.nonce).toBeUndefined();
  });
});

describe("root metadata", () => {
  let metadata: Awaited<ReturnType<typeof generateMetadata>>;
  beforeAll(async () => {
    metadata = await generateMetadata();
  });

  test("resolves metadataBase from NEXT_PUBLIC_SITE_URL (localhost default in tests)", () => {
    expect(metadata.metadataBase).toBeInstanceOf(URL);
    expect(String(metadata.metadataBase)).toBe("http://localhost:3000/");
  });

  test("keeps the default title and appends the site name via the template", () => {
    expect(metadata.title).toMatchObject({
      default: "Flamingo Armond",
      template: "%s | Flamingo Armond",
    });
  });

  test("declares the canonical alternate for the public landing surface", () => {
    expect(metadata.alternates?.canonical).toBe("/");
  });

  test("carries the Open Graph fields with the generated OG image", () => {
    expect(metadata.openGraph).toMatchObject({
      type: "website",
      siteName: "Flamingo Armond",
      title: "Flamingo Armond",
      description: "Swiping flashcard app.",
      url: "/",
      locale: "en_US",
      images: ["/opengraph-image"],
    });
  });

  test("maps the active locale to its Open Graph locale (ja -> ja_JP)", async () => {
    vi.mocked(getLocale).mockResolvedValueOnce("ja");
    const jaMetadata = await generateMetadata();
    expect(jaMetadata.openGraph).toMatchObject({ locale: "ja_JP" });
  });

  test("carries the Twitter Card fields with the generated OG image", () => {
    expect(metadata.twitter).toMatchObject({
      card: "summary_large_image",
      title: "Flamingo Armond",
      description: "Swiping flashcard app.",
      images: ["/opengraph-image"],
    });
  });
});

describe("viewport metadata", () => {
  // In dark mode, iOS can flash a black canvas when the standalone PWA opens.
  test("pins the scheme to light so a dark-mode iOS PWA does not flash a black canvas", () => {
    expect(viewport.colorScheme).toBe("light");
  });

  test("keeps the brand theme color", () => {
    expect(viewport.themeColor).toBe("#FF6F79");
    expect(manifest().background_color).toBe(viewport.themeColor);
    expect(manifest().theme_color).toBe(viewport.themeColor);
  });
});
