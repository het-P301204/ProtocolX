import Link from "next/link";

export default function NotFound() {
  return (
    <div className="flex min-h-[50vh] flex-col items-center justify-center text-center">
      <p className="font-mono text-sm text-accent">404</p>
      <h1 className="mt-2 text-xl font-semibold text-fg">No route to host</h1>
      <p className="mt-1 text-sm text-fg-muted">That page does not exist in ProtocolX.</p>
      <Link href="/" className="mt-4 text-sm text-accent hover:underline">
        Back to the dashboard
      </Link>
    </div>
  );
}
