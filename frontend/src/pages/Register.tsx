import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "react-router-dom";
import { ApiError, api } from "../api/client";
import { useAuth } from "../api/AuthContext";

export default function Register() {
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const { setUser } = useAuth();
  const navigate = useNavigate();

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);

    if (password !== confirmPassword) {
      setError("Access codes do not match");
      return;
    }

    setSubmitting(true);
    try {
      const user = await api.register(email, password, displayName);
      setUser(user);
      navigate("/");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Something went wrong");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-background px-sm py-md">
      <div className="flex w-full max-w-[440px] flex-col gap-lg rounded-xl border border-outline-variant bg-surface/70 p-lg shadow-2xl backdrop-blur-xl">
        <header className="flex flex-col items-center gap-xs text-center">
          <div className="mb-xs flex h-12 w-12 items-center justify-center rounded-lg border border-outline-variant bg-surface-container-high">
            <span className="material-symbols-outlined text-[28px] text-primary">radar</span>
          </div>
          <h1 className="font-display-lg text-display-lg font-extrabold uppercase tracking-tighter text-primary">
            Tactical Velocity
          </h1>
          <p className="font-label-caps text-label-caps uppercase tracking-widest text-on-surface-variant">
            CS2 Analysis Pro // Secure Uplink
          </p>
        </header>

        <form onSubmit={handleSubmit} className="flex flex-col gap-sm">
          <div className="flex flex-col gap-base">
            <label htmlFor="callsign" className="font-label-caps text-label-caps text-on-surface-variant">
              Callsign
            </label>
            <input
              id="callsign"
              type="text"
              required
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              placeholder="Display name"
              className="rounded-lg border border-outline-variant bg-surface-container-low px-sm py-[12px] font-data-mono text-data-mono text-on-surface outline-none placeholder:text-on-surface-variant/50 focus:border-primary focus:ring-1 focus:ring-primary"
            />
          </div>
          <div className="flex flex-col gap-base">
            <label htmlFor="identity" className="font-label-caps text-label-caps text-on-surface-variant">
              Commander Identity
            </label>
            <input
              id="identity"
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="Email"
              className="rounded-lg border border-outline-variant bg-surface-container-low px-sm py-[12px] font-data-mono text-data-mono text-on-surface outline-none placeholder:text-on-surface-variant/50 focus:border-primary focus:ring-1 focus:ring-primary"
            />
          </div>
          <div className="flex flex-col gap-base">
            <label htmlFor="access_code" className="font-label-caps text-label-caps text-on-surface-variant">
              Access Code
            </label>
            <input
              id="access_code"
              type="password"
              required
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="At least 8 characters"
              className="rounded-lg border border-outline-variant bg-surface-container-low px-sm py-[12px] font-data-mono text-data-mono text-on-surface outline-none placeholder:text-on-surface-variant/50 focus:border-primary focus:ring-1 focus:ring-primary"
            />
          </div>
          <div className="flex flex-col gap-base">
            <label htmlFor="confirm" className="font-label-caps text-label-caps text-on-surface-variant">
              Confirm Access Code
            </label>
            <input
              id="confirm"
              type="password"
              required
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              placeholder="••••••••"
              className="rounded-lg border border-outline-variant bg-surface-container-low px-sm py-[12px] font-data-mono text-data-mono text-on-surface outline-none placeholder:text-on-surface-variant/50 focus:border-primary focus:ring-1 focus:ring-primary"
            />
          </div>

          {error && <p className="text-sm text-error">{error}</p>}

          <button
            type="submit"
            disabled={submitting}
            className="mt-xs flex items-center justify-center gap-xs rounded-lg bg-primary py-[14px] font-title-md text-title-md text-on-primary transition-all hover:shadow-[0_0_20px_rgba(255,193,131,0.4)] active:scale-[0.98] disabled:opacity-50"
          >
            <span>{submitting ? "Establishing…" : "Establish Uplink"}</span>
            <span className="material-symbols-outlined text-[20px]">arrow_forward</span>
          </button>

          <div className="mt-xs text-center">
            <Link to="/login" className="font-label-caps text-label-caps text-primary hover:text-primary-fixed-dim">
              Already have access? Sign in
            </Link>
          </div>
        </form>

        <div className="text-center font-data-mono text-[11px] text-on-surface-variant opacity-60">
          v2.4.1 // Secure Connection Required
        </div>
      </div>
    </main>
  );
}
