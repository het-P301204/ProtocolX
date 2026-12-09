import { cn } from "@/lib/cn";

/** Original ProtocolX mark: two packet paths crossing at a router node, forming an X. */
export function LogoMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={cn("size-7", className)} role="img" aria-label="ProtocolX">
      <rect x="1" y="1" width="30" height="30" rx="7" fill="var(--panel-2)" stroke="var(--line-strong)" />
      <path d="M8 8 L24 24" stroke="var(--fg-muted)" strokeWidth="2.2" strokeLinecap="round" />
      <path d="M24 8 L8 24" stroke="var(--accent)" strokeWidth="2.2" strokeLinecap="round" strokeDasharray="3.2 2.4" />
      <circle cx="8" cy="8" r="2" fill="var(--fg-muted)" />
      <circle cx="24" cy="24" r="2" fill="var(--fg-muted)" />
      <circle cx="24" cy="8" r="2" fill="var(--accent)" />
      <circle cx="8" cy="24" r="2" fill="var(--accent)" />
      <rect x="13" y="13" width="6" height="6" rx="1.5" fill="var(--bg)" stroke="var(--fg)" strokeWidth="1.4" />
    </svg>
  );
}

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("flex items-center gap-2.5", className)}>
      <LogoMark />
      <span className="leading-tight">
        <span className="block text-[15px] font-semibold tracking-tight text-fg">
          Protocol<span className="text-accent">X</span>
        </span>
        <span className="block text-[10px] text-fg-faint">Engineering the Next Internet</span>
      </span>
    </span>
  );
}
