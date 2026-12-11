// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

"use client";

import { useEffect, useState } from "react";
import type { Lang } from "@/lib/site";
import statusData from "@/data/status.json";
import type { StatusPayload } from "@/app/api/status/status";

export interface ServiceStatus {
  id: string;
  name: string;
  url: string;
  target: string;
  kind: "http" | "ws";
  status: "operational" | "degraded" | "down";
  latencyMs: number;
}


const LABELS: Record<
  Lang,
  {
    source: string;
    updated: string;
    github: string;
    stars: string;
    forks: string;
    issues: string;
    version: string;
    operational: string;
    degraded: string;
    down: string;
    latency: string;
    live: string;
    static: string;
    liveNote: string;
  }
> = {
  en: {
    source: "Data source",
    updated: "Last checked",
    github: "GitHub",
    stars: "Stars",
    forks: "Forks",
    issues: "Open issues",
    version: "Latest release",
    operational: "Operational",
    degraded: "Degraded",
    down: "Down",
    latency: "latency",
    live: "Live",
    static: "Static",
    liveNote:
      "This page checks services and GitHub when loaded. If live telemetry is unavailable, it shows the dated static snapshot and labels it Static.",
  },
  id: {
    source: "Sumber data",
    updated: "Terakhir diperiksa",
    github: "GitHub",
    stars: "Bintang",
    forks: "Fork",
    issues: "Issue terbuka",
    version: "Rilis terbaru",
    operational: "Beroperasi",
    degraded: "Menurun",
    down: "Gangguan",
    latency: "latensi",
    live: "Live",
    static: "Statis",
    liveNote:
      "Halaman ini memeriksa layanan dan GitHub saat dibuka. Jika live telemetry tidak tersedia, halaman menampilkan snapshot statis bertanggal dan memberi label Statis.",
  },
};

function isStatusPayload(value: unknown): value is StatusPayload {
  if (!value || typeof value !== "object") return false;
  const payload = value as Partial<StatusPayload>;
  return (
    (payload.source === "live" || payload.source === "static") &&
    typeof payload.updatedAt === "string" &&
    !!payload.github &&
    typeof payload.github.stars === "number" &&
    typeof payload.github.forks === "number" &&
    typeof payload.github.openIssues === "number" &&
    typeof payload.github.version === "string" &&
    Array.isArray(payload.services)
  );
}

export default function StatusView({ lang }: { lang: Lang }) {
  const t = LABELS[lang];
  const [data, setData] = useState<StatusPayload>(statusData as StatusPayload);

  useEffect(() => {
    let active = true;
    fetch("/api/status/", { cache: "no-store" })
      .then((response) => (response.ok ? response.json() : Promise.reject(new Error("status unavailable"))))
      .then((payload: unknown) => {
        if (!active || !isStatusPayload(payload)) return;
        setData(payload);
      })
      .catch(() => {
        // Keep the versioned static baseline when live telemetry is unavailable.
      });

    return () => {
      active = false;
    };
  }, []);

  const updated = data.updatedAt ? new Date(data.updatedAt) : null;
  const isLive = data.source === "live";

  return (
    <section className="content-section">
      <div className="container container-narrow">
        <div className="single-content">
          <div className="status-summary">
            <span className={`badge ${isLive ? "badge-success" : "badge-orange"}`}>
              {isLive ? `● ${t.live}` : `● ${t.static}`}
            </span>
            <span className="status-summary-updated">
              {t.updated}:{" "}
              {updated
                ? updated.toLocaleString(lang === "id" ? "id-ID" : "en-US", {
                    dateStyle: "medium",
                    timeStyle: "short",
                  })
                : "—"}
            </span>
          </div>

          {isLive && <p className="status-note">{t.liveNote}</p>}

          <h2>{t.github}</h2>
          <div className="status-stats-grid">
            <div className="status-stat">
              <span className="status-stat-value">{data.github.stars?.toLocaleString() ?? "—"}</span>
              <span className="status-stat-label">{t.stars}</span>
            </div>
            <div className="status-stat">
              <span className="status-stat-value">{data.github.forks?.toLocaleString() ?? "—"}</span>
              <span className="status-stat-label">{t.forks}</span>
            </div>
            <div className="status-stat">
              <span className="status-stat-value">{data.github.openIssues?.toLocaleString() ?? "—"}</span>
              <span className="status-stat-label">{t.issues}</span>
            </div>
            <div className="status-stat">
              <span className="status-stat-value">v{data.github.version ?? "—"}</span>
              <span className="status-stat-label">{t.version}</span>
            </div>
          </div>

          <h2>{lang === "id" ? "Status Layanan" : "Service Status"}</h2>
          <div className="status-grid">
            {data.services.map((s) => {
              const label =
                s.status === "down" ? t.down : s.status === "degraded" ? t.degraded : t.operational;
              const badgeClass =
                s.status === "down"
                  ? "badge-red"
                  : s.status === "degraded"
                    ? "badge-orange"
                    : "badge-success";
              return (
                <div key={s.id} className="status-card">
                  <span className={`status-dot ${s.status}`} />
                  <div>
                    <h4>{s.name}</h4>
                    <p>
                      {s.kind === "ws" ? "WebSocket" : "HTTP"}
                      {s.latencyMs > 0 ? ` · ${s.latencyMs}ms ${t.latency}` : ""}
                    </p>
                  </div>
                  <span className={`badge ${badgeClass}`}>{label}</span>
                </div>
              );
            })}
          </div>

          <h2>{lang === "id" ? "Riwayat Insiden" : "Incident History"}</h2>
          <p>
            {lang === "id"
              ? "Belum ada insiden besar yang dilaporkan. Halaman ini akan diperbarui jika terjadi gangguan layanan."
              : "No major incidents have been reported. This page will be updated if any service disruptions occur."}
          </p>

          <h2>{lang === "id" ? "Jaminan Uptime" : "Uptime Guarantee"}</h2>
          <p>
            {lang === "id"
              ? "NAEOS adalah tool CLI open-source yang berjalan di lokal. Website dan infrastruktur dikelola dengan upaya terbaik."
              : "NAEOS is an open-source CLI tool that runs locally. The website and infrastructure are maintained on a best-effort basis."}
          </p>

          <hr />

          <p>
            {lang === "id" ? (
              <>
                <strong>Mengalami masalah?</strong>{" "}
                <a href="https://github.com/NAEOS-foundation/naeos/issues/new">
                  Buka issue GitHub
                </a>{" "}
                atau hubungi kami di <code>support@naeos.dev</code>.
              </>
            ) : (
              <>
                <strong>Experiencing an issue?</strong>{" "}
                <a href="https://github.com/NAEOS-foundation/naeos/issues/new">
                  Open a GitHub issue
                </a>{" "}
                or contact us at <code>support@naeos.dev</code>.
              </>
            )}
          </p>
        </div>
      </div>
    </section>
  );
}
