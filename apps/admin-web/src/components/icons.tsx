import type { JSX, SVGProps } from "react";

export type IconName =
  | "activity"
  | "audit"
  | "backup"
  | "camera"
  | "check"
  | "chevron-down"
  | "chevron-left"
  | "chevron-right"
  | "code"
  | "command"
  | "dashboard"
  | "devices"
  | "files"
  | "groups"
  | "hard-drive"
  | "help"
  | "key"
  | "keyboard"
  | "license"
  | "loader"
  | "lock"
  | "logout"
  | "maximize"
  | "menu"
  | "minimize"
  | "monitor"
  | "network"
  | "search"
  | "server"
  | "settings"
  | "shield"
  | "terminal"
  | "user"
  | "volume"
  | "warning"
  | "x";

const paths: Record<IconName, JSX.Element> = {
  activity: <path d="M3 13h3l2-7 4 12 2-5h7" />,
  audit: (
    <>
      <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
      <path d="M14 3v5h5" />
      <path d="M9 13h6" />
      <path d="M9 17h4" />
    </>
  ),
  backup: (
    <>
      <ellipse cx="12" cy="5" rx="8" ry="2.5" />
      <path d="M4 5v6c0 1.4 3.6 2.5 8 2.5s8-1.1 8-2.5V5" />
      <path d="M4 11v6c0 1.4 3.6 2.5 8 2.5s8-1.1 8-2.5v-6" />
    </>
  ),
  camera: (
    <>
      <path d="M4 8h3.2l1.8-2.5h6L17 8h3a1.5 1.5 0 0 1 1.5 1.5v8A1.5 1.5 0 0 1 20 19H4a1.5 1.5 0 0 1-1.5-1.5v-8A1.5 1.5 0 0 1 4 8z" />
      <circle cx="12" cy="13" r="3.4" />
    </>
  ),
  check: <path d="m4.5 12.5 5 5 10-11" />,
  "chevron-down": <path d="m6 9 6 6 6-6" />,
  "chevron-left": <path d="m15 6-6 6 6 6" />,
  "chevron-right": <path d="m9 6 6 6-6 6" />,
  code: (
    <>
      <path d="m8 6-5 6 5 6" />
      <path d="m16 6 5 6-5 6" />
      <path d="m13.5 4-3 16" />
    </>
  ),
  command: (
    <>
      <path d="m8 6-5 6 5 6" />
      <path d="m16 6 5 6-5 6" />
      <path d="m13 4-2 16" />
    </>
  ),
  dashboard: (
    <>
      <rect x="3" y="3" width="7.5" height="9" rx="1.2" />
      <rect x="13.5" y="3" width="7.5" height="5.5" rx="1.2" />
      <rect x="13.5" y="11.5" width="7.5" height="9.5" rx="1.2" />
      <rect x="3" y="15" width="7.5" height="6" rx="1.2" />
    </>
  ),
  devices: (
    <>
      <rect x="2.5" y="4" width="19" height="12.5" rx="1.8" />
      <path d="M8.5 20.5h7" />
      <path d="M12 16.5v4" />
    </>
  ),
  files: (
    <>
      <path d="M3.5 6.5a2 2 0 0 1 2-2h4l2 2.5h7a2 2 0 0 1 2 2v8.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z" />
      <path d="M3.5 9.5h17" />
    </>
  ),
  groups: (
    <>
      <rect x="3" y="4" width="8" height="7" rx="1.5" />
      <rect x="13" y="4" width="8" height="7" rx="1.5" />
      <rect x="3" y="13" width="8" height="7" rx="1.5" />
      <rect x="13" y="13" width="8" height="7" rx="1.5" />
    </>
  ),
  help: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M9.3 9.2a2.7 2.7 0 0 1 5.4.5c0 1.9-2.7 2.3-2.7 4" />
      <path d="M12 17.4h.01" />
    </>
  ),
  "hard-drive": (
    <>
      <path d="M4 13.5 6.2 6.3A2 2 0 0 1 8.1 5h7.8a2 2 0 0 1 1.9 1.3L20 13.5" />
      <rect x="3" y="13.5" width="18" height="5.5" rx="1.5" />
      <path d="M7 16.25h.01" />
      <path d="M11 16.25h.01" />
    </>
  ),
  key: (
    <>
      <circle cx="8" cy="15.5" r="4" />
      <path d="m11 12.5 8.5-8.5" />
      <path d="m16.5 7 2.5 2.5" />
      <path d="m13.8 9.7 2 2" />
    </>
  ),
  keyboard: (
    <>
      <rect x="2.5" y="6" width="19" height="12" rx="2" />
      <path d="M6.5 10h.01M10.25 10h.01M14 10h.01M17.75 10h.01" />
      <path d="M6.5 14h.01M17.75 14h.01M10 14h4" />
    </>
  ),
  license: (
    <>
      <rect x="4" y="3.5" width="16" height="17" rx="2" />
      <path d="M8 8h8" />
      <path d="M8 12h8" />
      <path d="M8 16h4" />
      <path d="m15.5 17.5 1.2 1.2 2.3-2.7" />
    </>
  ),
  loader: <path d="M12 3a9 9 0 1 0 9 9" />,
  lock: (
    <>
      <rect x="5" y="10.5" width="14" height="10" rx="2" />
      <path d="M8 10.5V7.8a4 4 0 0 1 8 0v2.7" />
      <path d="M12 15v2" />
    </>
  ),
  logout: (
    <>
      <path d="M14 4H7a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h7" />
      <path d="m17 8 4 4-4 4" />
      <path d="M10 12h11" />
    </>
  ),
  maximize: (
    <>
      <path d="M8 3.5H5A1.5 1.5 0 0 0 3.5 5v3" />
      <path d="M16 3.5h3A1.5 1.5 0 0 1 20.5 5v3" />
      <path d="M16 20.5h3a1.5 1.5 0 0 0 1.5-1.5v-3" />
      <path d="M8 20.5H5A1.5 1.5 0 0 1 3.5 19v-3" />
    </>
  ),
  menu: (
    <>
      <path d="M4 7h16" />
      <path d="M4 12h16" />
      <path d="M4 17h16" />
    </>
  ),
  minimize: (
    <>
      <path d="M8 3.5v3A1.5 1.5 0 0 1 6.5 8h-3" />
      <path d="M16 3.5v3A1.5 1.5 0 0 0 17.5 8h3" />
      <path d="M16 20.5v-3a1.5 1.5 0 0 1 1.5-1.5h3" />
      <path d="M8 20.5v-3A1.5 1.5 0 0 0 6.5 16h-3" />
    </>
  ),
  monitor: (
    <>
      <rect x="3" y="4" width="18" height="12.5" rx="1.8" />
      <path d="M8 20h8" />
      <path d="M12 16.5V20" />
      <path d="m7 10 2-2.5 2 4 2-3 1.5 1.5H17" />
    </>
  ),
  network: (
    <>
      <circle cx="12" cy="5.5" r="2.4" />
      <circle cx="5.5" cy="18" r="2.4" />
      <circle cx="18.5" cy="18" r="2.4" />
      <path d="M10.9 7.6 6.6 15.8" />
      <path d="m13.1 7.6 4.3 8.2" />
      <path d="M8 18h8" />
    </>
  ),
  search: (
    <>
      <circle cx="11" cy="11" r="6.5" />
      <path d="m20.5 20.5-4.8-4.8" />
    </>
  ),
  server: (
    <>
      <rect x="3" y="4" width="18" height="7" rx="1.8" />
      <rect x="3" y="13" width="18" height="7" rx="1.8" />
      <path d="M7 7.5h.01" />
      <path d="M7 16.5h.01" />
    </>
  ),
  settings: (
    <>
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.7 1.7 0 0 0 .34 1.87l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.7 1.7 0 0 0-1.87-.34 1.7 1.7 0 0 0-1 1.55V21a2 2 0 1 1-4 0v-.09a1.7 1.7 0 0 0-1.11-1.55 1.7 1.7 0 0 0-1.87.34l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-1.55-1H3a2 2 0 1 1 0-4h.09A1.7 1.7 0 0 0 4.64 8.9a1.7 1.7 0 0 0-.34-1.87l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.7 1.7 0 0 0 1.87.34h.01A1.7 1.7 0 0 0 10 3.09V3a2 2 0 1 1 4 0v.09a1.7 1.7 0 0 0 1 1.55h.01a1.7 1.7 0 0 0 1.87-.34l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.7 1.7 0 0 0-.34 1.87v.01a1.7 1.7 0 0 0 1.55 1H21a2 2 0 1 1 0 4h-.09a1.7 1.7 0 0 0-1.55 1z" />
    </>
  ),
  shield: <path d="M12 3 4.8 5.7v5.5c0 4.4 2.9 7.6 7.2 9.3 4.3-1.7 7.2-4.9 7.2-9.3V5.7z" />,
  terminal: (
    <>
      <rect x="3" y="4" width="18" height="16" rx="2" />
      <path d="m7 9 3 3-3 3" />
      <path d="M12.5 15H17" />
    </>
  ),
  user: (
    <>
      <circle cx="12" cy="8.5" r="3.8" />
      <path d="M4.5 20.5c.8-3.7 3.8-5.7 7.5-5.7s6.7 2 7.5 5.7" />
    </>
  ),
  volume: (
    <>
      <path d="M11 5.5 6.8 9H3.5v6h3.3L11 18.5z" />
      <path d="M14.5 9.5a4 4 0 0 1 0 5" />
      <path d="M17 7.2a7.5 7.5 0 0 1 0 9.6" />
    </>
  ),
  warning: (
    <>
      <path d="M12 3.5 22 20H2z" />
      <path d="M12 10v4" />
      <path d="M12 17h.01" />
    </>
  ),
  x: (
    <>
      <path d="M6 6l12 12" />
      <path d="M18 6 6 18" />
    </>
  ),
};

interface IconProps extends SVGProps<SVGSVGElement> {
  name: IconName;
  size?: number;
}

export function Icon({ name, size = 16, ...props }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth={1.7}
      aria-hidden="true"
      {...props}
    >
      {paths[name]}
    </svg>
  );
}
