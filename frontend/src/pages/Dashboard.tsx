import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, type Demo } from "../api/client";
import Layout from "../components/Layout";
import StatusBadge from "../components/StatusBadge";
import UploadDropzone from "../components/UploadDropzone";

const POLL_INTERVAL_MS = 3000;

export default function Dashboard() {
  const [demos, setDemos] = useState<Demo[] | null>(null);

  const refresh = useCallback(() => {
    api.listDemos().then(setDemos).catch(() => undefined);
  }, []);

  useEffect(() => {
    refresh();
  }, [refresh]);

  useEffect(() => {
    const hasActive = demos?.some((d) => d.status === "uploaded" || d.status === "processing");
    if (!hasActive) return;
    const timer = setInterval(refresh, POLL_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [demos, refresh]);

  const recent = demos?.slice(0, 6) ?? [];

  return (
    <Layout>
      <UploadDropzone onUploaded={(demo) => setDemos((prev) => [demo, ...(prev ?? [])])} />

      <div className="mb-sm mt-lg flex items-end justify-between">
        <h3 className="font-headline-lg text-headline-lg text-on-surface">Recent Matches</h3>
        <Link to="/library" className="flex items-center gap-1 text-sm font-bold uppercase tracking-wider text-primary hover:text-primary-fixed-dim">
          View All <span className="material-symbols-outlined text-sm">arrow_forward</span>
        </Link>
      </div>

      {demos === null ? (
        <p className="text-on-surface-variant">Loading…</p>
      ) : recent.length === 0 ? (
        <div className="glass-panel flex flex-col items-center gap-xs rounded-xl p-xl text-center text-on-surface-variant">
          <span className="material-symbols-outlined text-3xl opacity-50">radar</span>
          <p className="font-title-md text-title-md text-on-surface">No matches yet</p>
          <p className="text-sm">Upload your first CS2 demo to see match stats here.</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-md md:grid-cols-2 xl:grid-cols-3">
          {recent.map((demo) => (
            <MatchCard key={demo.id} demo={demo} />
          ))}
        </div>
      )}
    </Layout>
  );
}

function MatchCard({ demo }: { demo: Demo }) {
  return (
    <Link
      to={`/demos/${demo.id}`}
      className="glass-panel group flex items-start justify-between gap-md rounded-xl p-sm transition-colors hover:border-secondary"
    >
      <div>
        <div className="font-title-md text-title-md text-on-surface">{demo.map_name ?? demo.original_filename}</div>
        <StatusBadge status={demo.status} />
        {demo.status === "failed" && <p className="mt-1 text-xs text-error">{demo.error_message}</p>}
      </div>
      {demo.status === "ready" && (
        <div className="font-data-mono text-xl font-bold text-secondary">
          {demo.team0_score} : {demo.team1_score}
        </div>
      )}
    </Link>
  );
}
