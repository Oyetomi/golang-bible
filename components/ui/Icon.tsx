/* One stroke weight and one 24-unit grid for every icon in the frame. */
const PATHS = {
  home: "M4 11.2 12 4.5l8 6.7V19a1 1 0 0 1-1 1h-4.5v-5.5h-5V20H5a1 1 0 0 1-1-1z",
  practice: "M5 7l4.5 5L5 17M12.5 17.5H19",
  glossary: "M6 4.5h11a1.5 1.5 0 0 1 1.5 1.5v13.5H7A2.5 2.5 0 0 1 4.5 17V6A1.5 1.5 0 0 1 6 4.5zM4.6 17A2.4 2.4 0 0 1 7 14.8h11.4M8.5 8.5h6",
  sticker: "M12 4a8 8 0 1 0 8 8c-4.5 0-8-3.5-8-8zM12 4c4.5 0 8 3.5 8 8",
  search: "M11 5a6 6 0 1 0 0 12 6 6 0 0 0 0-12zM15.5 15.5 20 20",
  sidebar: "M5 5h14a1 1 0 0 1 1 1v12a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1zM9.5 5v14",
  chevron: "M9 6l6 6-6 6",
  left: "M15 6l-6 6 6 6",
  arrow: "M5 12h14M13 6l6 6-6 6",
  check: "M5 12.5 9.5 17 19 7.5",
  bookmark: "M7 4.5h10a.8.8 0 0 1 .8.8V20L12 16l-5.8 4V5.3a.8.8 0 0 1 .8-.8z",
  close: "M6 6l12 12M18 6 6 18",
  sun: "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 3v2M12 19v2M5.6 5.6 7 7M17 17l1.4 1.4M3 12h2M19 12h2M5.6 18.4 7 17M17 7l1.4-1.4",
  moon: "M20 14.2A8 8 0 0 1 9.8 4a8 8 0 1 0 10.2 10.2z",
  sound: "M11 5.5 6.8 9H4v6h2.8L11 18.5zM15 9a4.2 4.2 0 0 1 0 6M17.6 6.5a8 8 0 0 1 0 11",
  mute: "M11 5.5 6.8 9H4v6h2.8L11 18.5zM16 9.5l5 5M21 9.5l-5 5",
  keyboard: "M4 7h16a1 1 0 0 1 1 1v8a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1zM7 10.5h.01M10.3 10.5h.01M13.6 10.5h.01M17 10.5h.01M8.5 14h7",
  flame: "M12 3.5c.6 3.4 5 5 5 9.8A5 5 0 0 1 7 13.5c0-1.9.9-3 1.9-4 .3 1.2.9 1.8 1.6 2C10.4 8.5 10.5 6 12 3.5z",
  text: "M4 18 9 6l5 12M5.7 14h6.6M15.5 18l2.5-6.5L20.5 18M16.3 16h3.4",
  code: "M9 7l-5 5 5 5M15 7l5 5-5 5",
} as const;

export type IconName = keyof typeof PATHS;

export function Icon({ name, size = 16, fill = false }: { name: IconName; size?: number; fill?: boolean }) {
  return (
    <svg
      className="icon"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill={fill ? "currentColor" : "none"}
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={PATHS[name]} />
    </svg>
  );
}
