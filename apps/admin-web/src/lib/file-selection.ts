export interface FileSelectionState {
  paths: string[];
  anchorPath?: string;
  activePath?: string;
}

export interface FileSelectionModifiers {
  ctrlKey?: boolean;
  metaKey?: boolean;
  shiftKey?: boolean;
}

export const emptyFileSelection: FileSelectionState = {
  paths: [],
};

export function applyFileSelectionClick(orderedPaths: string[], current: FileSelectionState, clickedPath: string, modifiers: FileSelectionModifiers = {}): FileSelectionState {
  const uniqueOrderedPaths = Array.from(new Set(orderedPaths));
  const orderedSet = new Set(uniqueOrderedPaths);
  if (!orderedSet.has(clickedPath)) {
    return current;
  }

  const existing = new Set(current.paths.filter((path) => orderedSet.has(path)));
  const anchorPath = current.anchorPath && orderedSet.has(current.anchorPath)
    ? current.anchorPath
    : current.activePath && orderedSet.has(current.activePath)
      ? current.activePath
      : undefined;
  const additive = Boolean(modifiers.ctrlKey || modifiers.metaKey);
  let next: Set<string>;
  let nextAnchorPath = anchorPath;

  if (modifiers.shiftKey && anchorPath) {
    const anchorIndex = uniqueOrderedPaths.indexOf(anchorPath);
    const clickedIndex = uniqueOrderedPaths.indexOf(clickedPath);
    const start = Math.min(anchorIndex, clickedIndex);
    const end = Math.max(anchorIndex, clickedIndex);
    const range = uniqueOrderedPaths.slice(start, end + 1);
    next = additive ? new Set([...existing, ...range]) : new Set(range);
  } else if (additive) {
    next = new Set(existing);
    if (next.has(clickedPath)) {
      next.delete(clickedPath);
    } else {
      next.add(clickedPath);
    }
    nextAnchorPath = clickedPath;
  } else {
    next = new Set([clickedPath]);
    nextAnchorPath = clickedPath;
  }

  const paths = uniqueOrderedPaths.filter((path) => next.has(path));
  const activePath = paths.includes(clickedPath) ? clickedPath : paths[paths.length - 1];
  return {
    paths,
    anchorPath: nextAnchorPath,
    activePath,
  };
}
