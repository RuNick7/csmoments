import { useState, type ReactNode } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { api } from "../api/client";
import { useAuth } from "../api/AuthContext";
import Avatar from "./Avatar";
import StorageBanner from "./StorageBanner";

// Sidebar + top bar shell shared by Dashboard/Library/MatchDetails, trimmed
// to the v1 nav scope (Dashboard + Library only — see the project plan's
// scope decisions). Mobile gets a collapsible drawer instead of the
// always-visible desktop sidebar.
export default function Layout({ children }: { children: ReactNode }) {
  const [drawerOpen, setDrawerOpen] = useState(false);
  const { user, setUser } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();

  async function handleSignOut() {
    await api.logout().catch(() => undefined);
    setUser(null);
    navigate("/login");
  }

  const navLinks = (
    <>
      <Link
        to="/"
        onClick={() => setDrawerOpen(false)}
        className={`flex items-center gap-sm rounded px-sm py-sm font-title-md text-title-md transition-colors ${
          location.pathname === "/"
            ? "border-r-4 border-primary bg-primary/10 font-bold text-primary"
            : "text-on-surface-variant hover:bg-surface-container-high"
        }`}
      >
        <span className="material-symbols-outlined">dashboard</span>
        Dashboard
      </Link>
      <Link
        to="/library"
        onClick={() => setDrawerOpen(false)}
        className={`flex items-center gap-sm rounded px-sm py-sm font-title-md text-title-md transition-colors ${
          location.pathname === "/library"
            ? "border-r-4 border-primary bg-primary/10 font-bold text-primary"
            : "text-on-surface-variant hover:bg-surface-container-high"
        }`}
      >
        <span className="material-symbols-outlined">folder_open</span>
        Library
      </Link>
    </>
  );

  return (
    <div className="min-h-screen bg-background">
      {/* Desktop sidebar */}
      <nav className="fixed left-0 top-0 hidden h-screen w-64 flex-col border-r border-outline-variant bg-surface px-sm py-md md:flex">
        <div className="mb-lg">
          <h1 className="font-display-lg text-2xl font-extrabold tracking-tighter text-primary">Tactical Velocity</h1>
          <p className="mt-base font-label-caps text-label-caps uppercase tracking-widest text-on-surface-variant">
            CS2 Analysis Pro
          </p>
        </div>
        <Link
          to="/"
          className="cyber-glow mb-lg flex items-center justify-center gap-xs rounded bg-primary py-sm font-title-md text-title-md text-on-primary transition-all hover:brightness-110"
        >
          <span className="material-symbols-outlined">upload</span>
          Upload Demo
        </Link>
        <div className="flex flex-1 flex-col gap-xs">{navLinks}</div>
        <button
          onClick={handleSignOut}
          className="flex items-center gap-sm rounded px-sm py-sm font-title-md text-title-md text-on-surface-variant transition-colors hover:bg-surface-container-high"
        >
          <span className="material-symbols-outlined">logout</span>
          Sign Out
        </button>
      </nav>

      {/* Mobile top bar */}
      <header className="fixed left-0 right-0 top-0 z-40 flex h-16 items-center justify-between border-b border-outline-variant bg-surface/80 px-sm backdrop-blur-xl md:hidden">
        <div className="flex items-center gap-xs">
          <button onClick={() => setDrawerOpen(true)} className="p-xs active:scale-95">
            <span className="material-symbols-outlined">menu</span>
          </button>
          <h1 className="font-headline-lg-mobile text-headline-lg-mobile font-bold text-primary">TV</h1>
        </div>
        {user && <Avatar name={user.display_name} />}
      </header>

      {/* Mobile drawer */}
      {drawerOpen && (
        <div className="fixed inset-0 z-50 md:hidden">
          <div className="absolute inset-0 bg-black/60" onClick={() => setDrawerOpen(false)} />
          <div className="absolute left-0 top-0 flex h-full w-64 flex-col border-r border-outline-variant bg-surface px-sm py-md">
            <div className="mb-lg flex items-center justify-between">
              <h1 className="font-display-lg text-xl font-extrabold tracking-tighter text-primary">Tactical Velocity</h1>
              <button onClick={() => setDrawerOpen(false)} className="p-xs">
                <span className="material-symbols-outlined">close</span>
              </button>
            </div>
            <Link
              to="/"
              onClick={() => setDrawerOpen(false)}
              className="cyber-glow mb-lg flex items-center justify-center gap-xs rounded bg-primary py-sm font-title-md text-title-md text-on-primary"
            >
              <span className="material-symbols-outlined">upload</span>
              Upload Demo
            </Link>
            <div className="flex flex-1 flex-col gap-xs">{navLinks}</div>
            <button
              onClick={handleSignOut}
              className="flex items-center gap-sm rounded px-sm py-sm font-title-md text-title-md text-on-surface-variant"
            >
              <span className="material-symbols-outlined">logout</span>
              Sign Out
            </button>
          </div>
        </div>
      )}

      {/* Desktop top bar (avatar only — Match Logs/Heatmaps/Utility/notifications trimmed per plan) */}
      <header className="fixed right-0 top-0 z-30 hidden h-16 w-[calc(100%-256px)] items-center justify-end border-b border-outline-variant bg-surface/80 px-lg backdrop-blur-xl md:flex">
        {user && <Avatar name={user.display_name} />}
      </header>

      <main className="pt-16 md:ml-64">
        <div className="mx-auto max-w-[1600px] px-sm py-md md:px-md">
          <StorageBanner />
          {children}
        </div>
      </main>
    </div>
  );
}
