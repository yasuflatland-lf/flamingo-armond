import type { Metadata } from "next";
import { graphql } from "@/generated";
import type { AdminRolesPageQuery as AdminRolesPageQueryType } from "@/generated/graphql";
import { redirectIfAuthError } from "@/lib/apollo/graphql-errors";
import { gqlFetch } from "@/lib/apollo/server";
import { AdminRolesClient } from "./admin-roles-client";

// Admin-only route — must not be indexed.
export const metadata: Metadata = {
  title: "Roles",
  robots: { index: false, follow: false },
};

/**
 * admin/layout.tsx enforces the admin gate for every /admin route, so no
 * additional auth check is needed here.
 */
const AdminRolesPageQuery = graphql(`
  query AdminRolesPage {
    roles {
      id
      name
    }
  }
`);

export default async function AdminRolesPage() {
  let data: AdminRolesPageQueryType;
  try {
    data = await gqlFetch(AdminRolesPageQuery, { revalidate: 0 });
  } catch (err) {
    // Admin pages redirect to "/" (not "/login"), matching admin/layout.tsx
    // and admin/users/page.tsx. UNAUTHENTICATED / FORBIDDEN fold into the same
    // redirect path; everything else is logged (PII-redacted) and rethrown.
    redirectIfAuthError(err, "/", { forbidden: true });
    console.error("[admin/roles] gqlFetch failed:", {
      name: err instanceof Error ? err.name : "unknown",
    });
    throw err;
  }
  return <AdminRolesClient initialRoles={data.roles} />;
}
