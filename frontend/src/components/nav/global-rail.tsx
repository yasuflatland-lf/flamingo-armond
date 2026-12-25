"use client";

import { LogOut } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useTranslations } from "next-intl";
import { useEffect, useRef } from "react";
import { FlamingoMark } from "@/components/brand/flamingo-mark";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar";
import { HeaderSignInLink } from "./header-sign-in-link";
import {
  ADMIN_NAV_ITEMS,
  CORE_NAV_ITEMS,
  FOOTER_NAV_ITEMS,
  matchesRoute,
  resolveActiveItem,
} from "./nav-items";
import { useLogout } from "./use-logout";

interface GlobalRailProps {
  user: { email: string | null } | null;
  isAdmin: boolean;
}

// Delay closing to avoid flicker when crossing the rail boundary.
const HOVER_CLOSE_DELAY_MS = 150;

export function GlobalRail({ user, isAdmin }: GlobalRailProps) {
  const t = useTranslations("Nav");
  const pathname = usePathname();
  const { state, setOpen } = useSidebar();
  const logout = useLogout();

  // Use a ref to avoid an async update dropping a pointerenter in the same frame as the timeout.
  const hoverCloseTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const clearHoverTimer = () => {
    if (hoverCloseTimerRef.current !== null) {
      clearTimeout(hoverCloseTimerRef.current);
      hoverCloseTimerRef.current = null;
    }
  };

  useEffect(() => {
    return () => {
      if (hoverCloseTimerRef.current !== null) {
        clearTimeout(hoverCloseTimerRef.current);
        hoverCloseTimerRef.current = null;
      }
    };
  }, []);

  const handlePointerEnter = () => {
    clearHoverTimer();
    if (state === "collapsed") {
      setOpen(true);
    }
  };

  const handlePointerLeave = () => {
    clearHoverTimer();
    hoverCloseTimerRef.current = setTimeout(() => {
      setOpen(false);
      hoverCloseTimerRef.current = null;
    }, HOVER_CLOSE_DELAY_MS);
  };

  const active = resolveActiveItem(pathname);

  const matchedAnyAdmin = ADMIN_NAV_ITEMS.some((i) => matchesRoute(pathname, i.href));
  const fallbackToUsers = !matchedAnyAdmin && matchesRoute(pathname, "/admin");

  return (
    <Sidebar
      collapsible="icon"
      onPointerEnter={handlePointerEnter}
      onPointerLeave={handlePointerLeave}
    >
      <SidebarHeader>
        <div className="flex size-8 items-center justify-center">
          <Link href="/" aria-label={t("flamingoHome")} className="shrink-0 leading-none">
            <FlamingoMark className="size-7" aria-hidden="true" />
          </Link>
        </div>
      </SidebarHeader>

      {user !== null && (
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupContent>
              <SidebarMenu>
                {CORE_NAV_ITEMS.map((item) => {
                  const isItemActive = active === item.labelKey;
                  const Icon = item.icon;
                  return (
                    <SidebarMenuItem key={item.href}>
                      <SidebarMenuButton asChild isActive={isItemActive} tooltip={t(item.labelKey)}>
                        <Link href={item.href} aria-current={isItemActive ? "page" : undefined}>
                          <Icon aria-hidden="true" />
                          <span>{t(item.labelKey)}</span>
                        </Link>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  );
                })}

                {isAdmin &&
                  ADMIN_NAV_ITEMS.map((item) => {
                    const isItemActive =
                      matchesRoute(pathname, item.href) ||
                      (item.href === "/admin/users" && fallbackToUsers);
                    const Icon = item.icon;
                    return (
                      <SidebarMenuItem key={item.href}>
                        <SidebarMenuButton
                          asChild
                          isActive={isItemActive}
                          tooltip={t(item.labelKey)}
                        >
                          <Link href={item.href} aria-current={isItemActive ? "page" : undefined}>
                            <Icon aria-hidden="true" />
                            <span>{t(item.labelKey)}</span>
                          </Link>
                        </SidebarMenuButton>
                      </SidebarMenuItem>
                    );
                  })}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        </SidebarContent>
      )}

      {user !== null && (
        <SidebarFooter>
          <SidebarMenu>
            {FOOTER_NAV_ITEMS.map((item) => {
              const isItemActive = matchesRoute(pathname, item.href);
              const Icon = item.icon;
              return (
                <SidebarMenuItem key={item.href}>
                  <SidebarMenuButton asChild isActive={isItemActive} tooltip={t(item.labelKey)}>
                    <Link href={item.href} aria-current={isItemActive ? "page" : undefined}>
                      <Icon aria-hidden="true" />
                      <span>{t(item.labelKey)}</span>
                    </Link>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              );
            })}

            <SidebarMenuItem>
              <SidebarMenuButton type="button" onClick={logout} tooltip={t("logout")}>
                <LogOut aria-hidden="true" />
                <span>{t("logout")}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarFooter>
      )}

      {user === null && pathname !== "/login" && (
        <SidebarFooter>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton asChild tooltip={t("signIn")}>
                <HeaderSignInLink />
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarFooter>
      )}
    </Sidebar>
  );
}
