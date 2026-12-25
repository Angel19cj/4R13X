"use client";

import * as React from "react";

import { toast } from "sonner";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { t } from "@/i18n";
import { api } from "@/lib/api";

export function PrivacyGatewayCard() {
  const [on, setOn] = React.useState<boolean | null>(null);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    let alive = true;
    void (async () => {
      try {
        const s = await api.settings();
        if (alive) setOn(Boolean(s.privacy_gateway));
      } catch (e) {
        if (alive) setError((e as Error).message);
      }
    })();
    return () => {
      alive = false;
    };
  }, []);

  const toggle = async (next: boolean) => {
    const prev = on;
    setBusy(true);
    setError("");
    setOn(next);
    try {
      await api.setSettings({ privacy_gateway: next });
      toast.success(t("Saved"));
    } catch (e) {
      setOn(prev ?? false);
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Card data-testid="privacy-gateway-settings">
      <CardHeader>
        <CardTitle>{t("Privacy gateway")}</CardTitle>
        <CardDescription>
          {t(
            "When on, target IP addresses in requests to the model provider are replaced with reversible tokens and restored in the response, so the provider sees fewer of the target's identifiers. A privacy aid, not a security boundary; applies to model providers built afterwards.",
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex items-center gap-3">
          <Switch id="privacy-gateway" checked={on ?? false} disabled={busy || on === null} onCheckedChange={toggle} />
          <Label htmlFor="privacy-gateway">{t("Mask target IPs sent to the model provider")}</Label>
        </div>
        {error && (
          <p role="alert" className="break-words text-sm text-destructive">
            {error}
          </p>
        )}
      </CardContent>
    </Card>
  );
}
