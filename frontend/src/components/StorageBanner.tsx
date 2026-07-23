import { useEffect, useState } from "react";
import { api, type StorageStatus } from "../api/client";

// Warning banner tied to GET /status — shown whenever the server's shared
// storage quota is full (accepting_uploads: false). See the project plan's
// quota model: one global limit, reject new uploads once full.
export default function StorageBanner() {
  const [status, setStatus] = useState<StorageStatus | null>(null);
  const [dismissed, setDismissed] = useState(false);

  useEffect(() => {
    api.status().then(setStatus).catch(() => undefined);
  }, []);

  if (!status || status.accepting_uploads || dismissed) return null;

  return (
    <div className="mb-md flex items-center justify-between rounded border border-primary/30 bg-primary/10 p-sm text-primary">
      <div className="flex items-center gap-sm">
        <span className="material-symbols-outlined">warning</span>
        <span>Storage limit reached — new uploads are temporarily disabled until space is freed.</span>
      </div>
      <button onClick={() => setDismissed(true)} className="material-symbols-outlined text-[18px] hover:text-on-surface">
        close
      </button>
    </div>
  );
}
