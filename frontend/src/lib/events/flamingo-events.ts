// Exporting this type would trip knip's unused-export check.
interface SearchStateDetail {
  active: boolean;
  visible: boolean;
}

export interface AddCardDetail {
  cardgroupId: string;
}

export interface AddMasterCardDetail {
  masterId: string;
}

// Exporting this type would trip knip's unused-export check.
interface DeckOwnerDetail {
  ownerId: string;
}

// WindowEventMap keys must be string literals.
declare global {
  interface WindowEventMap {
    "flamingo:open-search": CustomEvent<undefined>;
    "flamingo:search-state": CustomEvent<SearchStateDetail>;
    "flamingo:add-cardgroup": CustomEvent<undefined>;
    "flamingo:add-card": CustomEvent<AddCardDetail>;
    "flamingo:card-added": CustomEvent<AddCardDetail>;
    "flamingo:add-master-card": CustomEvent<AddMasterCardDetail>;
    "flamingo:batch-import": CustomEvent<DeckOwnerDetail>;
    "flamingo:merge": CustomEvent<DeckOwnerDetail>;
  }
}

export const FLAMINGO_EVENT = {
  openSearch: "flamingo:open-search",
  searchState: "flamingo:search-state",
  addCardgroup: "flamingo:add-cardgroup",
  addCard: "flamingo:add-card",
  cardAdded: "flamingo:card-added",
  addMasterCard: "flamingo:add-master-card",
  batchImport: "flamingo:batch-import",
  merge: "flamingo:merge",
} as const;

export type FlamingoEventName = (typeof FLAMINGO_EVENT)[keyof typeof FLAMINGO_EVENT];

type FlamingoDetail<K extends FlamingoEventName> =
  WindowEventMap[K] extends CustomEvent<infer D> ? D : never;

export function dispatchFlamingo<K extends FlamingoEventName>(
  type: K,
  ...args: FlamingoDetail<K> extends undefined
    ? [init?: { cancelable?: boolean }]
    : [init: { detail: FlamingoDetail<K>; cancelable?: boolean }]
): boolean {
  return window.dispatchEvent(new CustomEvent(type, args[0]));
}

export function subscribeFlamingo<K extends FlamingoEventName>(
  type: K,
  handler: (detail: FlamingoDetail<K>, event: CustomEvent<FlamingoDetail<K>>) => void,
): () => void {
  const listener = (event: Event) => {
    const custom = event as CustomEvent<FlamingoDetail<K>>;
    handler(custom.detail, custom);
  };
  window.addEventListener(type, listener);
  return () => window.removeEventListener(type, listener);
}
