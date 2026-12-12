export type ShellName = "powershell" | "cmd" | "pwsh" | "bash" | "sh" | "zsh";

export interface ShellOption {
  value: ShellName;
  label: string;
}

const windowsShells: ShellOption[] = [
  { value: "powershell", label: "Windows PowerShell" },
  { value: "cmd", label: "CMD" },
  { value: "pwsh", label: "PowerShell 7 (pwsh)" },
];

const linuxShells: ShellOption[] = [
  { value: "bash", label: "Bash" },
  { value: "sh", label: "sh" },
  { value: "zsh", label: "Zsh" },
  { value: "pwsh", label: "PowerShell 7 (pwsh)" },
];

export function shellOptionsForOS(osType?: string): ShellOption[] {
  return osType?.toLowerCase() === "linux" ? linuxShells : windowsShells;
}

export function defaultShellForOS(osType?: string): ShellName {
  return osType?.toLowerCase() === "linux" ? "bash" : "powershell";
}

export function isShellName(value: string): value is ShellName {
  return ["powershell", "cmd", "pwsh", "bash", "sh", "zsh"].includes(value);
}

export function supportsRemoteOperationsOS(osType?: string): boolean {
  const normalized = osType?.toLowerCase();
  return normalized === "windows" || normalized === "linux";
}
