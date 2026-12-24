import { SWIPE_SESSION_GRID_CLASS } from "@/app/learn/[cardgroupId]/_components/swipe-session";
import { Skeleton } from "@/components/ui/skeleton";

// Match SwipeSession to prevent layout shifts when streamed content arrives.
export function LearnSkeleton() {
  return (
    <section className={SWIPE_SESSION_GRID_CLASS} aria-busy="true" aria-label="Loading flashcards">
      <div aria-hidden="true" />

      <div className="relative flex min-h-0 items-center justify-center overflow-hidden">
        <Skeleton className="aspect-[3/4] w-full max-w-md" />
      </div>

      <div className="flex items-center justify-center gap-3 py-2">
        <Skeleton className="h-12 w-20" />
        <Skeleton className="h-12 w-20" />
        <Skeleton className="h-12 w-20" />
      </div>
    </section>
  );
}
