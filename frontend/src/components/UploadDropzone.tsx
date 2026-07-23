import { useRef, useState, type DragEvent } from "react";
import { ApiError, api, type Demo } from "../api/client";

export default function UploadDropzone({ onUploaded }: { onUploaded: (demo: Demo) => void }) {
  const [dragOver, setDragOver] = useState(false);
  const [progress, setProgress] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  async function upload(file: File) {
    setError(null);
    setProgress(0);
    try {
      const demo = await api.uploadDemo(file, setProgress);
      onUploaded(demo);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Upload failed");
    } finally {
      setProgress(null);
    }
  }

  function handleDrop(e: DragEvent<HTMLDivElement>) {
    e.preventDefault();
    setDragOver(false);
    const file = e.dataTransfer.files[0];
    if (file) void upload(file);
  }

  return (
    <div
      className={`upload-zone glass-panel flex min-h-[200px] flex-col items-center justify-center gap-xs rounded-xl p-xl text-center ${
        dragOver ? "drag-over" : ""
      }`}
      onDragEnter={(e) => {
        e.preventDefault();
        setDragOver(true);
      }}
      onDragOver={(e) => e.preventDefault()}
      onDragLeave={() => setDragOver(false)}
      onDrop={handleDrop}
    >
      <span className="material-symbols-outlined mb-xs text-4xl text-on-surface-variant">cloud_upload</span>

      {progress === null ? (
        <>
          <h2 className="font-title-md text-title-md text-on-surface">Drag &amp; Drop Match Demo</h2>
          <p className="mb-md text-sm text-on-surface-variant">Supports .dem files from CS2 matches.</p>
          <button
            onClick={() => inputRef.current?.click()}
            className="flex items-center gap-xs rounded-lg border border-outline-variant bg-surface-container-high px-sm py-2 text-on-surface transition-all hover:border-secondary hover:bg-surface-bright"
          >
            <span className="material-symbols-outlined text-sm">folder</span> Browse Files
          </button>
          <input
            ref={inputRef}
            type="file"
            accept=".dem"
            className="hidden"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file) void upload(file);
              e.target.value = "";
            }}
          />
        </>
      ) : (
        <div className="w-full max-w-xs">
          <div className="mb-1 flex justify-between text-xs text-on-surface-variant">
            <span>Uploading…</span>
            <span>{Math.round(progress * 100)}%</span>
          </div>
          <div className="h-2 w-full overflow-hidden rounded-full bg-surface-container-highest">
            <div className="h-full bg-primary transition-all" style={{ width: `${progress * 100}%` }} />
          </div>
        </div>
      )}

      {error && <p className="mt-sm text-sm text-error">{error}</p>}
    </div>
  );
}
