"use client";

import * as React from "react";
import { Copy, Loader2, Wand2, Check } from "lucide-react";
import { api } from "@/lib/api";
import { useAction } from "@/lib/hooks";
import type { ConfigRequest } from "@/lib/types";
import { Card, CardBody, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/form";
import { Switch } from "@/components/ui/switch";
import { Tabs } from "@/components/ui/tabs";
import { Callout, Code } from "@/components/ui/misc";
import { ErrorState } from "@/components/px/states";
import { validateTarget } from "@/components/px/target-form";

export function ConfigStudio() {
  const [req, setReq] = React.useState<ConfigRequest>({ server: "caddy", http3: true, hsts: true, ech: false, pq: true, domain: "example.com" });
  const [domainErr, setDomainErr] = React.useState<string | null>(null);
  const [copied, setCopied] = React.useState(false);
  const gen = useAction((r: ConfigRequest) => api.generateConfig(r));
  const set = <K extends keyof ConfigRequest>(k: K, v: ConfigRequest[K]) => setReq((r) => ({ ...r, [k]: v }));
  return (
    <div className="grid gap-4 lg:grid-cols-[340px_minmax(0,1fr)]">
      <Card>
        <CardHeader title="Options" />
        <CardBody className="space-y-4">
          <div>
            <p className="mb-1 text-xs font-medium text-fg-muted">Server</p>
            <Tabs value={req.server} onChange={(v) => set("server", v)} items={[{ value: "caddy", label: "Caddy" }, { value: "nginx", label: "nginx" }]} />
          </div>
          <Field label="Domain" htmlFor="cfg-domain">
            <Input id="cfg-domain" value={req.domain} onChange={(e) => set("domain", e.target.value)} className="font-mono" />
          </Field>
          <Switch checked={req.http3} onChange={(v) => set("http3", v)} label="Enable HTTP/3 (QUIC, UDP 443)" />
          <Switch checked={req.hsts} onChange={(v) => set("hsts", v)} label="HSTS" description="Only enable once HTTPS works everywhere on the domain." />
          <Switch checked={req.pq} onChange={(v) => set("pq", v)} label="Prefer hybrid PQ key exchange" description="Where the server's TLS library supports X25519MLKEM768." />
          <Switch checked={req.ech} onChange={(v) => set("ech", v)} label="ECH" description="Requires server support and publishing an HTTPS DNS record." />
          <Button
            variant="primary"
            disabled={gen.loading}
            onClick={() => {
              const e = validateTarget(req.domain);
              setDomainErr(e);
              if (!e) gen.run(req);
            }}
          >
            {gen.loading ? <Loader2 className="animate-spin" /> : <Wand2 />} Generate
          </Button>
          {domainErr && <p className="text-xs text-bad">{domainErr}</p>}
        </CardBody>
      </Card>
      <div className="space-y-4">
        {gen.error && <ErrorState error={gen.error} />}
        {gen.data ? (
          <Card>
            <CardHeader
              title={req.server === "caddy" ? "Caddyfile" : "nginx.conf (server block)"}
              actions={
                <Button
                  size="sm"
                  onClick={async () => {
                    await navigator.clipboard.writeText(gen.data!.config);
                    setCopied(true);
                    setTimeout(() => setCopied(false), 1500);
                  }}
                >
                  {copied ? <Check /> : <Copy />} {copied ? "Copied" : "Copy"}
                </Button>
              }
            />
            <CardBody className="space-y-3">
              <Code className="max-h-[480px]">{gen.data.config}</Code>
              {gen.data.notes.length > 0 && (
                <ul className="list-disc space-y-1 pl-4 text-xs text-fg-muted">
                  {gen.data.notes.map((n, i) => (
                    <li key={i}>{n}</li>
                  ))}
                </ul>
              )}
            </CardBody>
          </Card>
        ) : (
          <Callout tone="info" title="Generated configuration is a starting point">
            Review it against your server version and test it with the Website Protocol Scanner after deploying. Verify the server actually negotiates
            what you configured.
          </Callout>
        )}
      </div>
    </div>
  );
}
