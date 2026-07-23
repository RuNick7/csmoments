import type { Demo } from "../api/client";

const styles: Record<Demo["status"], string> = {
  uploaded: "bg-surface-container-highest text-on-surface-variant",
  processing: "bg-secondary-container/10 text-secondary",
  ready: "bg-secondary-container/20 text-secondary-container",
  failed: "bg-error/10 text-error",
};

const labels: Record<Demo["status"], string> = {
  uploaded: "Queued",
  processing: "Processing",
  ready: "Ready",
  failed: "Failed",
};

export default function StatusBadge({ status }: { status: Demo["status"] }) {
  return (
    <span className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-bold uppercase ${styles[status]}`}>
      {status === "processing" && <span className="material-symbols-outlined animate-spin text-[12px]">sync</span>}
      {labels[status]}
    </span>
  );
}
