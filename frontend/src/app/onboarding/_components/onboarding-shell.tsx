import type { ReactNode } from "react";
import { FlamingoMark } from "@/components/brand/flamingo-mark";

interface OnboardingShellProps {
  heading: string;
  subline?: string;
  children: ReactNode;
}

// Keep the shell presentational so it can render in either a server or client subtree.
export function OnboardingShell({ heading, subline, children }: OnboardingShellProps) {
  return (
    <div className="mx-auto max-w-2xl px-6 py-12 text-center sm:py-16">
      <FlamingoMark aria-hidden="true" className="mx-auto size-12" />
      <h1 className="mt-5 text-2xl font-semibold leading-[1.35] sm:text-3xl">{heading}</h1>
      {subline ? (
        <p className="mt-2 text-base leading-[1.7] tracking-[0.01em] text-muted-foreground sm:text-[17px]">
          {subline}
        </p>
      ) : null}
      {children}
    </div>
  );
}
