// Generated initials-on-color-circle avatar — no external image URLs (see
// M6e in the project plan: the Stitch mocks used temporary Google-hosted
// placeholder images that won't work in production).
export default function Avatar({ name, size = 32 }: { name: string; size?: number }) {
  const initials = name
    .trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? "")
    .join("");

  return (
    <div
      className="flex shrink-0 items-center justify-center rounded-full border border-outline-variant bg-primary/20 font-title-md text-primary"
      style={{ width: size, height: size, fontSize: size * 0.4 }}
    >
      {initials || "?"}
    </div>
  );
}
