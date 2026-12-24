import type { Metadata } from "next";
import { graphql } from "@/generated";
import type { MeQuery as MeQueryType } from "@/generated/graphql";
import { redirectIfAuthError } from "@/lib/apollo/graphql-errors";
import { gqlFetch } from "@/lib/apollo/server";
import { requireAuthenticated } from "@/lib/supabase/auth-status";
import { ProfilePageClient } from "./profile-page-client";

export const metadata: Metadata = { title: "Profile" };

const MeQuery = graphql(`
  query Me {
    me {
      id
      displayName
      bio
      learnDisplayMode
    }
  }
`);

// During a rolling deploy, the backend may lack newCardRatio while the rest of the profile is available.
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

  // The session can expire between requests.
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
