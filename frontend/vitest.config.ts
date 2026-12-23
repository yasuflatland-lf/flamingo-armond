import { resolve } from "node:path";
import tsconfigPaths from "vite-tsconfig-paths";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [tsconfigPaths()],
  resolve: {
    alias: {
      // Vitest needs the stub to import Next.js server modules.
      "server-only": resolve(__dirname, "src/__mocks__/server-only.ts"),
    },
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.{ts,tsx}", "__tests__/**/*.test.{ts,tsx}"],
    // React Testing Library needs a global afterEach for automatic DOM cleanup.
    globals: true,
    // Node schema tests also need the shared fast-check configuration.
    setupFiles: ["src/__test-setup__/jest-dom.ts", "src/__test-setup__/fast-check.ts"],
    env: {
      BACKEND_URL: "http://localhost:1323",
      NEXT_PUBLIC_SUPABASE_URL: "http://localhost:54321",
      NEXT_PUBLIC_SUPABASE_ANON_KEY:
        "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.vitest-dummy-key-1234567890",
      // The onboarding gate needs a secret to exercise the signed-cookie path.
      ONBOARDING_GATE_SECRET: "vitest-onboarding-gate-secret-0123456789",
    },
    coverage: {
      provider: "v8",
      reporter: ["text", "html", "lcov"],
      include: ["src/**/*.{ts,tsx}"],
      exclude: [
        "src/generated/**",
        "src/**/*.test.{ts,tsx}",
        "src/__test-setup__/**",
        "src/__mocks__/**",
      ],
    },
  },
});
