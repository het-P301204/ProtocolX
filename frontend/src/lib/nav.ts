import {
  LayoutDashboard,
  Rocket,
  Gauge,
  Network,
  Workflow,
  ShieldCheck,
  Timer,
  ScanSearch,
  Zap,
  Globe,
  Lock,
  FileBadge,
  Server,
  GitBranch,
  Binary,
  Shuffle,
  Radio,
  Activity,
  Eye,
  Columns2,
  ClipboardCheck,
  ListChecks,
  Compass,
  Settings2,
  History,
  Telescope,
  Clock,
  BookOpen,
  FileText,
  Terminal,
  GitPullRequest,
  Settings,
  Info,
  type LucideIcon,
} from "lucide-react";

export interface NavItem {
  href: string;
  label: string;
  icon: LucideIcon;
  /** capability ids the page needs to run its interactive parts (informational in the sidebar) */
  requires?: string[];
  flagship?: boolean;
  description: string;
}

export interface NavGroup {
  label: string;
  items: NavItem[];
}

export const NAV: NavGroup[] = [
  {
    label: "Overview",
    items: [
      { href: "/", label: "Dashboard", icon: LayoutDashboard, description: "Measured results, capability status and running jobs." },
      { href: "/quick-start", label: "Quick Start", icon: Rocket, description: "Install, choose a profile and run your first experiment." },
      { href: "/capabilities", label: "Capability Centre", icon: Gauge, description: "What this deployment can actually run, and why." },
    ],
  },
  {
    label: "Flagship laboratories",
    items: [
      { href: "/labs/network-simulation", label: "Network Simulation Lab", icon: Network, flagship: true, requires: ["netns", "netem"], description: "Real netem impairment applied to isolated namespaces; measured HTTP/1.1, HTTP/2 and HTTP/3." },
      { href: "/labs/handshakes", label: "Live Handshake Visualizer", icon: Workflow, flagship: true, description: "Replay captured TCP, TLS and QUIC handshakes event by event." },
      { href: "/labs/ech", label: "ECH Privacy Lab", icon: ShieldCheck, flagship: true, requires: ["ech"], description: "Conventional HTTPS vs ECH vs encrypted DNS — what a network observer sees." },
      { href: "/labs/benchmark", label: "HTTP/3 Benchmark Lab", icon: Timer, flagship: true, description: "Reproducible HTTP/1.1 vs HTTP/2 vs HTTP/3 comparisons with full statistics." },
    ],
  },
  {
    label: "Protocol inspection",
    items: [
      { href: "/inspect/scanner", label: "Website Protocol Scanner", icon: ScanSearch, description: "Low-impact transport assessment of a public website." },
      { href: "/inspect/quic", label: "QUIC Inspector", icon: Zap, description: "QUIC version, transport parameters and qlog events from a real connection." },
      { href: "/inspect/http", label: "HTTP Inspector", icon: Globe, description: "Negotiated HTTP version, headers, timing and redirects." },
      { href: "/inspect/tls", label: "TLS Inspector", icon: Lock, description: "TLS version, cipher suite, key exchange group and certificate trust." },
      { href: "/inspect/certificates", label: "Certificate Explorer", icon: FileBadge, description: "Chain inspection, extensions and expiry timeline." },
      { href: "/inspect/dns", label: "DNS Security Centre", icon: Server, description: "DNS, DoT, DoH, DoQ, DNSSEC and HTTPS/SVCB records." },
      { href: "/inspect/fallback", label: "Protocol Fallback Inspector", icon: GitBranch, description: "Observed protocol negotiation and fallback, step by step." },
    ],
  },
  {
    label: "Advanced laboratories",
    items: [
      { href: "/advanced/packets", label: "Packet Explorer", icon: Binary, description: "Inspect pcap, pcapng and qlog files locally." },
      { href: "/advanced/migration", label: "Connection Migration Lab", icon: Shuffle, requires: ["quic"], description: "Switch a live QUIC connection between paths." },
      { href: "/advanced/webtransport", label: "WebTransport Lab", icon: Radio, requires: ["webtransport"], description: "Streams and datagrams over HTTP/3 from your browser." },
      { href: "/advanced/congestion", label: "Congestion Control Lab", icon: Activity, requires: ["netns", "netem"], description: "CUBIC, BBR and Reno under controlled conditions." },
      { href: "/advanced/observer", label: "Network Observer Mode", icon: Eye, description: "Who can see which metadata, from each vantage point." },
      { href: "/advanced/compare", label: "Protocol Comparison Studio", icon: Columns2, description: "Compare benchmark runs and handshake sessions side by side." },
    ],
  },
  {
    label: "Security and assurance",
    items: [
      { href: "/assurance/assessment", label: "Transport Security Assessment", icon: ClipboardCheck, description: "Evidence-driven findings with transparent scoring." },
      { href: "/assurance/controls", label: "Technical Control Mapping", icon: ListChecks, description: "Map verified observations to control areas." },
      { href: "/assurance/advisor", label: "Migration Advisor", icon: Compass, description: "Phased modernisation recommendations from an assessment." },
      { href: "/assurance/config", label: "Configuration Studio", icon: Settings2, description: "Generate Caddy or nginx transport configuration." },
      { href: "/assurance/history", label: "Assessment History", icon: History, description: "Every stored assessment, with exports." },
    ],
  },
  {
    label: "Research and resources",
    items: [
      { href: "/research/observatory", label: "Internet Observatory", icon: Telescope, description: "Aggregates across the endpoints you have assessed." },
      { href: "/research/time-machine", label: "Internet Time Machine", icon: Clock, description: "How web transport evolved, milestone by milestone." },
      { href: "/research/reference", label: "Protocol Reference Library", icon: BookOpen, description: "The standards ProtocolX is built around." },
      { href: "/reports", label: "Reports", icon: FileText, description: "Exportable assessment and benchmark reports." },
      { href: "/docs/cli", label: "CLI Documentation", icon: Terminal, description: "The protocolx command-line tool." },
      { href: "/docs/ci", label: "CI/CD Integration", icon: GitPullRequest, description: "Run transport checks in your pipeline." },
      { href: "/settings", label: "Settings", icon: Settings, description: "Theme, default resolver and sample data." },
      { href: "/about", label: "About ProtocolX", icon: Info, description: "Project scope, licence and limitations." },
    ],
  },
];

export const ALL_ROUTES = NAV.flatMap((g) => g.items.map((i) => i.href));

export function findNav(href: string): NavItem | undefined {
  for (const g of NAV) for (const i of g.items) if (i.href === href) return i;
  return undefined;
}
