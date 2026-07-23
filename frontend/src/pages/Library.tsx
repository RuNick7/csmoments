import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { ApiError, api, type Demo } from "../api/client";
import Layout from "../components/Layout";
import StatusBadge from "../components/StatusBadge";

const PAGE_SIZE = 20;

export default function Library() {
  const [demos, setDemos] = useState<Demo[] | null>(null);
  const [mapFilter, setMapFilter] = useState("all");
  const [page, setPage] = useState(0);
  const [actionError, setActionError] = useState<string | null>(null);

  useEffect(() => {
    api.listDemos().then(setDemos).catch(() => undefined);
  }, []);

  useEffect(() => {
    const hasActive = demos?.some((d) => d.status === "uploaded" || d.status === "processing");
    if (!hasActive) return;
    const timer = setInterval(() => {
      api.listDemos().then(setDemos).catch(() => undefined);
    }, 3000);
    return () => clearInterval(timer);
  }, [demos]);

  const maps = useMemo(() => {
    const set = new Set((demos ?? []).map((d) => d.map_name).filter((m): m is string => Boolean(m)));
    return Array.from(set).sort();
  }, [demos]);

  const filtered = useMemo(
    () => (demos ?? []).filter((d) => mapFilter === "all" || d.map_name === mapFilter),
    [demos, mapFilter],
  );

  const pageCount = Math.max(1, Math.ceil(filtered.length / PAGE_SIZE));
  const pageItems = filtered.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE);

  async function handleFetch(id: string, filename: string) {
    try {
      const { url } = await api.downloadDemo(id);
      const a = document.createElement("a");
      a.href = url;
      a.download = filename;
      a.click();
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : "Download failed");
    }
  }

  async function handleViewLog(id: string) {
    try {
      const { url } = await api.downloadLog(id);
      window.open(url, "_blank", "noopener,noreferrer");
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : "Failed to open log");
    }
  }

  async function handleDelete(id: string) {
    if (!confirm("Delete this demo permanently?")) return;
    try {
      await api.deleteDemo(id);
      setDemos((prev) => prev?.filter((d) => d.id !== id) ?? null);
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : "Delete failed");
    }
  }

  return (
    <Layout>
      <div className="mb-md flex flex-col items-start justify-between gap-sm md:flex-row md:items-center">
        <div>
          <h2 className="font-headline-lg text-headline-lg text-on-surface">Demo Library</h2>
          <p className="mt-base text-on-surface-variant">Manage and analyze your parsed CS2 match data.</p>
        </div>
        <select
          value={mapFilter}
          onChange={(e) => {
            setMapFilter(e.target.value);
            setPage(0);
          }}
          className="glass-panel rounded px-sm py-xs font-title-md text-title-md text-on-surface outline-none"
        >
          <option value="all">All Maps</option>
          {maps.map((m) => (
            <option key={m} value={m}>
              {m}
            </option>
          ))}
        </select>
      </div>

      {actionError && <p className="mb-sm text-sm text-error">{actionError}</p>}

      {demos === null ? (
        <p className="text-on-surface-variant">Loading…</p>
      ) : filtered.length === 0 ? (
        <div className="glass-panel flex flex-col items-center gap-xs rounded-xl p-xl text-center text-on-surface-variant">
          <span className="material-symbols-outlined text-3xl opacity-50">folder_open</span>
          <p className="font-title-md text-title-md text-on-surface">No demos here</p>
          <p className="text-sm">Upload a match from the Dashboard to see it in your library.</p>
        </div>
      ) : (
        <>
          {/* Desktop table */}
          <div className="hidden overflow-hidden rounded-lg border border-outline-variant md:block">
            <table className="w-full text-left">
              <thead>
                <tr className="border-b border-outline-variant bg-surface-container-low font-label-caps text-label-caps uppercase text-on-surface-variant">
                  <th className="px-sm py-sm">Date</th>
                  <th className="px-sm py-sm">Map</th>
                  <th className="px-sm py-sm">Score</th>
                  <th className="px-sm py-sm">Size</th>
                  <th className="px-sm py-sm">Status</th>
                  <th className="px-sm py-sm text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-outline-variant font-data-mono text-data-mono">
                {pageItems.map((demo) => (
                  <tr key={demo.id} className="transition-colors hover:bg-primary/5">
                    <td className="px-sm py-md text-on-surface-variant">{formatDate(demo.uploaded_at)}</td>
                    <td className="px-sm py-md">
                      <Link to={`/demos/${demo.id}`} className="text-on-surface hover:text-primary">
                        {demo.map_name ?? demo.original_filename}
                      </Link>
                    </td>
                    <td className="px-sm py-md">
                      {demo.status === "ready" ? `${demo.team0_score} - ${demo.team1_score}` : "—"}
                    </td>
                    <td className="px-sm py-md text-on-surface-variant">{formatSize(demo.raw_size_bytes)}</td>
                    <td className="px-sm py-md">
                      <StatusBadge status={demo.status} />
                      {demo.status === "failed" && <div className="mt-1 text-[11px] text-error">{demo.error_message}</div>}
                    </td>
                    <td className="px-sm py-md">
                      <DemoActions demo={demo} onFetch={handleFetch} onViewLog={handleViewLog} onDelete={handleDelete} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {/* Mobile cards */}
          <div className="flex flex-col gap-sm md:hidden">
            {pageItems.map((demo) => (
              <div key={demo.id} className="glass-panel rounded-lg p-sm">
                <div className="mb-xs flex items-center justify-between">
                  <Link to={`/demos/${demo.id}`} className="font-title-md text-title-md text-on-surface">
                    {demo.map_name ?? demo.original_filename}
                  </Link>
                  <StatusBadge status={demo.status} />
                </div>
                <div className="mb-sm flex justify-between text-xs text-on-surface-variant">
                  <span>{formatDate(demo.uploaded_at)}</span>
                  <span>{formatSize(demo.raw_size_bytes)}</span>
                </div>
                {demo.status === "ready" && (
                  <div className="mb-sm font-data-mono text-on-surface">
                    {demo.team0_score} - {demo.team1_score}
                  </div>
                )}
                {demo.status === "failed" && <div className="mb-sm text-xs text-error">{demo.error_message}</div>}
                <DemoActions demo={demo} onFetch={handleFetch} onViewLog={handleViewLog} onDelete={handleDelete} />
              </div>
            ))}
          </div>

          {pageCount > 1 && (
            <div className="mt-md flex items-center justify-center gap-sm">
              <button
                disabled={page === 0}
                onClick={() => setPage((p) => p - 1)}
                className="glass-panel rounded px-sm py-xs text-on-surface-variant hover:text-primary disabled:opacity-40"
              >
                ‹ Previous
              </button>
              <span className="text-sm text-on-surface-variant">
                Page {page + 1} of {pageCount}
              </span>
              <button
                disabled={page >= pageCount - 1}
                onClick={() => setPage((p) => p + 1)}
                className="glass-panel rounded px-sm py-xs text-on-surface-variant hover:text-primary disabled:opacity-40"
              >
                Next ›
              </button>
            </div>
          )}
        </>
      )}
    </Layout>
  );
}

function DemoActions({
  demo,
  onFetch,
  onViewLog,
  onDelete,
}: {
  demo: Demo;
  onFetch: (id: string, filename: string) => void;
  onViewLog: (id: string) => void;
  onDelete: (id: string) => void;
}) {
  return (
    <div className="flex justify-end gap-xs">
      {demo.status === "ready" && (
        <>
          <button
            onClick={() => onFetch(demo.id, demo.original_filename)}
            className="flex items-center gap-1 rounded border border-outline-variant bg-surface-container-high px-sm py-xs text-sm text-on-surface hover:border-primary hover:text-primary"
          >
            <span className="material-symbols-outlined text-[18px]">download</span> Fetch
          </button>
          <button
            onClick={() => onViewLog(demo.id)}
            className="rounded border border-outline-variant bg-surface-container-high p-xs text-on-surface-variant hover:text-primary"
          >
            <span className="material-symbols-outlined text-[18px]">description</span>
          </button>
        </>
      )}
      <button onClick={() => onDelete(demo.id)} className="rounded border border-outline-variant bg-surface-container-high p-xs text-on-surface-variant hover:text-error">
        <span className="material-symbols-outlined text-[18px]">delete</span>
      </button>
    </div>
  );
}

function formatDate(iso: string): string {
  const d = new Date(iso);
  return d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

function formatSize(bytes: number): string {
  const mb = bytes / (1024 * 1024);
  return `${mb.toFixed(1)} MB`;
}
