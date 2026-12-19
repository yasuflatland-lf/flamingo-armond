import type { Metadata } from "next";
import { graphql } from "@/generated";
import type { MeQuery as MeQueryType } from "@/generated/graphql";
import { redirectIfAuthError } from "@/lib/apollo/graphql-errors";
import { gqlFetch } from "@/lib/apollo/server";
import { requireAuthenticated } from "@/lib/supabase/auth-status";
import { ProfilePageClient } from "./profile-page-client";

export const metadata: Metadata = { title: "Profile" };

// Core profile every viewer needs. Deliberately excludes newCardRatio: that
// field backs only the admin-only slider, so its availability must never gate
// the core profile load. It is fetched separately in MeNewCardRatioQuery below.
const MeQuery = graphql(`
  query Me {
    me {
      id
      displayName
      bio
      avatarUrl
      learnDisplayMode
    }
  }
`);

// newCardRatio backs the admin-only new-card-ratio slider. It is fetched
// separately, and only for admins, so a backend that cannot yet serve the field
// — e.g. during a rolling deploy where the frontend ships this query before the
// backend serves it — leaves the ratio unavailable while the rest of the
// profile remains usable.
const MeNewCardRatioQuery = graphql(`
  query MeNewCardRatio {
    me {
      id
      newCardRatio {
        numerator
        denominator
      }
    }
  }
`);

export default async function ProfilePage() {
  const auth = await requireAuthenticated("/login");

  let data: MeQueryType;
  try {
    data = await gqlFetch(MeQuery, { revalidate: 0 });
  } catch (err) {
    redirectIfAuthError(err, "/login");
    console.error("[profile] gqlFetch failed:", {
      name: err instanceof Error ? err.name : "unknown",
    });
    throw err;
  }
  if (!data.me) {
    throw new Error("/profile: me returned null with no error");
  }

  // The admin-only ratio is a secondary, optional fetch. A genuine
  // UNAUTHENTICATED (session expired between the two fetches) still redirects to
  // /login, keeping the repo-wide auth-gated-RSC invariant. Any OTHER failure —
  // notably a backend that cannot serve the field yet (schema desync raises a
  // validation error, not UNAUTHENTICATED) — leaves the ratio unavailable so
  // the core profile stays up. The backend supplies the default for unset ratios.
  let newCardRatio: { numerator: number; denominator: number } | null = null;
  if (auth.isAdmin) {
    try {
      const ratioData = await gqlFetch(MeNewCardRatioQuery, { revalidate: 0 });
      newCardRatio = ratioData.me?.newCardRatio ?? null;
    } catch (err) {
      redirectIfAuthError(err, "/login");
      console.error("[profile] newCardRatio fetch failed", {
        name: err instanceof Error ? err.name : "unknown",
      });
    }
  }

  return (
    <ProfilePageClient
      email={auth.email}
      initial={{
        displayName: data.me.displayName ?? "",
        bio: data.me.bio ?? "",
      }}
      displayMode={data.me.learnDisplayMode}
      newCardRatio={newCardRatio}
      isAdmin={auth.isAdmin}
    />
  );
}
