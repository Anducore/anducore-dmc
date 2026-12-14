export function defaultPathForOS(osType?: string) {
  return osType?.toLowerCase() === "linux" ? "/" : "C:\\";
}

export function pathSeparatorForOS(osType?: string) {
  return osType?.toLowerCase() === "linux" ? "/" : "\\";
}

export function joinRemotePath(directory: string, name: string, osType?: string) {
  const separator = pathSeparatorForOS(osType);
  const trimmedDirectory = directory.trim();
  if (trimmedDirectory === "") {
    return name;
  }
  if (trimmedDirectory.endsWith("/") || trimmedDirectory.endsWith("\\")) {
    return trimmedDirectory + name;
  }
  return trimmedDirectory + separator + name;
}

export function isAbsoluteRemotePath(path: string, osType?: string) {
  if (osType?.toLowerCase() === "linux") {
    return path.startsWith("/");
  }
  return /^[a-zA-Z]:[\\/]/.test(path) || path.startsWith("\\\\");
}

export function resolveRemotePath(input: string, currentDirectory: string, osType?: string) {
  const trimmed = input.trim();
  if (isAbsoluteRemotePath(trimmed, osType)) {
    return trimmed;
  }
  return joinRemotePath(currentDirectory, trimmed, osType);
}

export function remoteParentPath(path: string, osType?: string) {
  const trimmed = path.trim();
  if (!trimmed) {
    return undefined;
  }
  if (osType?.toLowerCase() === "linux") {
    const normalized = trimmed.replace(/\/{2,}/g, "/").replace(/\/+$/g, "");
    if (!normalized || normalized === "/") {
      return undefined;
    }
    const index = normalized.lastIndexOf("/");
    return index <= 0 ? "/" : normalized.slice(0, index);
  }

  let normalized = trimmed.replace(/\//g, "\\");
  if (/^[a-zA-Z]:\\$/.test(normalized)) {
    return undefined;
  }
  normalized = normalized.replace(/\\+$/g, "");
  if (normalized.startsWith("\\\\") && normalized.split("\\").filter(Boolean).length <= 2) {
    return undefined;
  }
  const index = normalized.lastIndexOf("\\");
  if (index < 0) {
    return undefined;
  }
  if (index === 2 && /^[a-zA-Z]:/.test(normalized)) {
    return normalized.slice(0, 3);
  }
  return index > 0 ? normalized.slice(0, index) : undefined;
}

export function cleanRemotePathSegments(input: string) {
  const absolute = input.startsWith("/");
  const parts: string[] = [];
  for (const part of input.split("/")) {
    if (!part || part === ".") {
      continue;
    }
    if (part === "..") {
      if (parts.length > 0 && parts[parts.length - 1] !== "..") {
        parts.pop();
      } else if (!absolute) {
        parts.push(part);
      }
      continue;
    }
    parts.push(part);
  }
  const joined = parts.join("/");
  if (absolute) {
    return joined ? `/${joined}` : "/";
  }
  return joined || ".";
}

export function normalizeRemotePath(path: string, osType?: string) {
  const windows = osType?.toLowerCase() !== "linux";
  let normalized = path.trim().replace(/[\\/]+/g, "/");
  if (windows) {
    normalized = normalized.toLowerCase();
  }
  normalized = cleanRemotePathSegments(normalized);
  return windows ? normalized.split("/").join("\\") : normalized;
}

export function sameRemotePath(left: string, right: string, osType?: string) {
  return normalizeRemotePath(left, osType) === normalizeRemotePath(right, osType);
}

export function osTypeForRemotePath(path: string) {
  return path.startsWith("/") ? "linux" : "windows";
}

export function isSameOrDescendantRemotePath(path: string, ancestor: string, osType?: string) {
  const normalizedPath = normalizeRemotePath(path, osType);
  const normalizedAncestor = normalizeRemotePath(ancestor, osType);
  if (normalizedPath === normalizedAncestor) {
    return true;
  }
  const separator = pathSeparatorForOS(osType);
  const prefix = normalizedAncestor.endsWith(separator) ? normalizedAncestor : normalizedAncestor + separator;
  return normalizedPath.startsWith(prefix);
}

export function fileNameOfPath(path: string) {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts[parts.length - 1] ?? path;
}

export function remotePathChain(input: string, osType?: string) {
  const trimmed = input.trim();
  if (!trimmed) {
    return [] as string[];
  }
  if (osType?.toLowerCase() === "linux") {
    const normalized = trimmed.replace(/\/{2,}/g, "/");
    if (!normalized.startsWith("/")) {
      return [normalized];
    }
    const chain = ["/"];
    let current = "";
    for (const part of normalized.split("/").filter(Boolean)) {
      current += `/${part}`;
      chain.push(current);
    }
    return chain;
  }

  const normalized = trimmed.replace(/\//g, "\\");
  if (/^[a-zA-Z]:/.test(normalized)) {
    const drive = normalized.slice(0, 2);
    let current = `${drive}\\`;
    const chain = [current];
    for (const part of normalized.slice(2).split("\\").filter(Boolean)) {
      current = current.endsWith("\\") ? current + part : `${current}\\${part}`;
      chain.push(current);
    }
    return chain;
  }
  if (normalized.startsWith("\\\\")) {
    const parts = normalized.split("\\").filter(Boolean);
    if (parts.length < 2) {
      return [normalized];
    }
    let current = `\\\\${parts[0]}\\${parts[1]}`;
    const chain = [`${current}\\`];
    for (const part of parts.slice(2)) {
      current += `\\${part}`;
      chain.push(current);
    }
    return chain;
  }
  return [normalized];
}
