export const RETURN_TO_PARAM = "returnTo";

export function cardgroupEditPath(cardgroupId: string): string {
  return `/cardgroups/${encodeURIComponent(cardgroupId)}/edit`;
}

export function learnPath(cardgroupId: string): string {
  return `/learn/${encodeURIComponent(cardgroupId)}`;
}

export function catalogDeckPath(masterId: string): string {
  return `/catalog/${encodeURIComponent(masterId)}`;
}

export function adminMasterEditPath(masterId: string): string {
  return `/admin/masters/${encodeURIComponent(masterId)}/edit`;
}

function creationPath(path: string, params: URLSearchParams, returnTo?: string | null): string {
  if (returnTo != null) params.set(RETURN_TO_PARAM, returnTo);
  return params.size ? `${path}?${params}` : path;
}

export function newCardgroupPath(opts?: { welcome?: boolean; returnTo?: string | null }): string {
  const params = new URLSearchParams();
  if (opts?.welcome) params.set("welcome", "1");
  return creationPath("/cardgroups/new", params, opts?.returnTo);
}

export function newCardPath(opts?: {
  cardgroupId?: string | null;
  returnTo?: string | null;
}): string {
  const params = new URLSearchParams();
  if (opts?.cardgroupId != null) params.set("cardgroup", opts.cardgroupId);
  return creationPath("/cards/new", params, opts?.returnTo);
}

// The return path must already be sanitized.
export function withCardgroupParam(path: string, cardgroupId: string): string {
  const hashIndex = path.indexOf("#");
  const end = hashIndex === -1 ? path.length : hashIndex;
  const beforeHash = path.slice(0, end);
  const queryIndex = beforeHash.indexOf("?");
  const queryStart = queryIndex === -1 ? beforeHash.length : queryIndex;
  const params = new URLSearchParams(beforeHash.slice(queryStart));
  params.set("cardgroup", cardgroupId);
  return `${beforeHash.slice(0, queryStart)}?${params}${path.slice(end)}`;
}
