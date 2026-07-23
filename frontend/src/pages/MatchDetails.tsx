import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import { ApiError, api, type Demo } from "../api/client";
import Layout from "../components/Layout";

const winReasonLabel: Record<string, string> = {
  elimination: "Elimination",
  bomb_exploded: "Bomb exploded",
  bomb_defused: "Bomb defused",
  time_expired: "Time expired",
};

export default function MatchDetails() {
  const { id } = useParams<{ id: string }>();
  const [demo, setDemo] = useState<Demo | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [logText, setLogText] = useState<string | null>(null);

  useEffect(() => {
    if (!id) return;
    let cancelled = false;

    function poll() {
      api
        .getDemo(id!)
        .then((d) => {
          if (cancelled) return;
          setDemo(d);
          if (d.status === "uploaded" || d.status === "processing") {
            setTimeout(poll, 3000);
          }
        })
        .catch((err) => setError(err instanceof ApiError ? err.message : "Failed to load demo"));
    }
    poll();

    return () => {
      cancelled = true;
    };
  }, [id]);

  useEffect(() => {
    if (!demo || demo.status !== "ready" || !id) return;
    api
      .downloadLog(id)
      .then(({ url }) => fetch(url))
      .then((res) => res.text())
      .then(setLogText)
      .catch(() => setLogText(null));
  }, [demo, id]);

  if (error) {
    return (
      <Layout>
        <p className="text-error">{error}</p>
      </Layout>
    );
  }

  if (!demo) {
    return (
      <Layout>
        <p className="text-on-surface-variant">Loading…</p>
      </Layout>
    );
  }

  if (demo.status === "uploaded" || demo.status === "processing") {
    return (
      <Layout>
        <div className="glass-panel flex flex-col items-center gap-sm rounded-xl p-xl text-center">
          <span className="material-symbols-outlined animate-spin text-4xl text-primary">sync</span>
          <p className="font-title-md text-title-md text-on-surface">Still processing…</p>
          <p className="text-sm text-on-surface-variant">
            {demo.original_filename} is being compressed and parsed. This page will update automatically.
          </p>
        </div>
      </Layout>
    );
  }

  if (demo.status === "failed") {
    return (
      <Layout>
        <div className="glass-panel flex flex-col items-center gap-sm rounded-xl p-xl text-center">
          <span className="material-symbols-outlined text-4xl text-error">error</span>
          <p className="font-title-md text-title-md text-on-surface">Processing failed</p>
          <p className="text-sm text-error">{demo.error_message}</p>
        </div>
      </Layout>
    );
  }

  const players = demo.players ?? [];
  const team0 = players.filter((p) => p.team_index === 0);
  const team1 = players.filter((p) => p.team_index === 1);
  const rounds = demo.rounds ?? [];

  return (
    <Layout>
      <div className="flex flex-col gap-md">
        {/* Match header */}
        <section className="glass-panel flex flex-col items-center justify-between gap-md rounded-xl p-md sm:flex-row">
          <div className="flex items-center gap-md">
            <TeamScore label={demo.team0_name ?? "Team A"} score={demo.team0_score} highlight={(demo.team0_score ?? 0) > (demo.team1_score ?? 0)} />
            <div className="px-sm font-title-md text-title-md text-outline-variant">-</div>
            <TeamScore label={demo.team1_name ?? "Team B"} score={demo.team1_score} highlight={(demo.team1_score ?? 0) > (demo.team0_score ?? 0)} />
          </div>
          <div className="flex gap-lg text-right">
            <HeaderStat label="MAP" value={demo.map_name ?? "—"} />
            <HeaderStat label="DURATION" value={formatDuration(demo.duration_seconds)} mono />
          </div>
        </section>

        {/* Round timeline */}
        {rounds.length > 0 && (
          <section className="glass-panel overflow-x-auto rounded-xl p-sm">
            <div className="flex min-w-max items-center gap-1">
              <div className="mr-4 w-12 shrink-0 text-right font-label-caps text-label-caps text-on-surface-variant">RNDS</div>
              {rounds.map((r) => (
                <div
                  key={r.round_number}
                  title={`Round ${r.round_number} — ${winReasonLabel[r.win_reason] ?? r.win_reason}`}
                  className={`flex h-8 w-6 shrink-0 items-center justify-center rounded-sm border text-[10px] ${
                    r.winner_team_index === 0
                      ? "border-primary/50 bg-primary/20"
                      : r.winner_team_index === 1
                        ? "border-secondary/50 bg-secondary/20"
                        : "border-outline-variant bg-surface-container-high"
                  }`}
                >
                  {r.win_reason === "bomb_exploded" || r.win_reason === "bomb_defused" ? (
                    <span className="material-symbols-outlined text-[14px] text-error">emergency</span>
                  ) : null}
                </div>
              ))}
            </div>
          </section>
        )}

        <div className="grid grid-cols-1 gap-md xl:grid-cols-12">
          {/* Scoreboard */}
          <section className="glass-panel flex flex-col overflow-hidden rounded-xl xl:col-span-8">
            <div className="border-b border-outline-variant bg-surface-container-low p-sm">
              <h3 className="font-title-md text-title-md text-on-surface">Scoreboard</h3>
            </div>
            <div className="overflow-x-auto">
              <Scoreboard team={team0} label={demo.team0_name ?? "Team A"} />
              <Scoreboard team={team1} label={demo.team1_name ?? "Team B"} />
            </div>
          </section>

          {/* Action log */}
          <section className="glass-panel flex min-h-[300px] flex-col overflow-hidden rounded-xl xl:col-span-4">
            <div className="border-b border-outline-variant bg-surface-container-low p-sm">
              <h3 className="font-title-md text-title-md text-on-surface">Action Log</h3>
            </div>
            <pre className="flex-1 overflow-y-auto whitespace-pre-wrap p-sm font-data-mono text-[12px] text-on-surface-variant">
              {logText ?? "Loading log…"}
            </pre>
          </section>
        </div>
      </div>
    </Layout>
  );
}

