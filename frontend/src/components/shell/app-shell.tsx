"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Menu, X, RefreshCw } from "lucide-react";
import { NAV } from "@/lib/nav";
import { cn } from "@/lib/cn";
import { Logo } from "./logo";
import { ThemeToggle } from "./theme";
import { SystemProvider, useSystem } from "@/components/px/system-context";
import { StatusDot } from "@/components/px/badges";

function Sidebar({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  return (
    <nav aria-label="Primary" className="flex h-full flex-col">
      <div className="flex h-14 shrink-0 items-center border-b border-line px-4">
        <Link href="/" onClick={onNavigate} className="rounded">
          <Logo />
        </Link>
      </div>
      <div className="flex-1 overflow-y-auto px-2 py-3">
        {NAV.map((group) => (
          <div key={group.label} className="mb-4">
            <p className="px-2 pb-1 text-[11px] font-medium text-fg-faint">{group.label}</p>
            <ul>
              {group.items.map((item) => {
                const active = item.href === "/" ? pathname === "/" : pathname === item.href || pathname.startsWith(item.href + "/");
                const Icon = item.icon;
                return (
                  <li key={item.href}>
                    <Link
                      href={item.href}
                      onClick={onNavigate}
                      aria-current={active ? "page" : undefined}
                      className={cn(
                        "group flex items-center gap-2.5 rounded-md px-2 py-1.5 text-[13px] transition-colors",
                        active ? "bg-panel-2 text-fg shadow-[inset_2px_0_0_var(--accent)]" : "text-fg-muted hover:bg-panel hover:text-fg",
                      )}
                    >
                      <Icon className={cn("size-4 shrink-0", active ? "text-accent" : "text-fg-faint group-hover:text-fg-muted")} aria-hidden />
                      <span className="truncate">{item.label}</span>
                      {item.flagship && <span className="ml-auto size-1.5 rounded-full bg-accent" title="Flagship laboratory" aria-label="Flagship" />}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </div>
      <SidebarStatus />
    </nav>
  );
}

function SidebarStatus() {
  const sys = useSystem();
  const online = sys.apiOnline;
  return (
    <div className="shrink-0 border-t border-line px-4 py-3 text-[11px] text-fg-muted">
      <div className="flex items-center justify-between gap-2">
        <span className="flex items-center gap-2">
          <StatusDot s={online === null ? "unknown" : online ? "available" : "offline"} />
          {online === null ? "Checking API…" : online ? `API ${sys.health?.version ?? ""}` : "API offline"}
        </span>
        <button onClick={sys.reload} className="rounded p-1 hover:bg-panel-2 hover:text-fg" aria-label="Re-check API status">
          <RefreshCw className="size-3" aria-hidden />
        </button>
      </div>
      {sys.caps && (
        <p className="mt-1 font-mono text-fg-faint">
          profile: {sys.caps.profile} · workers: {sys.caps.labWorker.reachable ? sys.caps.labWorker.workers : 0}
        </p>
      )}
    </div>
  );
}

function DemoBanner() {
  const sys = useSystem();
  if (sys.caps?.profile !== "demo") return null;
  return (
    <div className="border-b border-info/30 bg-info/5 px-4 py-1.5 text-center text-xs text-info">
      Restricted public demonstration: laboratory views replay clearly labelled prerecorded captures; arbitrary networking is disabled.
    </div>
  );
}

export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  // The drawer belongs to the page it was opened on, so navigating closes it without an effect.
  const [openOn, setOpenOn] = React.useState<string | null>(null);
  const open = openOn === pathname;
  const setOpen = (v: boolean) => setOpenOn(v ? pathname : null);

  return (
    <SystemProvider>
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-2 focus:top-2 focus:z-50 focus:rounded focus:bg-panel focus:px-3 focus:py-2">
        Skip to content
      </a>
      <div className="flex min-h-dvh">
        <aside className="sticky top-0 hidden h-dvh w-64 shrink-0 border-r border-line bg-bg-raised lg:block">
          <Sidebar />
        </aside>
        {open && (
          <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label="Navigation">
            <button className="absolute inset-0 bg-black/60" aria-label="Close navigation" onClick={() => setOpen(false)} />
            <aside className="absolute inset-y-0 left-0 w-72 max-w-[85vw] border-r border-line bg-bg-raised">
              <Sidebar onNavigate={() => setOpen(false)} />
            </aside>
          </div>
        )}
        <div className="flex min-w-0 flex-1 flex-col">
          <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-line bg-bg/90 px-4 backdrop-blur lg:px-6">
            <button className="rounded-md p-2 text-fg-muted hover:bg-panel-2 lg:hidden" aria-label={open ? "Close navigation" : "Open navigation"} onClick={() => setOpen(!open)}>
              {open ? <X className="size-5" /> : <Menu className="size-5" />}
            </button>
            <Link href="/" className="lg:hidden">
              <span className="text-sm font-semibold">
                Protocol<span className="text-accent">X</span>
              </span>
            </Link>
            <div className="ml-auto flex items-center gap-1">
              <TopStatus />
              <ThemeToggle />
            </div>
          </header>
          <DemoBanner />
          <main id="main" className="mx-auto w-full max-w-[1400px] flex-1 px-4 py-6 lg:px-8">
            {children}
          </main>
          <footer className="border-t border-line px-4 py-3 text-[11px] text-fg-faint lg:px-8">
            ProtocolX — open-source student research project. Not affiliated with any protocol vendor or standards body. Apache-2.0.
          </footer>
        </div>
      </div>
    </SystemProvider>
  );
}

function TopStatus() {
  const sys = useSystem();
  const pick = ["http3", "ech", "netem", "pcap"];
  if (!sys.caps) return null;
  return (
    <Link href="/capabilities" className="mr-2 hidden items-center gap-3 rounded-md px-2 py-1 text-[11px] text-fg-muted hover:bg-panel-2 md:flex" aria-label="Capability summary">
      {pick.map((id) => {
        const c = sys.capability(id);
        return (
          <span key={id} className="flex items-center gap-1.5 font-mono">
            <StatusDot s={c?.status ?? "unknown"} />
            {id}
          </span>
        );
      })}
    </Link>
  );
}