function TeamScore({ label, score, highlight }: { label: string; score?: number; highlight: boolean }) {
  return (
    <div className="text-center">
      <div className="mb-1 font-data-mono text-data-mono text-on-surface-variant">{label.toUpperCase()}</div>
      <div className={`font-headline-lg text-headline-lg ${highlight ? "text-primary" : "text-on-surface"}`}>{score ?? "—"}</div>
    </div>
  );
}

function HeaderStat({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div>
      <div className="font-label-caps text-label-caps text-on-surface-variant">{label}</div>
      <div className={`text-title-md text-on-surface ${mono ? "font-data-mono" : "font-title-md"}`}>{value}</div>
    </div>
  );
}

function Scoreboard({ team, label }: { team: Demo["players"]; label: string }) {
  if (!team || team.length === 0) return null;
  return (
    <table className="w-full text-left">
      <thead className="bg-surface-container-lowest">
        <tr>
          <th className="px-sm py-2 font-label-caps text-label-caps text-on-surface-variant" colSpan={2}>
            {label}
          </th>
          <th className="px-sm py-2 text-right font-label-caps text-label-caps text-on-surface-variant">K</th>
          <th className="px-sm py-2 text-right font-label-caps text-label-caps text-on-surface-variant">D</th>
          <th className="px-sm py-2 text-right font-label-caps text-label-caps text-on-surface-variant">A</th>
          <th className="px-sm py-2 text-right font-label-caps text-label-caps text-on-surface-variant">ADR</th>
          <th className="px-sm py-2 text-right font-label-caps text-label-caps text-on-surface-variant">Rating</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-outline-variant/50">
        {team
          .slice()
          .sort((a, b) => b.kills - a.kills)
          .map((p) => (
            <tr key={p.steam_id64} className="transition-colors hover:bg-surface-container-high">
              <td className="px-sm py-3 font-title-md text-title-md text-on-surface" colSpan={2}>
                {p.player_name}
              </td>
              <td className="px-sm py-3 text-right font-data-mono text-data-mono text-primary">{p.kills}</td>
              <td className="px-sm py-3 text-right font-data-mono text-data-mono text-on-surface-variant">{p.deaths}</td>
              <td className="px-sm py-3 text-right font-data-mono text-data-mono text-on-surface">{p.assists}</td>
              <td className="px-sm py-3 text-right font-data-mono text-data-mono text-secondary">{p.adr.toFixed(1)}</td>
              <td className="px-sm py-3 text-right font-data-mono text-data-mono text-on-surface">{p.rating_approx?.toFixed(2) ?? "—"}</td>
            </tr>
          ))}
      </tbody>
    </table>
  );
}

function formatDuration(seconds?: number): string {
  if (!seconds) return "—";
  const m = Math.floor(seconds / 60);
  const s = seconds % 60;
  return `${m}:${s.toString().padStart(2, "0")}`;
}
